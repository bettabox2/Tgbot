// Package billing defines subscription plans and their associated quotas and feature flags.
package billing

import "sync"

// Plan describes a subscription tier.
type Plan struct {
	ID           string
	MonthlyPrice string            // "" means free
	Currency     string
	DailyQuotas  map[string]int64  // quota key → daily limit; -1 = unlimited
	FeatureFlags []string
	IsUnlimited  bool
}

// HasFlag reports whether the plan grants featureFlag.
func (p *Plan) HasFlag(featureFlag string) bool {
	for _, f := range p.FeatureFlags {
		if f == featureFlag {
			return true
		}
	}
	return false
}

// DailyLimit returns the daily quota limit for key, and whether it was found.
// -1 means unlimited; 0 means not defined (effectively zero).
func (p *Plan) DailyLimit(key string) (int64, bool) {
	if p.IsUnlimited {
		return -1, true
	}
	v, ok := p.DailyQuotas[key]
	return v, ok
}

// PlanOption is a functional option for configuring a Plan.
type PlanOption func(*Plan)

// PlanRegistry holds all registered subscription plans.
type PlanRegistry struct {
	mu    sync.RWMutex
	plans map[string]*Plan
	order []string
}

// NewPlanRegistry creates an empty registry.
func NewPlanRegistry() *PlanRegistry {
	return &PlanRegistry{plans: make(map[string]*Plan)}
}

// Plan registers a named plan with the given options.
func (r *PlanRegistry) Plan(id string, opts ...PlanOption) {
	p := &Plan{
		ID:          id,
		DailyQuotas: make(map[string]int64),
	}
	for _, opt := range opts {
		opt(p)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.plans[id]; !exists {
		r.order = append(r.order, id)
	}
	r.plans[id] = p
}

// Get returns the plan with the given id, or nil if not found.
func (r *PlanRegistry) Get(id string) *Plan {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.plans[id]
}

// All returns all plans in registration order.
func (r *PlanRegistry) All() []*Plan {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Plan, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.plans[id])
	}
	return out
}
