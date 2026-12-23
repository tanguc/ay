package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var keys = map[string]tea.KeyPressMsg{
	"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"space": {Code: tea.KeySpace, Text: " "}, "backspace": {Code: tea.KeyBackspace}, "home": {Code: tea.KeyHome},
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

func screen(l *Login) string { return ansi.Strip(l.View().Content) }

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// run feeds a command's message back, as the program would, and returns
// what that leads to
func run(l *Login, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	_, next := l.Update(cmd())
	return next
}

func shows(t *testing.T, l *Login, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(screen(l), w) {
			t.Errorf("missing %q in:\n%s", w, screen(l))
		}
	}
}

type fakeBackend struct {
	who     SignedIn
	err     error
	saveErr error
	ctx     context.Context
	saved   []string
	pasted  <-chan string
}

func (b *fakeBackend) SignIn(ctx context.Context, p string, at func(Address), pasted <-chan string) (SignedIn, error) {
	b.ctx, b.pasted = ctx, pasted
	return b.who, b.err
}
func (b *fakeBackend) Check(p, n string) error {
	if n == "" || n == "taken" {
		return errors.New("name not free: " + n)
	}
	return nil
}
func (b *fakeBackend) Command(p, n string) string { return "ay-" + p + "-" + n }
func (b *fakeBackend) Save(p, n, who string) (Account, error) {
	b.saved = append(b.saved, p+"/"+n+"/"+who)
	return Account{Provider: p, Name: n, Identity: who, Command: b.Command(p, n), Known: b.who.Known}, b.saveErr
}

func newLogin(b *fakeBackend) *Login {
	l := &Login{Backend: b, Providers: []Provider{{ID: "claude", Label: "Claude"}, {ID: "codex", Label: "Codex", Hint: "a plan"}, {ID: "copilot", Label: "Copilot"}}}
	l.Init()
	return l
}

func signedIn(t *testing.T) (*Login, *fakeBackend) {
	t.Helper()
	b := &fakeBackend{who: SignedIn{Identity: "foobar@gmail.com", Name: "foobar"}}
	l := newLogin(b)
	run(l, press(l, "2"))
	if l.page != namePage {
		t.Fatalf("page %v:\n%s", l.page, screen(l))
	}
	return l, b
}

func TestListKeys(t *testing.T) {
	l := newLogin(&fakeBackend{})
	for _, s := range []struct {
		key  string
		want int
	}{{"up", 2}, {"down", 0}, {"j", 1}, {"j", 2}, {"j", 0}, {"k", 2}, {"left", 2}, {"right", 2}, {"space", 2}, {"9", 2}, {"0", 2}} {
		press(l, s.key)
		if l.sel != s.want || l.page != pickPage {
			t.Errorf("after %s: item %d page %v, want item %d", s.key, l.sel, l.page, s.want)
		}
	}
	shows(t, l, "> 3. Copilot", "  2. Codex    a plan", "1-3")
	if press(l, "2"); l.Provider != "codex" || l.page != waitPage {
		t.Errorf("2 chose %q, page %v", l.Provider, l.page)
	}
}

func TestQuestionBeforeTheInstall(t *testing.T) {
	ask := &Question{Label: "Thing", Title: "Install the thing?", Yes: "good", No: "bad", DidYes: "install it", DidNo: "leave it"}
	start := func() *Login {
		l := newLogin(nil)
		l.PickOnly, l.Ask = true, ask
		return l
	}
	l := start()
	press(l, "down", "enter")
	shows(t, l, "Account       Codex", "Install the thing?", "> Yes  good")
	for _, back := range []string{"left", "shift+tab", "esc"} {
		if press(l, back); l.page != pickPage || l.sel != 1 {
			t.Errorf("%s: page %v item %d", back, l.page, l.sel)
		}
		press(l, "enter")
	}
	// the changed answer is the one that counts
	press(l, "left", "down")
	if !quits(press(l, "enter", "enter")) || !l.Picked || !l.Yes || l.Provider != "copilot" {
		t.Errorf("picked %v yes %v provider %q", l.Picked, l.Yes, l.Provider)
	}
	if got := screen(l); got != "+ Account       Copilot\n+ Thing         install it\n" {
		t.Errorf("transcript %q", got)
	}
	for _, no := range [][]string{{"enter", "n"}, {"enter", "down", "enter"}, {"enter", "up", "enter"}} {
		if l = start(); !quits(press(l, no...)) || l.Yes || !l.Picked {
			t.Errorf("%v: yes %v picked %v", no, l.Yes, l.Picked)
		}
	}
	shows(t, l, "leave it")
	l = start()
	if !quits(press(l, "enter", "ctrl+c")) || l.Picked || screen(l) != "" {
		t.Errorf("ctrl+c: picked %v, left behind %q", l.Picked, screen(l))
	}
	l = start()
	l.Ask = nil
	if !quits(press(l, "enter")) || !l.Picked || screen(l) != "+ Account       Claude\n" {
		t.Errorf("without a question: picked %v %q", l.Picked, screen(l))
	}
}

func TestTheAddressIsPrintedInOnePiece(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("x", 300)
	for _, tc := range []struct {
		noBrowser bool
		code      string
		want      []string
	}{{false, "", []string{"Opening your browser for Codex"}}, {true, "AB-12", []string{"open this in a browser", "Enter this code there: AB-12"}}} {
		l := newLogin(&fakeBackend{})
		l.NoBrowser = tc.noBrowser
		press(l, "2")
		shows(t, l, "Starting the sign-in to Codex...")
		_, cmd := l.Update(addressMsg{l.run, Address{URL: long, Code: tc.code}})
		out := ansi.Strip(fmt.Sprintf("%+v", cmd()))
		for _, w := range append(tc.want, "Account       Codex", long) {
			if !strings.Contains(out, w) {
				t.Errorf("missing %q in %s", w, out)
			}
		}
		shows(t, l, "Waiting for the browser...")
	}
}

func TestNamingAnAccount(t *testing.T) {
	l, b := signedIn(t)
	shows(t, l, "Signed in     foobar@gmail.com", "> foobar", "Command: ay-codex-foobar")
	press(l, "2")
	shows(t, l, "Command: ay-codex-foobar2")
	press(l, "ctrl+u", "taken")
	shows(t, l, "name not free: taken")
	if strings.Contains(screen(l), "ay-codex-taken") || press(l, "enter") != nil {
		t.Error("a taken name was accepted")
	}
	press(l, "ctrl+u", "ctrl+v", "e", "home")
	l.Update(tea.PasteMsg{Content: "  min\x1b[2J\n"})
	run(l, press(l, "enter"))
	if b.saved[0] != "codex/mine/foobar@gmail.com" {
		t.Errorf("saved %q", b.saved)
	}
	shows(t, l, "Name          mine", "Add another account?", "> No")
	if !quits(press(l, "enter")) || len(l.Accounts) != 1 {
		t.Errorf("accounts %v", l.Accounts)
	}
	if got := screen(l); got != "+ Signed in     foobar@gmail.com\n+ Name          mine\n" {
		t.Errorf("transcript %q", got)
	}
}

func TestGoingBackFromTheName(t *testing.T) {
	for _, back := range []string{"up", "shift+tab"} {
		l, b := signedIn(t)
		press(l, "x", back)
		shows(t, l, "is signed in to Codex", "> 2. Codex")
		// the same one: no second sign-in, the typed name is still there
		if cmd := press(l, "enter"); cmd != nil || l.page != namePage || l.input.Value() != "foobarx" {
			t.Fatalf("page %v name %q", l.page, l.input.Value())
		}
		// another one: the first keeps its proposed name
		press(l, back)
		next := run(l, press(l, "1"))
		if len(b.saved) != 1 || b.saved[0] != "codex/foobar/foobar@gmail.com" || l.page != waitPage {
			t.Fatalf("saved %q page %v", b.saved, l.page)
		}
		run(l, next)
		shows(t, l, "Command: ay-claude-foobar")
	}
}

func TestLeavingKeepsTheAccount(t *testing.T) {
	l, b := signedIn(t)
	run(l, press(l, "x", "esc"))
	if l.page != donePage || b.saved[0] != "codex/foobar/foobar@gmail.com" {
		t.Errorf("esc: page %v saved %q", l.page, b.saved)
	}
	for _, how := range [][]string{{"ctrl+c"}, {"up", "ctrl+c"}, {"up", "esc"}} {
		l, b = signedIn(t)
		if next := run(l, press(l, how...)); !quits(next) || len(l.Accounts) != 1 || b.saved[0] != "codex/foobar/foobar@gmail.com" {
			t.Errorf("%v: accounts %v saved %q", how, l.Accounts, b.saved)
		}
		shows(t, l, "Name          foobar")
	}
	l, b = signedIn(t)
	b.saveErr = errors.New("disk full")
	if next := run(l, press(l, "ctrl+c")); !quits(next) || l.Unnamed != "foobar@gmail.com" || l.Err != "disk full" {
		t.Errorf("unnamed %q err %q", l.Unnamed, l.Err)
	}
	l, _ = signedIn(t)
	if press(l, "enter"); quits(press(l, "ctrl+c")) {
		t.Error("the first ctrl+c did not wait for the save")
	}
	if !quits(press(l, "ctrl+c")) || l.Unnamed == "" {
		t.Error("the second ctrl+c did not leave")
	}
}

func TestAddingAnother(t *testing.T) {
	b := &fakeBackend{who: SignedIn{Identity: "a@b.c", Known: true, Name: "one"}}
	l := newLogin(b)
	run(l, run(l, press(l, "enter")))
	shows(t, l, "one (set up before)")
	press(l, "y")
	if l.page != pickPage {
		t.Fatalf("page %v", l.page)
	}
	if !quits(press(l, "esc")) || len(l.Accounts) != 1 {
		t.Errorf("accounts %v", l.Accounts)
	}
}

func TestCancelledSignInIsIgnored(t *testing.T) {
	for _, back := range []string{"left", "shift+tab", "esc"} {
		b := &fakeBackend{who: SignedIn{Name: "late"}}
		l := newLogin(b)
		msg := press(l, "enter")()
		press(l, back)
		if b.ctx.Err() == nil {
			t.Error("the sign-in was not stopped")
		}
		if l.Update(msg); l.page != pickPage {
			t.Errorf("a cancelled sign-in moved to page %v", l.page)
		}
		press(l, "enter")
		if l.Update(msg); l.page != waitPage {
			t.Errorf("the first sign-in answered the second, page %v", l.page)
		}
	}
}

func TestErrors(t *testing.T) {
	b := &fakeBackend{err: errors.New("gateway\x1b[2J said no")}
	l := newLogin(b)
	run(l, press(l, "enter"))
	shows(t, l, "That did not work: gateway said no", "> 1. Claude")
	b.err, b.who, b.saveErr = nil, SignedIn{Identity: "a@b.c", Name: "x"}, errors.New("disk full")
	run(l, press(l, "enter"))
	run(l, press(l, "enter"))
	if l.page != namePage {
		t.Errorf("page %v", l.page)
	}
	shows(t, l, "That did not work: disk full")
}

func TestOneSignIn(t *testing.T) {
	b := &fakeBackend{who: SignedIn{Identity: "a@b.c", Name: "proposed"}}
	l := newLogin(b)
	l.Provider, l.SignInNow, l.Only, l.Name = "codex", true, true, "mine"
	cmd := l.Init()
	press(l, "left")
	if l.page != waitPage {
		t.Fatalf("left went to page %v", l.page)
	}
	shows(t, l, "Starting the sign-in to Codex")
	if next := run(l, run(l, cmd)); !quits(next) || b.saved[0] != "codex/mine/a@b.c" {
		t.Errorf("saved %q", b.saved)
	}
	shows(t, l, "Name          mine")

	b.err = errors.New("no such luck")
	l = newLogin(b)
	l.Provider, l.SignInNow, l.Only = "codex", true, true
	if next := run(l, l.Init()); !quits(next) || l.Failed != b.err {
		t.Errorf("failed %v", l.Failed)
	}
	// a name that is taken is refused before the browser opens
	l = newLogin(b)
	l.Only, l.Name = true, "taken"
	if press(l, "enter") != nil || l.page != pickPage {
		t.Errorf("page %v", l.page)
	}
	shows(t, l, "name not free: taken")
}

func TestPastedCallback(t *testing.T) {
	b := &fakeBackend{}
	l := newLogin(b)
	press(l, "1")()
	l.Update(tea.PasteMsg{Content: "nonsense"})
	l.Update(tea.PasteMsg{Content: " http://localhost:1455/callback?code=x&state=y\n"})
	l.Update(tea.PasteMsg{Content: "http://localhost/?code=again"})
	if got := <-b.pasted; got != "http://localhost:1455/callback?code=x&state=y" {
		t.Errorf("pasted %q", got)
	}
}

func TestAskOnly(t *testing.T) {
	l := newLogin(nil)
	l.AskOnly, l.Ask = true, &Question{Label: "Thing", Title: "Install?", DidYes: "yes"}
	l.Init()
	press(l, "left")
	if strings.Contains(screen(l), "Account") || strings.Contains(screen(l), "go back") {
		t.Errorf("screen:\n%s", screen(l))
	}
	if !quits(press(l, "enter")) || screen(l) != "+ Thing         yes\n" {
		t.Errorf("transcript %q", screen(l))
	}
}
