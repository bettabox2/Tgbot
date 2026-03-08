// Package commands provides a registry for Telegram bot command handlers.
//
// Handlers and middleware are stored as any to avoid import cycles with the
// root botapp package. The root package type-asserts them at Run() time.
package commands

import "sync"

// Cmd holds a registered command and its handler chain.
type Cmd struct {
	Name     string
	Handlers []any // last element is HandlerFunc; preceding elements are MiddlewareFunc
}

// Group is a set of commands sharing middleware.
type Group struct {
	registry    *Registry
	middlewares []any
}

// Use prepends middleware to all commands registered via this Group.
func (g *Group) Use(middlewares ...any) *Group {
	g.middlewares = append(g.middlewares, middlewares...)
	return g
}

// Command registers a command within the Group. Provide middleware first, then
// the handler as the last argument: Command("name", mw1, mw2, handler).
func (g *Group) Command(name string, handlers ...any) *Group {
	full := make([]any, 0, len(g.middlewares)+len(handlers))
	full = append(full, g.middlewares...)
	full = append(full, handlers...)
	g.registry.addCmd(name, full)
	return g
}

// Registry holds all registered commands.
type Registry struct {
	mu   sync.RWMutex
	cmds []*Cmd
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// Command registers a command handler chain at the top level.
func (r *Registry) Command(name string, handlers ...any) *Registry {
	r.addCmd(name, handlers)
	return r
}

// Group creates a sub-group with shared middleware.
func (r *Registry) Group(fn func(*Group)) *Registry {
	g := &Group{registry: r}
	fn(g)
	return r
}

func (r *Registry) addCmd(name string, handlers []any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cmds = append(r.cmds, &Cmd{Name: name, Handlers: handlers})
}

// All returns all registered commands.
func (r *Registry) All() []*Cmd {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Cmd, len(r.cmds))
	copy(out, r.cmds)
	return out
}
