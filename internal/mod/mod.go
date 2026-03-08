// Package mod defines the Module interface and Deps struct shared between
// the root botapp package and individual module implementations.
// Using an internal package avoids import cycles.
package mod

import (
	"context"
	"database/sql"

	"github.com/yourorg/botapp/billing"
	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/messages"
)

// Deps holds the shared dependencies injected into every module during Init.
type Deps struct {
	DB       *sql.DB
	Bus      *bus.Bus
	Plans    *billing.PlanRegistry
	Messages *messages.Registry
}

// Module is the interface that every opt-in module must implement.
type Module interface {
	// Name returns a stable identifier used in logs and error messages.
	Name() string
	// Migrate runs any required schema migrations for this module.
	Migrate(ctx context.Context, db *sql.DB) error
	// RegisterEvents subscribes to events on the shared EventBus.
	RegisterEvents(bus *bus.Bus)
	// Init receives shared dependencies after migrations and event registration.
	Init(deps Deps) error
	// Middleware returns zero or more middleware functions (as any) that this
	// module contributes to the global pipeline. Each value must be a
	// func(*botapp.Ctx, func(*botapp.Ctx) error) error — stored as any
	// to avoid an import cycle with the root package.
	Middleware() []any
}
