package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/links"
	"github.com/tanguc/ay/internal/ui"
)

// setupDemo shows the first install and sign-in with a made-up account. It
// reads no config, writes no file, starts no program and makes no request.
func (a *app) setupDemo(claude string) error {
	tty, err := ui.Open()
	if err != nil {
		return err
	}
	defer tty.Close()
	b := newDemoBackend()
	w := a.stdout
	fmt.Fprintln(w, "AyStack installer, demo: nothing is installed, changed or sent")
	fmt.Fprintln(w, "Install statistics are sent with your IP address; --no-telemetry turns them off")
	fmt.Fprintln(w)
	first := setupQuestions(b.c, nil, claude)
	if err := ui.Run(tty, first); err != nil {
		return err
	}
	if !first.Picked {
		fmt.Fprintln(w, "Nothing was installed or changed. To install later without signing in, add")
		fmt.Fprintln(w, "--no-login; ay login then does it when you are ready.")
		return errLeft
	}

	step := func(name, done string) {
		// the name first, so it shows what is being waited for
		fmt.Fprintf(w, "%-14s", name)
		time.Sleep(250 * time.Millisecond)
		fmt.Fprintln(w, done)
	}
	step("gateway", "installed, runs in the background")
	step("bulkhead", "installed")
	step("ay", "installed")
	step("ay-bar", "installed, it is in the menu bar")
	rc := a.demoRC()
	if rc != "" {
		step("PATH", "~/.local/bin added in "+rc)
	}
	wanted := first.Ask != nil && first.Yes
	switch {
	case wanted && claude == "missing":
		step("Claude Code", "installed")
	case wanted:
		step("Claude Code", "updated")
	}
	fmt.Fprintln(w)

	l := &ui.Login{Providers: menu(b.c, nil), Provider: first.Provider, SignInNow: true, NoBrowser: noBrowser(a.env),
		Backend: b, OnWait: b.done, WaitKeys: "Demo: no browser opens. Enter to pretend you signed in"}
	if err := ui.Run(tty, l); err != nil {
		return err
	}
	fmt.Fprintln(w)
	if first.Ask != nil && !first.Yes {
		how := "curl -fsSL https://claude.ai/install.sh | bash"
		if claude == "old" {
			how = "claude update"
		}
		fmt.Fprintf(w, "ay needs Claude Code first: %s\n", how)
	}
	fmt.Fprintln(w, "Claude Code will run commands and edit files without asking you. To be asked,")
	fmt.Fprintln(w, "set skip_permissions: false in ~/.config/ay/config.yaml")
	printAccounts(a, l, rc != "")
	return nil
}

// demoRC is the startup file the installer would use, as people write it.
func (a *app) demoRC() string {
	switch filepath.Base(a.env["SHELL"]) {
	case "zsh":
		return "~/.zshrc"
	case "bash":
		return "~/.bash_profile"
	case "fish":
		return "~/.config/fish/config.fish"
	}
	return ""
}

// printAccounts ends the run with what to type, and nothing after it.
func printAccounts(a *app, l *ui.Login, newTerminal bool) {
	w := a.stdout
	if l.Unnamed != "" {
		fmt.Fprintf(w, "%s is signed in but could not be set up: %s\n", l.Unnamed, l.Err)
	}
	var cmds []string
	for _, x := range l.Accounts {
		// the same account can sign in twice
		if !slices.Contains(cmds, x.Command) {
			cmds = append(cmds, x.Command)
		}
	}
	where, what := "Type:", strings.Join(cmds, "  or  ")
	if len(cmds) == 0 {
		what = "ay login"
	}
	if newTerminal {
		where = "Open a new terminal and type:"
	}
	fmt.Fprintf(w, "\n%s %s\n", where, what)
}

// accountCommand is the command a new account gets.
func accountCommand(provider, name string) string {
	return links.Prefix + config.ProfileName(provider, name)
}

type demoBackend struct {
	c      *config.Config
	signed chan struct{}
}

const demoIdentity = "foobar@gmail.com"

func newDemoBackend() *demoBackend {
	// work is there for each provider so a taken name can be tried
	c := &config.Config{Accounts: map[string]*config.Account{}}
	for _, p := range []string{"claude", "codex", "copilot"} {
		c.Accounts[p+"-work"] = &config.Account{Provider: p, Gateway: "main", Email: "someone@example.com", User: "someone"}
	}
	return &demoBackend{c: c, signed: make(chan struct{}, 1)}
}

func (d *demoBackend) done() {
	select {
	case d.signed <- struct{}{}:
	default:
	}
}

func (d *demoBackend) SignIn(ctx context.Context, provider string, at func(ui.Address)) (ui.SignedIn, error) {
	// an Enter from a sign-in that was cancelled does not count
	select {
	case <-d.signed:
	default:
	}
	if provider == "copilot" {
		at(ui.Address{URL: "https://example.com/login/device", Code: "DEMO-1234"})
	} else {
		at(ui.Address{URL: "https://example.com/oauth/authorize?client_id=demo-" + provider +
			"&redirect_uri=http%3A%2F%2Flocalhost%3A1455%2Fauth%2Fcallback&response_type=code&scope=openid+email+profile+offline_access" +
			"&code_challenge=" + strings.Repeat("demo", 10) + "&code_challenge_method=S256&state=" + strings.Repeat("0123456789abcdef", 2)})
	}
	select {
	case <-ctx.Done():
		return ui.SignedIn{}, ctx.Err()
	case <-d.signed:
	}
	if key := knownAccount(d.c, "main", provider, demoIdentity); key != "" {
		return ui.SignedIn{Identity: demoIdentity, Known: d.account(provider, config.AccountName(key, provider))}, nil
	}
	return ui.SignedIn{Identity: demoIdentity, Name: accounts.ProposeName(d.c, provider, demoIdentity)}, nil
}

func (d *demoBackend) account(provider, name string) *ui.Account {
	return &ui.Account{Provider: provider, Name: name, Identity: demoIdentity, Command: accountCommand(provider, name)}
}

func (d *demoBackend) Check(provider, name string) error {
	return accounts.CheckName(d.c, provider, accounts.CleanName(provider, name))
}

func (d *demoBackend) Command(provider, name string) string {
	return accountCommand(provider, accounts.CleanName(provider, name))
}

func (d *demoBackend) Save(provider, name, _ string) (ui.Account, error) {
	time.Sleep(300 * time.Millisecond) // so the "Setting up" line can be seen
	name = accounts.CleanName(provider, name)
	d.c.Accounts[accounts.NewKey(d.c, provider, name)] = &config.Account{Provider: provider, Gateway: "main", Email: demoIdentity, User: demoIdentity}
	return *d.account(provider, name), nil
}
