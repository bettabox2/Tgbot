// Package callbacks provides a registry for Telegram inline-keyboard callback handlers.
//
// Like commands, handlers are stored as any to avoid import cycles.
package callbacks

import "sync"

// Cb holds a registered callback pattern and its handler chain.
type Cb struct {
	Pattern  string
	Handlers []any // last element is HandlerFunc; preceding are MiddlewareFunc
}

// Registry holds all registered callback handlers.
type Registry struct {
	mu  sync.RWMutex
	cbs []*Cb
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// On registers a callback handler for the given pattern.
// Provide optional middleware before the handler: On("pattern", mw1, handler).
func (r *Registry) On(pattern string, handlers ...any) *Registry {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cbs = append(r.cbs, &Cb{Pattern: pattern, Handlers: handlers})
	return r
}

// All returns all registered callbacks.
func (r *Registry) All() []*Cb {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Cb, len(r.cbs))
	copy(out, r.cbs)
	return out
}
