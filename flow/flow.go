// Package flow implements multi-step conversational flows backed by Postgres.
package flow

// ExpectType describes what input a flow step expects from the user.
type ExpectType int

const (
	// TextInput expects a free-form text message.
	TextInput ExpectType = iota
	// CallbackData expects an inline-keyboard callback.
	CallbackData
	// Any accepts both text messages and callbacks.
	Any
)

// Option is a keyboard choice presented to the user during a flow step.
type Option struct {
	Label string
	Value string
}

// Opt is the constructor for keyboard options.
func Opt(label, value string) Option {
	return Option{Label: label, Value: value}
}

// Step defines one stage of a multi-step flow.
type Step struct {
	Name     string
	SendText string
	Expect   ExpectType
	SaveKey  string // dot-notation field path saved to user fields or flow data
	NextStep string
	ThenFn   any      // func(*botapp.Ctx) error — stored as any to avoid import cycle
	Keyboard []Option // shown when Expect == CallbackData
}

// StepBuilder provides a chainable DSL for configuring a Step.
type StepBuilder struct {
	step  *Step
	owner *Builder
}

// Send sets the message text sent to the user when this step starts.
func (sb *StepBuilder) Send(text string) *StepBuilder {
	sb.step.SendText = text
	return sb
}

// Expect specifies what kind of input the step waits for.
func (sb *StepBuilder) Expect(t ExpectType) *StepBuilder {
	sb.step.Expect = t
	return sb
}

// Save specifies the key under which the user's input is stored.
func (sb *StepBuilder) Save(key string) *StepBuilder {
	sb.step.SaveKey = key
	return sb
}

// Next specifies the name of the step to transition to after input is received.
func (sb *StepBuilder) Next(stepName string) *StepBuilder {
	sb.step.NextStep = stepName
	return sb
}

// Then sets a handler function executed after the step's data is saved.
// fn must be func(*botapp.Ctx) error.
func (sb *StepBuilder) Then(fn any) *StepBuilder {
	sb.step.ThenFn = fn
	return sb
}

// Keyboard sets inline keyboard options for this step.
func (sb *StepBuilder) Keyboard(opts ...Option) *StepBuilder {
	sb.step.Keyboard = opts
	return sb
}

// Step returns the parent Builder for chaining another step.
func (sb *StepBuilder) Step(name string) *StepBuilder {
	return sb.owner.Step(name)
}

// Builder is the DSL for defining a Flow.
type Builder struct {
	flow *Flow
}

// NewBuilder returns a Builder for the given flow name.
func NewBuilder(name string) *Builder {
	return &Builder{flow: &Flow{Name: name}}
}

// Build returns the assembled Flow.
func (b *Builder) Build() *Flow {
	return b.flow
}

// Step declares a new step in the flow. Returns a StepBuilder for configuration.
func (b *Builder) Step(name string) *StepBuilder {
	s := &Step{Name: name}
	b.flow.Steps = append(b.flow.Steps, s)
	return &StepBuilder{step: s, owner: b}
}

// Flow is the compiled representation of a multi-step conversation.
type Flow struct {
	Name  string
	Steps []*Step
}

// StepByName returns the step with the given name, or nil.
func (f *Flow) StepByName(name string) *Step {
	for _, s := range f.Steps {
		if s.Name == name {
			return s
		}
	}
	return nil
}
