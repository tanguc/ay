package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var keys = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "tab": {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift}, "space": {Code: tea.KeySpace, Text: " "},
	"backspace": {Code: tea.KeyBackspace}, "home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl}, "ctrl+v": {Code: 'v', Mod: tea.ModCtrl},
}

// press sends keys by name; anything else is typed. It returns the command
// of the last key.
func press(m tea.Model, names ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, n := range names {
		if k, ok := keys[n]; ok {
			_, cmd = m.Update(k)
			continue
		}
		for _, r := range n {
			_, cmd = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return cmd
}

func screen(m tea.Model) string { return ansi.Strip(m.View().Content) }

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func testForm() *Form {
	hasA := func(f *Form) string {
		if f.On("parts", "a") {
			return ""
		}
		return "needs a"
	}
	f := &Form{Title: "T", Sub: "S", Button: "Install", Rows: []*Row{
		{ID: "parts", Label: "Parts", Kind: Checks, Options: []Option{
			{ID: "a", Label: "a", On: true, Help: "help a"}, {ID: "b", Label: "b", On: true, Needs: hasA}, {ID: "c", Label: "c"}}},
		{ID: "host", Label: "Host", Kind: Text, Value: "me", Hidden: func(f *Form) bool { return !f.On("parts", "c") },
			Check: func(s string) error {
				if strings.Contains(s, " ") {
					return errors.New("no spaces")
				}
				return nil
			}},
		{ID: "pick", Label: "Pick", Kind: Choice, Options: []Option{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}, {ID: "three", Label: "Three"}}},
		{ID: "last", Label: "Last", Kind: Choice, Needs: hasA, Options: []Option{{ID: "yes", Label: "Yes"}, {ID: "no", Label: "No"}}},
	}}
	f.Init()
	return f
}

func TestEnterAllTheWayKeepsTheDefaults(t *testing.T) {
	f := testForm()
	// one Enter per question, not per check
	if cmd := press(f, "enter", "enter", "enter"); cmd != nil || f.Done {
		t.Fatal("done before the button")
	}
	if cmd := press(f, "enter"); !quits(cmd) || !f.Done || f.Left {
		t.Fatalf("done %v left %v", f.Done, f.Left)
	}
	if !f.On("parts", "a") || !f.On("parts", "b") || f.On("parts", "c") || f.Chosen("pick") != "one" || f.Chosen("last") != "yes" || f.Text("host") != "" {
		t.Error("defaults changed")
	}
}

func TestGoingBackChangesAnAnswer(t *testing.T) {
	f := testForm()
	press(f, "enter", "right", "enter", "enter") // pick two, now on the button
	if f.Chosen("pick") != "two" {
		t.Fatalf("pick %q", f.Chosen("pick"))
	}
	press(f, "up", "up", "right", "down", "down", "enter")
	if !f.Done || f.Chosen("pick") != "three" || f.Chosen("last") != "yes" {
		t.Errorf("done %v pick %q last %q", f.Done, f.Chosen("pick"), f.Chosen("last"))
	}
}

func TestChoiceKeys(t *testing.T) {
	f := testForm()
	press(f, "enter")
	for _, s := range []struct{ key, want string }{
		{"left", "one"}, {"right", "two"}, {"right", "three"}, {"right", "three"}, {"space", "one"}, {"space", "two"}, {"left", "one"}, {"x", "one"},
	} {
		press(f, s.key)
		if got := f.Chosen("pick"); got != s.want {
			t.Errorf("after %s: %q, want %q", s.key, got, s.want)
		}
	}
}

func TestCheckKeysAndEnds(t *testing.T) {
	f := testForm()
	press(f, "up", "shift+tab", "space")
	if f.On("parts", "a") {
		t.Error("space did not turn a off")
	}
	press(f, "right")
	if !f.On("parts", "a") {
		t.Error("right did not turn a on")
	}
	press(f, "left", "left")
	if f.On("parts", "a") {
		t.Error("left did not turn a off")
	}
	for range 20 {
		press(f, "down")
	}
	if f.current() != nil {
		t.Error("down does not end on the button")
	}
	if cmd := press(f, "space"); cmd != nil || f.Done {
		t.Error("space must not install")
	}
}

func TestAnOptionThatNeedsAnotherKeepsItsAnswer(t *testing.T) {
	f := testForm()
	press(f, "space")
	if f.On("parts", "b") || f.Asked("last") || f.Chosen("last") != "" {
		t.Error("b and last count without a")
	}
	if !strings.Contains(screen(f), "needs a") {
		t.Error("the reason is not shown")
	}
	// b is skipped
	if press(f, "down"); f.at != (stop{0, 2}) {
		t.Errorf("focus at %v", f.at)
	}
	press(f, "up", "space")
	if !f.On("parts", "b") || f.Chosen("last") != "yes" {
		t.Error("the answers did not come back")
	}
}

func TestTextRow(t *testing.T) {
	f := testForm()
	press(f, "down", "down", "space", "down", "2")
	if f.Text("host") != "me2" {
		t.Fatalf("typed: %q", f.Text("host"))
	}
	press(f, "home", "x", "end", "backspace")
	if f.Text("host") != "xme" {
		t.Fatalf("edited: %q", f.Text("host"))
	}
	f.Update(tea.PasteMsg{Content: "  @host\x1b[2J\n"})
	if f.Text("host") != "xme@host" {
		t.Fatalf("pasted: %q", f.Text("host"))
	}
	press(f, "ctrl+v", "space", "y")
	if !strings.Contains(screen(f), "no spaces") {
		t.Error("the error is not shown while typing")
	}
	press(f, "enter", "enter", "enter")
	if cmd := press(f, "enter"); cmd != nil || f.Done || f.current().ID != "host" {
		t.Error("installed with a wrong answer")
	}
	press(f, "ctrl+u", "ok", "enter", "enter", "enter", "enter")
	if !f.Done || f.Text("host") != "ok" {
		t.Errorf("done %v host %q", f.Done, f.Text("host"))
	}
}

func TestLeaving(t *testing.T) {
	for _, k := range []string{"esc", "ctrl+c"} {
		f := testForm()
		if cmd := press(f, "down", k); !quits(cmd) || !f.Left || f.Done {
			t.Errorf("%s: left %v done %v", k, f.Left, f.Done)
		}
	}
}

func TestEverySizeKeepsTheFocusInView(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 60, Height: 24}, {Width: 50, Height: 9}, {Width: 20, Height: 5}} {
		f := testForm()
		f.Update(size)
		for range 7 {
			lines := strings.Split(screen(f), "\n")
			if len(lines) > size.Height {
				t.Errorf("%v: %d lines", size, len(lines))
			}
			seen := false
			for _, l := range lines {
				if ansi.StringWidth(l) > size.Width {
					t.Errorf("%v: too wide: %q", size, l)
				}
				seen = seen || strings.Contains(l, "> ") || size.Width <= 22 && f.at.row == 0
			}
			if !seen {
				t.Errorf("%v: focus %v not in view:\n%s", size, f.at, screen(f))
			}
			press(f, "down")
		}
	}
}

func TestTheScreenKeepsItsHeight(t *testing.T) {
	f := testForm()
	want := strings.Count(screen(f), "\n")
	for range 6 {
		press(f, "down")
		if got := strings.Count(screen(f), "\n"); got != want {
			t.Errorf("focus %v: %d lines, was %d", f.at, got, want)
		}
	}
}
