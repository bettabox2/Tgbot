package menu

import tele "gopkg.in/telebot.v3"

// Builder accumulates rows of Buttons to form a menu message.
type Builder struct {
	text string
	rows [][]*Btn
}

// NewBuilder returns a new Builder.
func NewBuilder() *Builder {
	return &Builder{}
}

// Text sets the message text sent with the keyboard.
func (mb *Builder) Text(text string) *Builder {
	mb.text = text
	return mb
}

// Row appends a row of buttons to the keyboard.
func (mb *Builder) Row(buttons ...*Btn) *Builder {
	row := make([]*Btn, len(buttons))
	copy(row, buttons)
	mb.rows = append(mb.rows, row)
	return mb
}

// Build renders the keyboard into a tele.ReplyMarkup, applying predicates
// from the given ctx (passed as any to avoid import cycles).
// Returns the menu text and the assembled reply markup.
func (mb *Builder) Build(ctx any) (string, *tele.ReplyMarkup) {
	markup := &tele.ReplyMarkup{}

	for _, row := range mb.rows {
		var btns []tele.InlineButton
		for _, btn := range row {
			if !btn.Visible(ctx) {
				continue
			}
			b := markup.Data(btn.Label, btn.Callback)
			btns = append(btns, *b.Inline())
		}
		if len(btns) > 0 {
			markup.InlineKeyboard = append(markup.InlineKeyboard, btns)
		}
	}

	return mb.text, markup
}
