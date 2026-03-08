// Package main is a minimal botapp example — a working Telegram bot in ~30 lines.
package main

import (
	"github.com/yourorg/botapp"
	"github.com/yourorg/botapp/commands"
)

func main() {
	app := botapp.New(
		botapp.WithBotName("minimal-bot"),
		botapp.WithTelegramTokenEnv("TELEGRAM_TOKEN"),
		botapp.WithPostgresFromEnv(),
		botapp.WithPolling(),
	)

	app.Commands(func(c *commands.Registry) {
		c.Command("start", StartHandler)
		c.Command("help", HelpHandler)
	})

	app.Run()
}

// StartHandler replies with a greeting.
func StartHandler(ctx *botapp.Ctx) error {
	return ctx.Reply("👋 Hello! I'm a minimal botapp bot. Type /help for more.")
}

// HelpHandler replies with a help message.
func HelpHandler(ctx *botapp.Ctx) error {
	return ctx.Reply("Available commands:\n/start — say hello\n/help — show this message")
}
