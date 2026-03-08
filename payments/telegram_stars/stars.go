// Package telegram_stars provides a Telegram Stars payment provider.
package telegram_stars

// Stars implements payments.Provider using Telegram's native Stars payment system.
type Stars struct {
	// BotToken is available via the root App; set by the framework during init.
	BotToken string
}

// Name implements payments.Provider.
func (s Stars) Name() string { return "telegram_stars" }
