package users

// usersConfig holds the internal configuration built from Option values.
type usersConfig struct {
	fields   []fieldDef
	onCreate any // func(*botapp.Ctx) error — stored as any to avoid import cycle
	onDelete any // func(*botapp.Ctx) error
}

// Option is a functional option for the users Module.
type Option func(*usersConfig)

// OnCreate registers a handler called when a new user is first seen.
// fn must be func(*botapp.Ctx) error.
func OnCreate(fn any) Option {
	return func(c *usersConfig) { c.onCreate = fn }
}

// OnDelete registers a handler called when a user requests data deletion (GDPR).
// fn must be func(*botapp.Ctx) error.
func OnDelete(fn any) Option {
	return func(c *usersConfig) { c.onDelete = fn }
}

// WithField declares a custom user field with a default value.
func WithField(name string, typ FieldType, defaultValue any) Option {
	return func(c *usersConfig) {
		c.fields = append(c.fields, fieldDef{
			name:     name,
			typ:      typ,
			defValue: defaultValue,
		})
	}
}

// onCreate and onDelete accessor helpers used by the root package.
func (c *usersConfig) OnCreateFn() any { return c.onCreate }
func (c *usersConfig) OnDeleteFn() any { return c.onDelete }

// Config exposes the parsed options for the root package to inspect.
func (m *Module) Config() *usersConfig {
	cfg := &usersConfig{}
	for _, o := range m.opts {
		o(cfg)
	}
	return cfg
}
