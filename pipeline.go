package botapp

import (
	"context"
	"fmt"

	tele "gopkg.in/telebot.v3"
)

// wrapHandler converts a botapp HandlerFunc + middleware list into a
// tele.HandlerFunc suitable for registration with telebot.
func (a *App) wrapHandler(handler HandlerFunc, featureMW []MiddlewareFunc) tele.HandlerFunc {
	// Build full middleware stack in order:
	// global → module → user → feature-baked
	chain := make([]MiddlewareFunc, 0,
		len(a.globalMiddleware)+len(a.moduleMiddleware)+len(a.userMiddleware)+len(featureMW))
	chain = append(chain, a.globalMiddleware...)
	chain = append(chain, a.moduleMiddleware...)
	chain = append(chain, a.userMiddleware...)
	chain = append(chain, featureMW...)

	final := buildChain(chain, handler)

	return func(tc tele.Context) error {
		ctx := &Ctx{
			teleCtx: context.Background(),
			tele:    tc,
			app:     a,
			bus:     a.bus.Clone(),
		}
		if sender := tc.Sender(); sender != nil {
			ctx._userID = sender.ID
		}

		err := final(ctx)

		// Flush deferred events regardless of handler outcome.
		_ = ctx.bus.Flush(context.Background())

		return err
	}
}

// adaptHandlers splits a []any handler chain into (middleware, handler).
// The last element must be a HandlerFunc; all preceding elements must be
// MiddlewareFunc. Panics with a descriptive message on type mismatch.
func adaptHandlers(handlers []any) ([]MiddlewareFunc, HandlerFunc) {
	if len(handlers) == 0 {
		panic("botapp: handler chain is empty")
	}

	var mws []MiddlewareFunc
	for _, h := range handlers[:len(handlers)-1] {
		mw := toMiddlewareFunc(h)
		mws = append(mws, mw)
	}

	last := handlers[len(handlers)-1]
	handler := toHandlerFunc(last)
	return mws, handler
}

func toHandlerFunc(v any) HandlerFunc {
	switch h := v.(type) {
	case HandlerFunc:
		return h
	case func(*Ctx) error:
		return HandlerFunc(h)
	default:
		panic("botapp: expected HandlerFunc (func(*botapp.Ctx) error), got " + typeName(v))
	}
}

func toMiddlewareFunc(v any) MiddlewareFunc {
	switch m := v.(type) {
	case MiddlewareFunc:
		return m
	case func(*Ctx, HandlerFunc) error:
		return MiddlewareFunc(m)
	default:
		panic("botapp: expected MiddlewareFunc (func(*botapp.Ctx, botapp.HandlerFunc) error), got " + typeName(v))
	}
}

func typeName(v any) string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%T", v)
}
