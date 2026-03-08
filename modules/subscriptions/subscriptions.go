// Package subscriptions implements the subscription lifecycle module.
package subscriptions

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/internal/mod"
)

const migrateSubsSQL = `
CREATE TABLE IF NOT EXISTS bot_subscriptions (
    user_id    BIGINT       NOT NULL PRIMARY KEY,
    plan_id    TEXT         NOT NULL,
    started_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ,
    grace_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);`

// SubscriptionRecord is the persisted subscription for a user.
type SubscriptionRecord struct {
	UserID     int64
	PlanID     string
	StartedAt  time.Time
	ExpiresAt  *time.Time
	GraceUntil *time.Time
}

// IsActive reports whether the subscription is active (including grace period).
func (s *SubscriptionRecord) IsActive() bool {
	now := time.Now()
	if s.ExpiresAt == nil {
		return true // no expiry = free or lifetime
	}
	if now.Before(*s.ExpiresAt) {
		return true
	}
	if s.GraceUntil != nil && now.Before(*s.GraceUntil) {
		return true
	}
	return false
}

// Service provides subscription management operations.
type Service struct {
	db          *sql.DB
	gracePeriod time.Duration
	onExpired   any // func(*botapp.Ctx) error
	onUpgrade   any // func(*botapp.Ctx) error
}

// NewService returns a Service.
func NewService(db *sql.DB, gracePeriod time.Duration, onExpired, onUpgrade any) *Service {
	return &Service{db: db, gracePeriod: gracePeriod, onExpired: onExpired, onUpgrade: onUpgrade}
}

// Get retrieves the subscription for userID.
func (s *Service) Get(ctx context.Context, userID int64) (*SubscriptionRecord, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT user_id, plan_id, started_at, expires_at, grace_until
		 FROM bot_subscriptions WHERE user_id = $1`, userID)

	var sr SubscriptionRecord
	if err := row.Scan(&sr.UserID, &sr.PlanID, &sr.StartedAt, &sr.ExpiresAt, &sr.GraceUntil); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("subscriptions: get: %w", err)
	}
	return &sr, nil
}

// Upsert creates or updates a subscription record.
func (s *Service) Upsert(ctx context.Context, userID int64, planID string, expiresAt *time.Time) error {
	var graceUntil *time.Time
	if expiresAt != nil && s.gracePeriod > 0 {
		t := expiresAt.Add(s.gracePeriod)
		graceUntil = &t
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bot_subscriptions (user_id, plan_id, expires_at, grace_until)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id) DO UPDATE
		 SET plan_id     = EXCLUDED.plan_id,
		     expires_at  = EXCLUDED.expires_at,
		     grace_until = EXCLUDED.grace_until,
		     updated_at  = NOW()`,
		userID, planID, expiresAt, graceUntil)
	if err != nil {
		return fmt.Errorf("subscriptions: upsert: %w", err)
	}
	return nil
}

// OnExpiredFn returns the on-expired hook (stored as any).
func (s *Service) OnExpiredFn() any { return s.onExpired }

// OnUpgradeFn returns the on-upgrade hook (stored as any).
func (s *Service) OnUpgradeFn() any { return s.onUpgrade }

// --- Module ---

// Module implements mod.Module for subscriptions.
type Module struct {
	opts    []Option
	service *Service
}

// NewModule returns an uninitialised Module.
func NewModule(opts ...Option) *Module {
	return &Module{opts: opts}
}

// Service returns the underlying service (available after Init).
func (m *Module) Service() *Service { return m.service }

func (m *Module) Name() string { return "subscriptions" }

func (m *Module) Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, migrateSubsSQL); err != nil {
		return fmt.Errorf("subscriptions: migrate: %w", err)
	}
	return nil
}

func (m *Module) RegisterEvents(b *bus.Bus) {
	b.Subscribe(bus.EventSubExpired, func(ctx context.Context, payload any) error {
		// Subscription expiry is handled by the root app calling the hook.
		return nil
	})
}

func (m *Module) Init(deps mod.Deps) error {
	cfg := &subsConfig{}
	for _, o := range m.opts {
		o(cfg)
	}
	m.service = NewService(deps.DB, cfg.gracePeriod, cfg.onExpired, cfg.onUpgrade)
	return nil
}

func (m *Module) Middleware() []any { return nil }
