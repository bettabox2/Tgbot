package menu

import "sync"

// BuilderFunc is a function that configures a menu using a Builder.
type BuilderFunc func(*Builder)

// Registry stores named menu definitions.
type Registry struct {
	mu    sync.RWMutex
	menus map[string]BuilderFunc
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{menus: make(map[string]BuilderFunc)}
}

// Add registers a named menu. fn is called at render time with a fresh Builder.
func (r *Registry) Add(name string, fn BuilderFunc) *Registry {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.menus[name] = fn
	return r
}

// Get returns the builder function for name, or (nil, false) if not found.
func (r *Registry) Get(name string) (BuilderFunc, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	fn, ok := r.menus[name]
	return fn, ok
}

