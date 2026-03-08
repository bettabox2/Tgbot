// Package users implements the users module for botapp.
package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/internal/mod"
)

const migrateUsersSQL = `
CREATE TABLE IF NOT EXISTS bot_users (
    id         BIGINT       PRIMARY KEY,
    username   TEXT         NOT NULL DEFAULT '',
    first_name TEXT         NOT NULL DEFAULT '',
    plan       TEXT         NOT NULL DEFAULT 'free',
    fields     JSONB        NOT NULL DEFAULT '{}',
    banned     BOOLEAN      NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);`

// FieldType represents the data type for a custom user field.
type FieldType int

const (
	String FieldType = iota
	Int
	Bool
	Float
)

// fieldDef is a custom user field definition.
type fieldDef struct {
	name     string
	typ      FieldType
	defValue any
}

// BotUser is the persisted representation of a Telegram user.
type BotUser struct {
	ID        int64
	Username  string
	FirstName string
	Plan      string
	Fields    map[string]any
	Banned    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Service provides CRUD operations on bot_users.
type Service struct {
	db          *sql.DB
	customFields []fieldDef
}

// NewService returns a Service backed by db.
func NewService(db *sql.DB, fields []fieldDef) *Service {
	return &Service{db: db, customFields: fields}
}

// Upsert creates or updates a user record. Returns the user and whether it was just created.
func (s *Service) Upsert(ctx context.Context, id int64, username, firstName string) (*BotUser, bool, error) {
	// Try insert
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bot_users (id, username, first_name) VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO UPDATE
		 SET username   = EXCLUDED.username,
		     first_name = EXCLUDED.first_name,
		     updated_at = NOW()`,
		id, username, firstName)
	if err != nil {
		return nil, false, fmt.Errorf("users: upsert: %w", err)
	}

	u, err := s.Get(ctx, id)
	if err != nil {
		return nil, false, err
	}
	// We consider it "created" if updated_at ≈ created_at (within 1 second).
	isNew := u.UpdatedAt.Sub(u.CreatedAt) < time.Second
	return u, isNew, nil
}

// Get retrieves a user by ID.
func (s *Service) Get(ctx context.Context, id int64) (*BotUser, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, first_name, plan, fields, banned, created_at, updated_at
		 FROM bot_users WHERE id = $1`, id)

	var u BotUser
	var fieldsJSON []byte
	if err := row.Scan(&u.ID, &u.Username, &u.FirstName, &u.Plan,
		&fieldsJSON, &u.Banned, &u.CreatedAt, &u.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("users: get: %w", err)
	}
	if err := json.Unmarshal(fieldsJSON, &u.Fields); err != nil {
		u.Fields = make(map[string]any)
	}
	return &u, nil
}

// SetPlan updates the user's subscription plan.
func (s *Service) SetPlan(ctx context.Context, userID int64, planID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE bot_users SET plan = $1, updated_at = NOW() WHERE id = $2`,
		planID, userID)
	if err != nil {
		return fmt.Errorf("users: set plan: %w", err)
	}
	return nil
}

// SetField stores an arbitrary field value in the user's JSONB fields column.
func (s *Service) SetField(ctx context.Context, userID int64, key string, value any) error {
	v, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("users: marshal field %q: %w", key, err)
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE bot_users
		 SET fields = jsonb_set(fields, $1, $2::jsonb, true), updated_at = NOW()
		 WHERE id = $3`,
		`{`+key+`}`, string(v), userID)
	if err != nil {
		return fmt.Errorf("users: set field: %w", err)
	}
	return nil
}

// Ban marks a user as banned.
func (s *Service) Ban(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE bot_users SET banned = true, updated_at = NOW() WHERE id = $1`, userID)
	return err
}

// --- Module ---

// Module implements mod.Module for the users subsystem.
type Module struct {
	opts    []Option
	service *Service
}

// NewModule returns an uninitialised Module.
func NewModule(opts ...Option) *Module {
	return &Module{opts: opts}
}

// Service returns the underlying user service (available after Init).
func (m *Module) Service() *Service {
	return m.service
}

func (m *Module) Name() string { return "users" }

func (m *Module) Migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, migrateUsersSQL)
	if err != nil {
		return fmt.Errorf("users: migrate: %w", err)
	}
	return nil
}

func (m *Module) RegisterEvents(_ *bus.Bus) {}

func (m *Module) Init(deps mod.Deps) error {
	cfg := &usersConfig{}
	for _, o := range m.opts {
		o(cfg)
	}
	m.service = NewService(deps.DB, cfg.fields)
	return nil
}

// Middleware returns module-level middleware as any. The root botapp type-asserts
// these into MiddlewareFunc when building the pipeline. The actual middleware
// functions (RequireAuth, BanCheck) are defined in the root package.
func (m *Module) Middleware() []any { return nil }
