// Package payments defines the payment provider interface and configuration.
package payments

// Invoice represents a completed or failed payment transaction.
type Invoice struct {
	PlanID            string
	UserID            int64
	Amount            string
	Currency          string
	ProviderPaymentID string
}

// Provider is implemented by payment backends (Stripe, Telegram Stars, etc.).
type Provider interface {
	// Name returns a unique identifier for the provider.
	Name() string
}

// Config holds the payment configuration passed to app.Payments().
// OnSuccess and OnFailed are stored as any to avoid import cycles
// with the root botapp package; each must be func(*botapp.Ctx, *Invoice) error.
type Config struct {
	Provider  Provider
	OnSuccess any // func(*botapp.Ctx, *payments.Invoice) error
	OnFailed  any // func(*botapp.Ctx, *payments.Invoice) error
}
