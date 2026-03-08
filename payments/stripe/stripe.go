// Package stripe provides a Stripe payment provider for the botapp payments module.
package stripe

import (
	"fmt"
	"os"

	stripe "github.com/stripe/stripe-go/v79"
	"github.com/stripe/stripe-go/v79/checkout/session"
)

// Stripe implements payments.Provider using the Stripe API.
type Stripe struct {
	// SecretKeyEnv is the environment variable name holding the Stripe secret key.
	SecretKeyEnv string
	// WebhookSecretEnv is the env var for the Stripe webhook signing secret.
	WebhookSecretEnv string
	// WebhookPath is the HTTP path that receives Stripe webhook POSTs (e.g. "/stripe/webhook").
	WebhookPath string
}

// Name implements payments.Provider.
func (s Stripe) Name() string { return "stripe" }

// Init reads keys from environment and configures the stripe client.
func (s Stripe) Init() error {
	key := os.Getenv(s.SecretKeyEnv)
	if key == "" {
		return fmt.Errorf("stripe: %s is not set", s.SecretKeyEnv)
	}
	stripe.Key = key
	return nil
}

// CreateCheckoutSession creates a Stripe Checkout session for planID at the given price.
func (s Stripe) CreateCheckoutSession(priceID, successURL, cancelURL string, userID int64) (string, error) {
	params := &stripe.CheckoutSessionParams{
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Price:    stripe.String(priceID),
				Quantity: stripe.Int64(1),
			},
		},
		Mode:       stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		SuccessURL: stripe.String(successURL),
		CancelURL:  stripe.String(cancelURL),
		Metadata: map[string]string{
			"user_id": fmt.Sprintf("%d", userID),
		},
	}

	sess, err := session.New(params)
	if err != nil {
		return "", fmt.Errorf("stripe: create checkout session: %w", err)
	}
	return sess.URL, nil
}
