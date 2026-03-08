package botapp

import (
	"context"

	"github.com/yourorg/botapp/internal/bus"
)

// EventBus is the application-level event bus re-exported from the internal bus package.
// It is used for cross-module communication and post-handler event delivery.
type EventBus = bus.Bus

// EventHandler is a function that handles an event.
type EventHandler = bus.EventHandler

// Well-known event name constants.
const (
	EventUserCreated    = bus.EventUserCreated
	EventUserBanned     = bus.EventUserBanned
	EventPlanChanged    = bus.EventPlanChanged
	EventQuotaConsumed  = bus.EventQuotaConsumed
	EventQuotaExceeded  = bus.EventQuotaExceeded
	EventPaymentSuccess = bus.EventPaymentSuccess
	EventPaymentFailed  = bus.EventPaymentFailed
	EventSubExpired     = bus.EventSubExpired
)

// newEventBus creates a new EventBus.
func newEventBus() *EventBus {
	return bus.New()
}

// publishEvent fires event on the bus immediately.
func publishEvent(b *EventBus, ctx context.Context, event string, payload any) error {
	return b.Publish(ctx, event, payload)
}
