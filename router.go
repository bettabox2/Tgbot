package botapp

import (
	"strings"

	"github.com/yourorg/botapp/callbacks"
	"github.com/yourorg/botapp/commands"
	"github.com/yourorg/botapp/feature"
	tele "gopkg.in/telebot.v3"
)

// registerHandlers registers all commands, callbacks, and features with the
// telebot instance, wrapping each in the assembled middleware pipeline.
func (a *App) registerHandlers(bot *tele.Bot) {
	// --- Top-level commands ---
	if a.commands != nil {
		for _, cmd := range a.commands.All() {
			registerCmd(a, bot, cmd, nil)
		}
	}

	// --- Top-level callbacks ---
	if a.callbacks != nil {
		for _, cb := range a.callbacks.All() {
			registerCb(a, bot, cb, nil)
		}
	}

	// --- Features ---
	for _, f := range a.features {
		featureMW := buildFeatureMiddleware(f)
		for _, cmd := range f.Commands {
			registerCmd(a, bot, (*commands.Cmd)(cmd), featureMW)
		}
		for _, cb := range f.Callbacks {
			registerCb(a, bot, (*callbacks.Cb)(cb), featureMW)
		}
	}

	// --- Flow message handler ---
	// A generic text handler checks for an active flow before falling through.
	bot.Handle(tele.OnText, a.wrapHandler(a.flowTextHandler(), nil))
}

// registerCmd registers a single command with telebot.
func registerCmd(a *App, bot *tele.Bot, cmd *commands.Cmd, featureMW []MiddlewareFunc) {
	mws, handler := adaptHandlers(cmd.Handlers)
	all := append(featureMW, mws...)
	bot.Handle("/"+strings.TrimPrefix(cmd.Name, "/"), a.wrapHandler(handler, all))
}

// registerCb registers a single callback with telebot.
func registerCb(a *App, bot *tele.Bot, cb *callbacks.Cb, featureMW []MiddlewareFunc) {
	mws, handler := adaptHandlers(cb.Handlers)
	all := append(featureMW, mws...)
	// Use a telebot endpoint struct for callback data matching.
	endpoint := &tele.Btn{Unique: cb.Pattern}
	bot.Handle(endpoint, a.wrapHandler(handler, all))
}

// buildFeatureMiddleware constructs the plan-gate and quota middleware for a feature.
func buildFeatureMiddleware(f *feature.Feature) []MiddlewareFunc {
	var mws []MiddlewareFunc
	if len(f.RequiredPlans) > 0 {
		mws = append(mws, RequirePlan(f.RequiredPlans...))
	}
	for _, flag := range f.RequiredFlags {
		mws = append(mws, RequireFeatureFlag(flag))
	}
	if f.QuotaKey != "" && f.QuotaCost > 0 {
		mws = append(mws, ConsumeQuota(f.QuotaKey, f.QuotaCost))
	}
	return mws
}

// flowTextHandler returns a HandlerFunc that checks whether the user has an
// active flow step and routes to it. If no flow is active, it is a no-op.
func (a *App) flowTextHandler() HandlerFunc {
	return func(ctx *Ctx) error {
		if a.flowStore == nil {
			return nil
		}
		state, err := a.flowStore.Get(ctx.teleCtx, ctx._userID)
		if err != nil || state == nil {
			return nil
		}
		return a.handleFlowStep(ctx, state)
	}
}
