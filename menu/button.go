// Package menu provides a declarative inline-keyboard menu registry.
package menu

// Predicate is evaluated at render time to decide whether a Btn is shown.
// The ctx argument is a *botapp.Ctx passed as any to avoid import cycles.
type Predicate func(ctx any) bool

// Btn is an inline keyboard button definition.
// Use the Button constructor to create one.
type Btn struct {
	Label     string
	Callback  string
	predicate Predicate
}

// Button is the package-level constructor for inline menu buttons:
//
//	menu.Button("Label", "callback.data")
func Button(label, callback string) *Btn {
	return &Btn{Label: label, Callback: callback}
}

// OnlyWhen attaches a visibility predicate to the button. The button is
// rendered only when the predicate returns true for the current request Ctx.
func (b *Btn) OnlyWhen(p Predicate) *Btn {
	b.predicate = p
	return b
}

// Visible reports whether the button should be shown for the given ctx.
func (b *Btn) Visible(ctx any) bool {
	if b.predicate == nil {
		return true
	}
	return b.predicate(ctx)
}
