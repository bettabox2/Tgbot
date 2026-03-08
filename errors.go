// Package botapp is a registry-based framework for building production
// Telegram bots in Go. Zero side effects before Run().
package botapp

import "errors"

// Sentinel errors returned by middleware and handlers.
var (
	// ErrPlanRequired is returned when a user's plan does not meet the
	// requirement set by RequirePlan middleware.
	ErrPlanRequired = errors.New("botapp: subscription plan required")

	// ErrQuotaExceeded is returned by ConsumeQuota when the user has no
	// remaining quota units for the current day.
	ErrQuotaExceeded = errors.New("botapp: quota exceeded")

	// ErrBanned is returned by BanCheck when the user is banned.
	ErrBanned = errors.New("botapp: user is banned")

	// ErrNotFound is returned when no handler matches the incoming update.
	ErrNotFound = errors.New("botapp: handler not found")

	// ErrFlowExpired is returned when a user's flow state has expired.
	ErrFlowExpired = errors.New("botapp: flow session expired")
)
