// Package main is a full botapp example with all modules enabled.
package main

import (
	"time"

	"github.com/yourorg/botapp"
	"github.com/yourorg/botapp/billing"
	"github.com/yourorg/botapp/callbacks"
	"github.com/yourorg/botapp/commands"
	"github.com/yourorg/botapp/feature"
	"github.com/yourorg/botapp/flow"
	"github.com/yourorg/botapp/menu"
	"github.com/yourorg/botapp/messages"
	"github.com/yourorg/botapp/modules/subscriptions"
	"github.com/yourorg/botapp/modules/users"
)

func main() {
	app := botapp.New(
		botapp.WithBotName("full-bot"),
		botapp.WithTelegramTokenEnv("TELEGRAM_TOKEN"),
		botapp.WithPostgresFromEnv(),
		botapp.WithPolling(),
	)

	// Enable modules
	app.Users(
		users.OnCreate(func(ctx *botapp.Ctx) error {
			return ctx.ReplyT("start.welcome", botapp.Data{"name": ctx.User().FirstName()})
		}),
		users.WithField("lang", users.String, "en"),
		users.WithField("credits", users.Int, 0),
	)

	app.Subscriptions(
		subscriptions.WithGracePeriod(48*time.Hour),
		subscriptions.OnExpired(func(ctx *botapp.Ctx) error {
			return ctx.Reply("⚠️ Your subscription has expired. Please renew.")
		}),
	)

	app.Quotas()
	app.Statistics()

	// Messages
	app.Messages(func(m *messages.Registry) {
		m.Group("start", func(g *messages.Group) {
			g.Add("welcome", "Welcome, {name}! 👋")
		})
		m.Group("quota", func(g *messages.Group) {
			g.Add("exceeded", "Daily limit reached. Upgrade to Pro?")
			g.Add("warning", "{remaining} uses left today.")
		})
	})

	// Subscription plans
	app.SubscriptionPlans(func(p *billing.PlanRegistry) {
		p.Plan("free",
			billing.WithDailyQuota("ai.text", 20),
		)
		p.Plan("pro",
			billing.WithMonthlyPrice("9.99", "USD"),
			billing.WithDailyQuota("ai.text", 500),
			billing.WithFeatureFlag("voice"),
		)
		p.Plan("unlimited",
			billing.WithMonthlyPrice("49.99", "USD"),
			billing.Unlimited(),
		)
	})

	// Commands
	app.Commands(func(c *commands.Registry) {
		c.Command("start", StartHandler)
		c.Command("profile", botapp.RequireAuth(), ProfileHandler)
		c.Command("menu", MainMenuHandler)
	})

	// Callbacks
	app.Callbacks(func(c *callbacks.Registry) {
		c.On("plans.show", PlansShowHandler)
		c.On("dismiss", botapp.Noop())
	})

	// Menu
	app.Menu(func(m *menu.Registry) {
		m.Add("main", func(mb *menu.Builder) {
			mb.Text("What would you like to do?")
			mb.Row(
				menu.Button("🤖 Ask AI", "ask.open"),
				menu.Button("📊 Stats", "stats.show"),
			)
			mb.Row(
				menu.Button("💳 Upgrade", "plans.show").OnlyWhen(botapp.PlanIs("free")),
				menu.Button("⚙️ Settings", "settings.open"),
			)
		})
	})

	// Feature with plan gate and quota
	app.Feature("ai_coach", func(f *feature.Builder) {
		f.Command("coach", CoachHandler)
		f.Callback("coach.next", CoachNextHandler)
		f.RequiresPlan("pro", "unlimited")
		f.ConsumesQuota("ai.text", 1)
	})

	// Feature with feature flag
	app.Feature("voice_mode", func(f *feature.Builder) {
		f.Command("voice", VoiceHandler)
		f.RequiresFeatureFlag("voice")
		f.ConsumesQuota("ai.text", 2)
	})

	// Multi-step onboarding flow
	app.Flow("onboarding", func(f *flow.Builder) {
		f.Step("ask_name").
			Send("What is your name?").
			Expect(flow.TextInput).
			Save("profile.display_name").
			Next("ask_lang")

		f.Step("ask_lang").
			Send("Pick your language:").
			Keyboard(
				flow.Opt("🇬🇧 English", "en"),
				flow.Opt("🇩🇪 Deutsch", "de"),
				flow.Opt("🇪🇸 Español", "es"),
			).
			Save("profile.lang").
			Next("done")

		f.Step("done").
			Send("All set, {profile.display_name}! 🎉").
			Then(func(ctx *botapp.Ctx) error {
				return ctx.ShowMenu("main")
			})
	})

	// Trigger flow from command
	app.Commands(func(c *commands.Registry) {
		c.Command("setup", botapp.StartFlowMW("onboarding"))
	})

	// Global middleware
	app.Use(
		botapp.Logger(),
		botapp.Recovery(),
	)

	app.Run()
}

func StartHandler(ctx *botapp.Ctx) error {
	return ctx.ReplyT("start.welcome", botapp.Data{"name": ctx.User().FirstName()})
}

func ProfileHandler(ctx *botapp.Ctx) error {
	u := ctx.User()
	return ctx.Reply("👤 Your profile:\nPlan: " + u.Plan() + "\nLang: " + u.Field("lang").String())
}

func MainMenuHandler(ctx *botapp.Ctx) error {
	return ctx.ShowMenu("main")
}

func PlansShowHandler(ctx *botapp.Ctx) error {
	return ctx.AnswerCallback("Showing plans...")
}

func CoachHandler(ctx *botapp.Ctx) error {
	rem, _ := ctx.Quota("ai.text").Remaining()
	return ctx.ReplyT("quota.warning", botapp.Data{"remaining": rem})
}

func CoachNextHandler(ctx *botapp.Ctx) error {
	return ctx.AnswerCallback("Next lesson coming up!")
}

func VoiceHandler(ctx *botapp.Ctx) error {
	return ctx.Reply("🎤 Voice mode activated!")
}
