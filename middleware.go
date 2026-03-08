package botapp

import (
	"fmt"
	"log"
	"time"
)

// buildChain assembles middlewares and handler into a single HandlerFunc.
// Middlewares are applied outermost-first (index 0 runs first).
func buildChain(middlewares []MiddlewareFunc, handler HandlerFunc) HandlerFunc {
	h := handler
	for i := len(middlewares) - 1; i >= 0; i-- {
		mw := middlewares[i]
		next := h
		h = func(ctx *Ctx) error {
			return mw(ctx, next)
		}
	}
	return h
}

// Logger returns middleware that logs each incoming request with its
// user ID, type, text/command, and handler duration.
func Logger() MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) error {
		start := time.Now()
		u := ctx.tele.Update()
		var kind, text string
		switch {
		case u.Message != nil:
			kind = "message"
			text = u.Message.Text
		case u.Callback != nil:
			kind = "callback"
			text = u.Callback.Data
		default:
			kind = "other"
		}
		err := next(ctx)
		log.Printf("[botapp] user=%d %s %q duration=%s err=%v",
			ctx.UserID(), kind, text, time.Since(start).Round(time.Millisecond), err)
		return err
	}
}

// Recovery returns middleware that catches panics, logs them, and replies
// with a generic error message so the bot stays alive.
func Recovery() MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) (err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[botapp] PANIC user=%d: %v", ctx.UserID(), r)
				_ = ctx.tele.Send("⚠️ An unexpected error occurred. Please try again.")
				err = fmt.Errorf("botapp: recovered panic: %v", r)
			}
		}()
		return next(ctx)
	}
}

// BanCheck returns middleware that silently drops updates from banned users.
// Requires the users module to be enabled.
func BanCheck() MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) error {
		if ctx.app.usersModule == nil {
			return next(ctx)
		}
		u, err := ctx.app.usersModule.Service().Get(ctx.teleCtx, ctx._userID)
		if err != nil {
			return err
		}
		if u != nil && u.Banned {
			return ErrBanned // drop silently
		}
		return next(ctx)
	}
}

// RequireAuth returns middleware that upserts the user into the database on
// first contact, populating ctx._user for downstream handlers.
// Requires the users module to be enabled.
func RequireAuth() MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) error {
		if ctx.app.usersModule == nil {
			return next(ctx)
		}
		sender := ctx.tele.Sender()
		if sender == nil {
			return next(ctx)
		}
		u, isNew, err := ctx.app.usersModule.Service().Upsert(
			ctx.teleCtx,
			sender.ID,
			sender.Username,
			sender.FirstName,
		)
		if err != nil {
			return fmt.Errorf("botapp: RequireAuth: %w", err)
		}
		ctx._user = &UserProxy{raw: u, app: ctx.app, db: ctx.app.db}
		if isNew {
			ctx.bus.Enqueue(EventUserCreated, sender.ID)
			// Call the OnCreate hook if set
			if hook := ctx.app.usersModule.Config().OnCreateFn(); hook != nil {
				if fn, ok := hook.(func(*Ctx) error); ok {
					if err := fn(ctx); err != nil {
						return err
					}
				}
			}
		}
		return next(ctx)
	}
}

// RequirePlan returns middleware that blocks the request if the user's plan
// is not in the allowed list. Responds with a message prompting upgrade.
func RequirePlan(plans ...string) MiddlewareFunc {
	allowed := make(map[string]bool, len(plans))
	for _, p := range plans {
		allowed[p] = true
	}
	return func(ctx *Ctx, next HandlerFunc) error {
		user := ctx.rawUser()
		if user == nil {
			return ErrPlanRequired
		}
		if !allowed[user.Plan()] {
			_ = ctx.tele.Send("⬆️ This feature requires a higher subscription plan.")
			return ErrPlanRequired
		}
		return next(ctx)
	}
}

// RequireFeatureFlag returns middleware that blocks if the user's plan does
// not grant the named feature flag.
func RequireFeatureFlag(flag string) MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) error {
		user := ctx.rawUser()
		if user == nil || !user.HasFeatureFlag(flag) {
			_ = ctx.tele.Send("⬆️ This feature requires a plan upgrade.")
			return ErrPlanRequired
		}
		return next(ctx)
	}
}

// ConsumeQuota returns middleware that deducts n quota units for key.
// Blocks with ErrQuotaExceeded if the daily limit has been reached.
func ConsumeQuota(key string, n int64) MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) error {
		if ctx.app.quotasModule == nil {
			return next(ctx)
		}
		ok, err := ctx.Quota(key).Consume(n)
		if err != nil {
			return fmt.Errorf("%w: %s", ErrQuotaExceeded, err.Error())
		}
		if !ok {
			_ = ctx.tele.Send("📊 Daily quota reached. Upgrade your plan for more.")
			return ErrQuotaExceeded
		}
		ctx.bus.Enqueue(EventQuotaConsumed, ctx._userID)
		return next(ctx)
	}
}

// Throttle returns per-user rate-limit middleware: at most n requests per
// dur window. Backed by bot_throttle in Postgres.
func Throttle(n int, per time.Duration) MiddlewareFunc {
	return func(ctx *Ctx, next HandlerFunc) error {
		if ctx.app.db == nil {
			return next(ctx)
		}
		key := fmt.Sprintf("throttle:%d", ctx._userID)
		now := time.Now()
		windowStart := now.Add(-per)

		// Count requests in window
		var count int
		_ = ctx.app.db.QueryRowContext(ctx.teleCtx,
			`SELECT COUNT(*) FROM bot_throttle WHERE user_key = $1 AND ts > $2`,
			key, windowStart).Scan(&count)

		if count >= n {
			_ = ctx.tele.Send("⏱ Too many requests. Please slow down.")
			return nil
		}

		// Record this request
		_, _ = ctx.app.db.ExecContext(ctx.teleCtx,
			`INSERT INTO bot_throttle (user_key, ts) VALUES ($1, $2)`, key, now)

		// Clean old entries
		_, _ = ctx.app.db.ExecContext(ctx.teleCtx,
			`DELETE FROM bot_throttle WHERE user_key = $1 AND ts <= $2`, key, windowStart)

		return next(ctx)
	}
}

// StartFlowMW returns a handler adapter that starts the named flow.
// Use it as the handler in a command registration:
//
//	c.Command("setup", StartFlowMW("onboarding"))
func StartFlowMW(name string) HandlerFunc {
	return func(ctx *Ctx) error {
		return ctx.StartFlow(name)
	}
}

// Noop returns a handler that silently acknowledges a callback without reply.
func Noop() HandlerFunc {
	return func(ctx *Ctx) error {
		return ctx.AnswerCallback("")
	}
}

// PlanIs returns a menu.Predicate that is true when the user's plan equals plan.
// Import this from the botapp package and use with menu.Button.OnlyWhen().
func PlanIs(plan string) func(any) bool {
	return func(ctx any) bool {
		c, ok := ctx.(*Ctx)
		if !ok {
			return false
		}
		u := c.rawUser()
		if u == nil {
			return false
		}
		return u.Plan() == plan
	}
}
