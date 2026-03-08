package subscriptions

import "time"

type subsConfig struct {
	gracePeriod time.Duration
	onExpired   any // func(*botapp.Ctx) error
	onUpgrade   any // func(*botapp.Ctx) error
}

// Option is a functional option for the subscriptions Module.
type Option func(*subsConfig)

// WithGracePeriod sets how long after expiry a subscription is still considered active.
func WithGracePeriod(d time.Duration) Option {
	return func(c *subsConfig) { c.gracePeriod = d }
}

// OnExpired registers a handler called when a subscription expires.
// fn must be func(*botapp.Ctx) error.
func OnExpired(fn any) Option {
	return func(c *subsConfig) { c.onExpired = fn }
}

// OnUpgrade registers a handler called when a user upgrades their plan.
// fn must be func(*botapp.Ctx) error.
func OnUpgrade(fn any) Option {
	return func(c *subsConfig) { c.onUpgrade = fn }
}
