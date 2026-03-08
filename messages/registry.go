// Package messages provides a registry for localised message templates.
// Templates support {placeholder} interpolation via Data maps.
package messages

import (
	"fmt"
	"strings"
	"sync"
)

// Registry stores message templates keyed by dot-notation paths (e.g. "quota.exceeded").
type Registry struct {
	mu       sync.RWMutex
	messages map[string]string
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{messages: make(map[string]string)}
}

// Get returns the message template for key, or ("", false) if not found.
func (r *Registry) Get(key string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.messages[key]
	return v, ok
}

// set stores a message under key (internal, used by Group and loader).
func (r *Registry) set(key, template string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages[key] = template
}

// Interpolate retrieves the template for key, substitutes {placeholder} tokens
// from data, and returns the result. Returns an error if key is not found.
func (r *Registry) Interpolate(key string, data map[string]any) (string, error) {
	tmpl, ok := r.Get(key)
	if !ok {
		return "", fmt.Errorf("messages: key %q not found", key)
	}
	return Interpolate(tmpl, data), nil
}

// Interpolate replaces {key} tokens in template with values from data.
func Interpolate(template string, data map[string]any) string {
	if len(data) == 0 {
		return template
	}
	args := make([]string, 0, len(data)*2)
	for k, v := range data {
		args = append(args, "{"+k+"}", fmt.Sprintf("%v", v))
	}
	return strings.NewReplacer(args...).Replace(template)
}

// Group is a scoped view of the Registry that prefixes all keys with a group name.
type Group struct {
	registry *Registry
	prefix   string
}

// Add registers a message template under the group. The full key will be "group.key".
func (g *Group) Add(key, template string) *Group {
	g.registry.set(g.prefix+"."+key, template)
	return g
}

// Group configures the Registry by calling fn with a named Group.
func (r *Registry) Group(name string, fn func(*Group)) *Registry {
	fn(&Group{registry: r, prefix: name})
	return r
}
