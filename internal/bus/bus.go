// Package bus provides a lightweight in-process event pub/sub system used
// for cross-module communication inside the botapp framework.
package bus

import (
	"context"
	"sync"
)

// EventHandler is a function that handles a published event.
type EventHandler func(ctx context.Context, payload any) error

// Well-known event name constants used across modules.
const (
	EventUserCreated    = "users.created"
	EventUserBanned     = "users.banned"
	EventPlanChanged    = "users.plan_changed"
	EventQuotaConsumed  = "quota.consumed"
	EventQuotaExceeded  = "quota.exceeded"
	EventPaymentSuccess = "payment.success"
	EventPaymentFailed  = "payment.failed"
	EventSubExpired     = "subscription.expired"
)

type pendingEvent struct {
	name    string
	payload any
}

// Bus is a synchronous in-process event bus. Subscribe registers handlers;
// Enqueue defers events to be fired after the current request completes;
// Flush fires all enqueued events in registration order.
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]EventHandler
	pending  []pendingEvent
}

// New returns an initialized Bus.
func New() *Bus {
	return &Bus{handlers: make(map[string][]EventHandler)}
}

// Subscribe registers h to be called when event is published or flushed.
func (b *Bus) Subscribe(event string, h EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[event] = append(b.handlers[event], h)
}

// Publish fires all handlers for event immediately and synchronously.
func (b *Bus) Publish(ctx context.Context, event string, payload any) error {
	b.mu.RLock()
	hs := make([]EventHandler, len(b.handlers[event]))
	copy(hs, b.handlers[event])
	b.mu.RUnlock()

	for _, h := range hs {
		if err := h(ctx, payload); err != nil {
			return err
		}
	}
	return nil
}

// Enqueue schedules an event to be fired when Flush is called.
func (b *Bus) Enqueue(event string, payload any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = append(b.pending, pendingEvent{name: event, payload: payload})
}

// Flush fires all enqueued events and clears the queue.
func (b *Bus) Flush(ctx context.Context) error {
	b.mu.Lock()
	events := make([]pendingEvent, len(b.pending))
	copy(events, b.pending)
	b.pending = b.pending[:0]
	b.mu.Unlock()

	for _, e := range events {
		if err := b.Publish(ctx, e.name, e.payload); err != nil {
			return err
		}
	}
	return nil
}

// Clone returns a child Bus that shares subscriptions but has its own empty
// pending queue. Use one clone per request so Flush is request-scoped.
func (b *Bus) Clone() *Bus {
	b.mu.RLock()
	defer b.mu.RUnlock()

	child := &Bus{handlers: make(map[string][]EventHandler, len(b.handlers))}
	for k, v := range b.handlers {
		hs := make([]EventHandler, len(v))
		copy(hs, v)
		child.handlers[k] = hs
	}
	return child
}
