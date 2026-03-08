// Package quotas implements per-user daily quota tracking backed by Postgres.
package quotas

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/yourorg/botapp/billing"
	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/internal/mod"
)

const migrateQuotasSQL = `
CREATE TABLE IF NOT EXISTS bot_quotas (
    user_id    BIGINT  NOT NULL,
    feature    TEXT    NOT NULL,
    used       BIGINT  NOT NULL DEFAULT 0,
    reset_date DATE    NOT NULL DEFAULT CURRENT_DATE,
    PRIMARY KEY (user_id, feature)
);`

// Service provides quota check and consume operations.
type Service struct {
	db    *sql.DB
	plans *billing.PlanRegistry
	// userPlanFn returns the plan ID for a given user. Injected by the root app.
	userPlanFn func(ctx context.Context, userID int64) (string, error)
}

// NewService returns a Service. userPlanFn is injected by the root app at
// Run() time so the quotas module doesn't need to import the users module.
func NewService(db *sql.DB, plans *billing.PlanRegistry, userPlanFn func(ctx context.Context, userID int64) (string, error)) *Service {
	return &Service{db: db, plans: plans, userPlanFn: userPlanFn}
}

// Status returns a QuotaStatus for the given user and quota key.
func (s *Service) Status(ctx context.Context, userID int64, key string) *QuotaStatus {
	return &QuotaStatus{userID: userID, key: key, svc: s, ctx: ctx}
}

// limit returns the daily limit for userID and key based on their plan.
func (s *Service) limit(ctx context.Context, userID int64, key string) (int64, error) {
	planID, err := s.userPlanFn(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("quotas: get user plan: %w", err)
	}
	plan := s.plans.Get(planID)
	if plan == nil {
		return 0, nil
	}
	lim, ok := plan.DailyLimit(key)
	if !ok {
		return 0, nil
	}
	return lim, nil
}

// used returns how many units the user has consumed today for key,
// resetting the counter if the stored date is stale.
func (s *Service) used(ctx context.Context, userID int64, key string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return 0, fmt.Errorf("quotas: begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	var used int64
	var resetDate time.Time
	err = tx.QueryRowContext(ctx,
		`SELECT used, reset_date FROM bot_quotas WHERE user_id = $1 AND feature = $2
		 FOR UPDATE`,
		userID, key).Scan(&used, &resetDate)

	today := time.Now().UTC().Truncate(24 * time.Hour)

	if err == sql.ErrNoRows {
		// First use — insert a fresh row
		_, ierr := tx.ExecContext(ctx,
			`INSERT INTO bot_quotas (user_id, feature, used, reset_date)
			 VALUES ($1, $2, 0, $3)`,
			userID, key, today)
		if ierr != nil {
			return 0, fmt.Errorf("quotas: init row: %w", ierr)
		}
		if err := tx.Commit(); err != nil {
			return 0, fmt.Errorf("quotas: commit init: %w", err)
		}
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("quotas: read: %w", err)
	}

	// Reset if the date is from a previous day
	if resetDate.Before(today) {
		_, err = tx.ExecContext(ctx,
			`UPDATE bot_quotas SET used = 0, reset_date = $1
			 WHERE user_id = $2 AND feature = $3`,
			today, userID, key)
		if err != nil {
			return 0, fmt.Errorf("quotas: reset: %w", err)
		}
		used = 0
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("quotas: commit read: %w", err)
	}
	return used, nil
}

// add increments the counter by n units.
func (s *Service) add(ctx context.Context, userID int64, key string, n int64) error {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bot_quotas (user_id, feature, used, reset_date)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id, feature) DO UPDATE
		 SET used = CASE WHEN bot_quotas.reset_date < $4
		                 THEN EXCLUDED.used
		                 ELSE bot_quotas.used + $3
		            END,
		     reset_date = $4`,
		userID, key, n, today)
	if err != nil {
		return fmt.Errorf("quotas: add: %w", err)
	}
	return nil
}

// --- Module ---

// Module implements mod.Module for quota tracking.
type Module struct {
	service *Service
}

// NewModule returns an uninitialised Module.
func NewModule() *Module {
	return &Module{}
}

// Service returns the underlying service (available after Init).
func (m *Module) Service() *Service { return m.service }

func (m *Module) Name() string { return "quotas" }

func (m *Module) Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, migrateQuotasSQL); err != nil {
		return fmt.Errorf("quotas: migrate: %w", err)
	}
	return nil
}

func (m *Module) RegisterEvents(b *bus.Bus) {}

func (m *Module) Init(deps mod.Deps) error {
	// userPlanFn is injected after Init by the root app via SetUserPlanFn.
	// We create a placeholder that will be replaced.
	placeholder := func(ctx context.Context, userID int64) (string, error) {
		return "free", nil
	}
	m.service = NewService(deps.DB, deps.Plans, placeholder)
	return nil
}

// SetUserPlanFn injects the function used to look up a user's current plan.
// Called by the root app after all modules are initialised.
func (m *Module) SetUserPlanFn(fn func(ctx context.Context, userID int64) (string, error)) {
	m.service.userPlanFn = fn
}

func (m *Module) Middleware() []any { return nil }
