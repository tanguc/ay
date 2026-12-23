package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type Kind int

const (
	Checks Kind = iota // any number of options on
	Choice             // one option
	Text               // a line the user can edit
)

type Option struct {
	ID, Label string
	Note      string // short, next to the option (Checks) or the row (Choice)
	Help      string // shown at the bottom while the option has the focus
	On        bool   // Checks only
	// Needs says why the option cannot be used now, empty when it can.
	// What the user chose is kept and counts again once it can.
	Needs func(*Form) string
}

type Row struct {
	ID, Label string
	Kind      Kind
	Options   []Option
	Sel       int // Choice: index of the chosen option

	Value string // Text: the first value
	Empty string // Text: shown in an empty field without the focus
	Help  string // Text
	Check func(string) error

	KeepNote bool // the note must stay readable in a narrow window
	Needs    func(*Form) string
	Hidden   func(*Form) bool

	input textinput.Model
}

// Form shows every question on one screen. The focus can go to any of them
// at any time; the answers are whatever the rows hold when Button is
// pressed.
type Form struct {
	Title, Sub string
	Rows       []*Row
	Button     string

	Done bool // Button was pressed
	Left bool // Esc or Ctrl-C

	at     stop
	width  int
	height int
}

// stop is a place the focus can be: an option of a Checks row, a whole
// row, or the button (row == len(Rows)).
type stop struct{ row, opt int }

func (f *Form) Init() tea.Cmd {
	for _, r := range f.Rows {
		if r.Kind == Text {
			r.input = newInput(r.Value, 100)
		}
	}
	if f.width == 0 {
		f.width, f.height = 80, 24
	}
	f.at = f.stops()[0]
	f.syncFocus()
	return nil
}

func (f *Form) button() stop { return stop{row: len(f.Rows)} }

func (f *Form) stops() []stop {
	var out []stop
	for i, r := range f.Rows {
		if f.hidden(r) || f.rowNeeds(r) != "" {
			continue
		}
		if r.Kind != Checks {
			out = append(out, stop{row: i})
			continue
		}
		for j := range r.Options {
			if f.optNeeds(r, j) == "" {
				out = append(out, stop{i, j})
			}
		}
	}
	return append(out, f.button())
}

func (f *Form) hidden(r *Row) bool { return r.Hidden != nil && r.Hidden(f) }

func (f *Form) rowNeeds(r *Row) string {
	if r.Needs == nil {
		return ""
	}
	return r.Needs(f)
}

func (f *Form) optNeeds(r *Row, i int) string {
	if r.Options[i].Needs == nil {
		return ""
	}
	return r.Options[i].Needs(f)
}

func (f *Form) row(id string) *Row {
	for _, r := range f.Rows {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// Asked reports a row the user can see and answer.
func (f *Form) Asked(id string) bool {
	r := f.row(id)
	return r != nil && !f.hidden(r) && f.rowNeeds(r) == ""
}

// On reports a Checks option that is on and usable.
func (f *Form) On(id, opt string) bool {
	r := f.row(id)
	if r == nil {
		return false
	}
	for i, o := range r.Options {
		if o.ID == opt {
			return o.On && f.optNeeds(r, i) == ""
		}
	}
	return false
}

// Chosen is the option a Choice row is on, or empty when it was not asked.
func (f *Form) Chosen(id string) string {
	if !f.Asked(id) {
		return ""
	}
	r := f.row(id)
	return r.Options[r.Sel].ID
}

// Text is what a Text row holds, or empty when it was not asked.
func (f *Form) Text(id string) string {
	if !f.Asked(id) {
		return ""
	}
	return strings.TrimSpace(f.row(id).input.Value())
}

func (f *Form) current() *Row {
	if f.at.row < len(f.Rows) {
		return f.Rows[f.at.row]
	}
	return nil
}

func (f *Form) move(by int) {
	stops := f.stops()
	for i, s := range stops {
		if s == f.at {
			f.at = stops[min(max(i+by, 0), len(stops)-1)]
			break
		}
	}
	f.syncFocus()
}

// next is Enter: to the first stop of the following row.
func (f *Form) next() {
	for _, s := range f.stops() {
		if s.row > f.at.row {
			f.at = s
			break
		}
	}
	f.syncFocus()
}

func (f *Form) syncFocus() {
	for i, r := range f.Rows {
		if r.Kind != Text {
			continue
		}
		if i == f.at.row {
			r.input.Focus()
		} else {
			r.input.Blur()
		}
	}
}

func (f *Form) rowError(r *Row) error {
	if r.Kind != Text || r.Check == nil || f.hidden(r) || f.rowNeeds(r) != "" {
		return nil
	}
	return r.Check(strings.TrimSpace(r.input.Value()))
}

func (f *Form) press() tea.Cmd {
	for i, r := range f.Rows {
		if f.rowError(r) != nil {
			f.at = stop{row: i}
			f.syncFocus()
			return nil
		}
	}
	f.Done = true
	return tea.Quit
}

func (f *Form) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		if m.Width > 0 && m.Height > 0 {
			f.width, f.height = m.Width, m.Height
		}
	case tea.PasteMsg:
		if r := f.current(); r != nil && r.Kind == Text {
			typeInto(&r.input, m)
		}
	case tea.KeyPressMsg:
		return f, f.key(m)
	}
	return f, nil
}

func (f *Form) key(m tea.KeyPressMsg) tea.Cmd {
	r := f.current()
	switch m.String() {
	case "ctrl+c", "esc":
		f.Left = true
		return tea.Quit
	case "up", "shift+tab":
		f.move(-1)
		return nil
	case "down", "tab":
		f.move(1)
		return nil
	case "enter":
		if r == nil {
			return f.press()
		}
		f.next()
		return nil
	}
	if r == nil {
		return nil
	}
	switch r.Kind {
	case Text:
		typeInto(&r.input, m)
	case Checks:
		switch m.String() {
		case "space":
			r.Options[f.at.opt].On = !r.Options[f.at.opt].On
		case "right":
			r.Options[f.at.opt].On = true
		case "left":
			r.Options[f.at.opt].On = false
		}
	case Choice:
		switch m.String() {
		case "space":
			r.Sel = (r.Sel + 1) % len(r.Options)
		case "right":
			r.Sel = min(r.Sel+1, len(r.Options)-1)
		case "left":
			r.Sel = max(r.Sel-1, 0)
		}
	}
	return nil
}

// column where the answers start: marker, longest label, gap
const valueCol = 22

func (f *Form) View() tea.View {
	p := page{body: header(f.Title, f.Sub, f.width)}
	room := f.width - valueCol
	for i, r := range f.Rows {
		if f.hidden(r) {
			continue
		}
		focused := f.at.row == i
		if focused {
			p.focus = len(p.body)
		}
		label, needs := r.Label, f.rowNeeds(r)
		switch {
		case needs != "":
			p.body = append(p.body, "  "+paint(faint, pad(label, valueCol-2)+needs))
		case r.Kind == Checks:
			for j, o := range r.Options {
				here := focused && f.at.opt == j
				if here {
					p.focus = len(p.body)
				}
				p.body = append(p.body, f.checkLine(r, j, o, label, here))
				label = ""
			}
		case r.Kind == Choice:
			line := left(label, focused) + radios(r, focused)
			note := r.Options[r.Sel].Note
			switch used := radioWidth(r); {
			case note == "":
			case used+2+len(note) <= room:
				line += "  " + paint(faint, note)
			case r.KeepNote:
				line += "\n" + strings.Repeat(" ", valueCol) + paint(faint, note)
			}
			p.body = append(p.body, strings.Split(line, "\n")...)
		case r.Kind == Text:
			// one column spare for the cursor after the last character
			r.input.SetWidth(room - 1)
			if focused {
				p.cursor = inputCursor(r.input, valueCol, len(p.body))
			}
			text := r.input.View()
			if !focused && r.input.Value() == "" {
				text = paint(faint, r.Empty)
			}
			p.body = append(p.body, left(label, focused)+text)
		}
	}
	onButton := f.current() == nil
	button := "[ " + f.Button + " ]"
	p.body = append(p.body, "")
	if onButton {
		p.focus = len(p.body)
		p.body = append(p.body, paint(accent, "> ")+paint(bold+reverse, button))
	} else {
		p.body = append(p.body, "  "+button)
	}
	p.footer = append([]string{""}, f.help()...)
	p.footer = append(p.footer, "", paint(faint, f.keys()))
	return p.view(f.width, f.height)
}

func left(label string, focused bool) string {
	if focused {
		return paint(accent, "> "+pad(label, valueCol-2))
	}
	return "  " + pad(label, valueCol-2)
}

func (f *Form) checkLine(r *Row, j int, o Option, label string, focused bool) string {
	names := 0
	for _, x := range r.Options {
		names = max(names, len(x.Label))
	}
	box, note := "[ ] ", o.Note
	if o.On {
		box = "[x] "
	}
	// the marker sits at the option, the label only when the row has the focus
	head := "  " + pad(label, valueCol-4)
	if f.at.row < len(f.Rows) && f.Rows[f.at.row] == r {
		head = paint(accent, head)
	}
	if needs := f.optNeeds(r, j); needs != "" {
		return head + "  " + paint(faint, "[ ] "+pad(o.Label, names+2)+needs)
	}
	name := box + o.Label
	mark := "  "
	if focused {
		name, mark = paint(bold, name), paint(accent, "> ")
	}
	return head + mark + pad(name, names+6) + paint(faint, note)
}

func radios(r *Row, focused bool) string {
	var parts []string
	for i, o := range r.Options {
		switch {
		case i != r.Sel:
			parts = append(parts, "( ) "+o.Label)
		case focused:
			parts = append(parts, paint(bold, "(x) "+o.Label))
		default:
			parts = append(parts, "(x) "+o.Label)
		}
	}
	return strings.Join(parts, "  ")
}

func radioWidth(r *Row) int {
	n := 2 * (len(r.Options) - 1)
	for _, o := range r.Options {
		n += 4 + len(o.Label)
	}
	return n
}

// help is as tall as the longest help text at this width, so moving the
// focus never shifts the screen.
func (f *Form) help() []string {
	tall, text := 1, ""
	see := func(s string, here bool) {
		tall = max(tall, len(wrap(s, f.width)))
		if here {
			text = s
		}
	}
	for i, r := range f.Rows {
		if f.hidden(r) {
			continue
		}
		if r.Kind == Text {
			see(r.Help, f.at.row == i)
		}
		for j, o := range r.Options {
			here := f.at.row == i && (r.Kind == Checks && f.at.opt == j || r.Kind == Choice && r.Sel == j)
			see(o.Help, here)
		}
	}
	lines := wrap(text, f.width)
	if r := f.current(); r != nil {
		if err := f.rowError(r); err != nil {
			lines = wrap(clean(err.Error()), f.width)
			for i := range lines {
				lines[i] = paint(red, lines[i])
			}
		}
	} else {
		lines = wrap(fmt.Sprintf("Press Enter to %s. Nothing has been changed so far.", strings.ToLower(f.Button)), f.width)
	}
	for len(lines) < tall {
		lines = append(lines, "")
	}
	return lines
}

func (f *Form) keys() string {
	r := f.current()
	switch {
	case r == nil:
		return "Up go back   Enter " + strings.ToLower(f.Button) + "   Esc leave"
	case r.Kind == Text:
		return "Up/Down move   type to edit   Enter next   Esc leave"
	}
	return "Up/Down move   Space change   Enter next   Esc leave"
}
