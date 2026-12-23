package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/links"
	"github.com/tanguc/ay/internal/ui"
)

// setupDemo shows the installer's screens and ay login's with a made-up
// account. It reads no config, writes no file, starts no program and makes
// no request.
func (a *app) setupDemo() error {
	tty, err := ui.Open()
	if err != nil {
		return err
	}
	defer tty.Close()
	f := setupForm(setupFacts{Claude: "missing", RCFile: "~/.zshrc"})
	f.Title += " (demo, changes nothing)"
	if err := ui.Run(tty, f); err != nil {
		return err
	}
	if f.Left {
		fmt.Fprintln(a.stdout, "You left the setup. Nothing was installed or changed.")
		return errLeft
	}
	fmt.Fprintln(a.stdout, "Demo: nothing was installed. The installer would now use these answers:")
	for _, l := range setupAnswers(f) {
		k, v, _ := strings.Cut(l, "=")
		fmt.Fprintf(a.stdout, "  %-17s %s\n", k, v)
	}
	if f.Chosen("login") != "yes" {
		fmt.Fprintln(a.stdout, "\nNext: run ay login to sign in.")
		return nil
	}

	b := newDemoBackend()
	l := &ui.Login{Providers: uiProviders(), Backend: b, OnWait: b.done, WaitKeys: "Enter pretend you signed in"}
	if err := ui.Run(tty, l); err != nil {
		return err
	}
	printAccounts(a, l)
	if l.Left {
		return errLeft
	}
	return nil
}

func uiProviders() []ui.Provider {
	out := make([]ui.Provider, len(loginProviders))
	for i, p := range loginProviders {
		out[i] = ui.Provider{ID: p.id, Label: p.label}
	}
	return out
}

// printAccounts leaves the result in the normal terminal once the login
// screen is gone.
func printAccounts(a *app, l *ui.Login) {
	shown := map[string]bool{}
	for _, x := range l.Accounts {
		// the same account signed in twice
		if shown[x.Command] {
			continue
		}
		shown[x.Command] = true
		who := x.Identity
		if who == "" {
			who = x.Name
		}
		fmt.Fprintf(a.stdout, "\nSigned in as %s. To use it, run: %s\n", who, x.Command)
	}
	switch {
	case l.Unnamed != "":
		fmt.Fprintf(a.stdout, "\n%s is signed in but has no name yet. Run ay login to finish.\n", l.Unnamed)
	case l.Left && len(l.Accounts) == 0:
		fmt.Fprintln(a.stdout, "\nNo account was added. Run ay login when you are ready.")
	}
}

// accountCommand is the command an account gets.
// TODO: call the ay-<provider>-<name> rule in internal/links once it is there
func accountCommand(provider, name string) string {
	return links.Prefix + provider + "-" + name
}

type demoBackend struct {
	c      *config.Config
	signed chan struct{}
}

const demoIdentity = "foobar@gmail.com"

func newDemoBackend() *demoBackend {
	// work is there so a taken name can be tried
	c := &config.Config{Accounts: map[string]*config.Account{
		"work": {Provider: "claude", Gateway: "main", Email: "someone@example.com"},
	}}
	return &demoBackend{c: c, signed: make(chan struct{}, 1)}
}

func (d *demoBackend) done() {
	select {
	case d.signed <- struct{}{}:
	default:
	}
}

func (d *demoBackend) SignIn(ctx context.Context, provider string, url func(string)) (ui.SignedIn, error) {
	// an Enter from a sign-in that was cancelled does not count
	select {
	case <-d.signed:
	default:
	}
	url("https://example.com/oauth/authorize?client_id=demo-" + provider +
		"&redirect_uri=http%3A%2F%2Flocalhost%3A1455%2Fauth%2Fcallback&response_type=code&scope=openid+email+profile+offline_access" +
		"&code_challenge=" + strings.Repeat("demo", 10) + "&code_challenge_method=S256&state=" + strings.Repeat("0123456789abcdef", 2))
	select {
	case <-ctx.Done():
		return ui.SignedIn{}, ctx.Err()
	case <-d.signed:
	}
	if n := knownAccount(d.c, "main", provider, demoIdentity); n != "" {
		return ui.SignedIn{Identity: demoIdentity, Known: d.account(provider, n)}, nil
	}
	taken := func(n string) bool { return d.Check(provider, n) != nil }
	return ui.SignedIn{Identity: demoIdentity, Name: accounts.ProposeName(demoIdentity, provider, taken)}, nil
}

func (d *demoBackend) account(provider, name string) *ui.Account {
	return &ui.Account{Provider: provider, Name: name, Identity: demoIdentity, Command: d.Command(provider, name)}
}

func (d *demoBackend) Check(provider, name string) error    { return checkNewName(d.c, name, provider) }
func (d *demoBackend) Command(provider, name string) string { return accountCommand(provider, name) }

func (d *demoBackend) Save(provider, name, _ string) (ui.Account, error) {
	time.Sleep(300 * time.Millisecond) // so the "Setting it up" screen can be seen
	d.c.Accounts[name] = &config.Account{Provider: provider, Gateway: "main", Email: demoIdentity}
	return *d.account(provider, name), nil
}

func (d *demoBackend) Copy(string) (string, error) {
	return "Copied. (Not in this demo, your clipboard is untouched.)", nil
}
