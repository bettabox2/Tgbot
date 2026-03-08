// Package stats implements usage statistics tracking for botapp.
package stats

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"

	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/internal/mod"
)

const migrateStatsSQL = `
CREATE TABLE IF NOT EXISTS bot_stats (
    id         BIGSERIAL    PRIMARY KEY,
    event      TEXT         NOT NULL,
    user_id    BIGINT,
    payload    TEXT         NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS bot_stats_event_idx ON bot_stats(event);
CREATE INDEX IF NOT EXISTS bot_stats_created_idx ON bot_stats(created_at);`

// Recorder allows handlers to emit custom stat events.
type Recorder struct {
	svc    *Service
	userID int64
}

// Increment increments a named counter (stored in the stats table).
func (r *Recorder) Increment(key string) {
	r.svc.record(context.Background(), key, r.userID, "{}")
}

// Service manages stat recording.
type Service struct {
	db       *sql.DB
	mu       sync.Mutex
	counters map[string]int64
}

// NewService returns a Service backed by db.
func NewService(db *sql.DB) *Service {
	return &Service{db: db, counters: make(map[string]int64)}
}

// RecorderFor returns a Recorder bound to userID.
func (s *Service) RecorderFor(userID int64) *Recorder {
	return &Recorder{svc: s, userID: userID}
}

func (s *Service) record(ctx context.Context, event string, userID int64, payload string) {
	s.mu.Lock()
	s.counters[event]++
	s.mu.Unlock()

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO bot_stats (event, user_id, payload) VALUES ($1, $2, $3)`,
		event, userID, payload)
	if err != nil {
		log.Printf("stats: record %q: %v", event, err)
	}
}

// Counter returns the in-memory count for key since the last restart.
func (s *Service) Counter(key string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counters[key]
}

// --- Module ---

// Module implements mod.Module for usage statistics.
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

func (m *Module) Name() string { return "stats" }

func (m *Module) Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, migrateStatsSQL); err != nil {
		return fmt.Errorf("stats: migrate: %w", err)
	}
	return nil
}

func (m *Module) RegisterEvents(b *bus.Bus) {
	// Subscribe to well-known events and record them automatically.
	b.Subscribe(bus.EventUserCreated, func(ctx context.Context, payload any) error {
		if m.service != nil {
			m.service.record(ctx, bus.EventUserCreated, payloadUserID(payload), "{}")
		}
		return nil
	})
	b.Subscribe(bus.EventQuotaConsumed, func(ctx context.Context, payload any) error {
		if m.service != nil {
			m.service.record(ctx, bus.EventQuotaConsumed, payloadUserID(payload), "{}")
		}
		return nil
	})
	b.Subscribe(bus.EventPaymentSuccess, func(ctx context.Context, payload any) error {
		if m.service != nil {
			m.service.record(ctx, bus.EventPaymentSuccess, payloadUserID(payload), "{}")
		}
		return nil
	})
}

func (m *Module) Init(deps mod.Deps) error {
	m.service = NewService(deps.DB)
	return nil
}

func (m *Module) Middleware() []any { return nil }

// payloadUserID extracts a user ID from an event payload if it is an int64.
func payloadUserID(payload any) int64 {
	if id, ok := payload.(int64); ok {
		return id
	}
	return 0
}
