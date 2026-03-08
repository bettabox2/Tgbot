// Package feature provides named, self-contained feature units for botapp.
//
// A Feature groups commands and callbacks with plan gates and quota costs.
// At Run() time the root botapp bakes the feature constraints as middleware
// prepended to each handler in the feature.
package feature

// Cmd is a command registered inside a Feature.
type Cmd struct {
	Name     string
	Handlers []any // last is HandlerFunc; preceding are MiddlewareFunc
}

// Cb is a callback registered inside a Feature.
type Cb struct {
	Pattern  string
	Handlers []any
}

// Feature is a named unit of bot functionality.
type Feature struct {
	Name          string
	Commands      []*Cmd
	Callbacks     []*Cb
	RequiredPlans []string
	RequiredFlags []string
	QuotaKey      string
	QuotaCost     int64
}

// Builder is the DSL for configuring a Feature.
type Builder struct {
	f *Feature
}

// NewBuilder returns a Builder for the given feature name.
func NewBuilder(name string) *Builder {
	return &Builder{f: &Feature{Name: name}}
}

// Build returns the assembled Feature. Called by the framework after the
// user's builder function returns.
func (b *Builder) Build() *Feature {
	return b.f
}

// Command adds a command handler to the feature.
func (b *Builder) Command(name string, handlers ...any) *Builder {
	b.f.Commands = append(b.f.Commands, &Cmd{Name: name, Handlers: handlers})
	return b
}

// Callback adds a callback handler to the feature.
func (b *Builder) Callback(pattern string, handlers ...any) *Builder {
	b.f.Callbacks = append(b.f.Callbacks, &Cb{Pattern: pattern, Handlers: handlers})
	return b
}

// RequiresPlan restricts the feature to users whose plan is in the given list.
func (b *Builder) RequiresPlan(plans ...string) *Builder {
	b.f.RequiredPlans = append(b.f.RequiredPlans, plans...)
	return b
}

// RequiresFeatureFlag restricts the feature to users whose plan grants flag.
func (b *Builder) RequiresFeatureFlag(flag string) *Builder {
	b.f.RequiredFlags = append(b.f.RequiredFlags, flag)
	return b
}

// ConsumesQuota deducts n quota units from key on every successful request.
func (b *Builder) ConsumesQuota(key string, n int64) *Builder {
	b.f.QuotaKey = key
	b.f.QuotaCost = n
	return b
}
