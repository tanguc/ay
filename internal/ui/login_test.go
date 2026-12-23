package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

type fakeBackend struct {
	who     SignedIn
	err     error
	saveErr error
	ctx     context.Context
	saved   string
}

func (b *fakeBackend) SignIn(ctx context.Context, p string, url func(string)) (SignedIn, error) {
	b.ctx = ctx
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
	b.saved = p + "/" + n + "/" + who
	return Account{Provider: p, Name: n, Identity: who, Command: b.Command(p, n)}, b.saveErr
}
func (b *fakeBackend) Copy(u string) (string, error) { return "copied " + u, nil }

func newLogin(b *fakeBackend) *Login {
	l := &Login{Backend: b, Providers: []Provider{{"claude", "Claude"}, {"codex", "Codex"}}}
	l.Init()
	return l
}

// run feeds a command's message back, as the program would
func run(l *Login, cmd tea.Cmd) {
	if cmd != nil {
		l.Update(cmd())
	}
}

func TestLoginNamesAnAccount(t *testing.T) {
	b := &fakeBackend{who: SignedIn{Identity: "foobar@gmail.com", Name: "foobar"}}
	l := newLogin(b)
	cmd := press(l, "up", "down", "down", "enter")
	l.Update(urlMsg{l.run, "https://example.com/x"})
	if s := screen(l); !strings.Contains(s, "https://example.com/x") || !strings.Contains(s, "Sign in to Codex") {
		t.Fatalf("wait page:\n%s", s)
	}
	run(l, press(l, "c"))
	if !strings.Contains(screen(l), "copied https://example.com/x") {
		t.Error("c did not copy")
	}
	run(l, cmd)
	if s := screen(l); !strings.Contains(s, "Signed in as foobar@gmail.com") || !strings.Contains(s, "Command: ay-codex-foobar") {
		t.Fatalf("name page:\n%s", s)
	}
	press(l, "2")
	if !strings.Contains(screen(l), "Command: ay-codex-foobar2") {
		t.Error("the preview did not follow")
	}
	press(l, "ctrl+u", "taken")
	if s := screen(l); !strings.Contains(s, "name not free: taken") || strings.Contains(s, "ay-codex-taken") {
		t.Errorf("no inline error:\n%s", s)
	}
	if press(l, "enter") != nil {
		t.Error("a taken name was saved")
	}
	press(l, "ctrl+u")
	l.Update(tea.PasteMsg{Content: "mine\n"})
	run(l, press(l, "enter"))
	if b.saved != "codex/mine/foobar@gmail.com" || !strings.Contains(screen(l), "ay-codex-mine") {
		t.Errorf("saved %q:\n%s", b.saved, screen(l))
	}
	// No is preselected
	if !quits(press(l, "enter")) || l.Left || len(l.Accounts) != 1 {
		t.Errorf("left %v accounts %v", l.Left, l.Accounts)
	}
}

func TestLoginAddsAnother(t *testing.T) {
	b := &fakeBackend{who: SignedIn{Name: "one", Known: &Account{Name: "one", Command: "ay-one"}}}
	l := newLogin(b)
	run(l, press(l, "enter"))
	if !strings.Contains(screen(l), "was set up before") {
		t.Errorf("known account:\n%s", screen(l))
	}
	press(l, "left", "enter")
	if l.page != pickPage {
		t.Fatalf("page %v", l.page)
	}
	press(l, "esc")
	if !l.Left || len(l.Accounts) != 1 {
		t.Errorf("left %v accounts %v", l.Left, l.Accounts)
	}
}

func TestCancelledSignInIsIgnored(t *testing.T) {
	b := &fakeBackend{who: SignedIn{Name: "late"}}
	l := newLogin(b)
	cmd := press(l, "enter")
	msg := cmd()
	press(l, "esc")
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

func TestLoginErrors(t *testing.T) {
	b := &fakeBackend{err: errors.New("gateway\x1b[2J said no")}
	l := newLogin(b)
	run(l, press(l, "enter"))
	if l.page != pickPage || !strings.Contains(screen(l), "That did not work: gateway said no") {
		t.Errorf("page %v:\n%s", l.page, screen(l))
	}
	b.err, b.who, b.saveErr = nil, SignedIn{Identity: "a@b.c", Name: "x"}, errors.New("disk full")
	run(l, press(l, "enter"))
	run(l, press(l, "enter"))
	if l.page != namePage || !strings.Contains(screen(l), "disk full") {
		t.Errorf("page %v:\n%s", l.page, screen(l))
	}
	if press(l, "esc"); !l.Left || l.Unnamed != "a@b.c" {
		t.Errorf("left %v unnamed %q", l.Left, l.Unnamed)
	}
}
