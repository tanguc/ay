// Command ay starts claude code through a gateway with a named profile
// and manages the gateway's account credentials.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
	"github.com/tanguc/ay/internal/launch"
	"github.com/tanguc/ay/internal/pins"
)

// set with -ldflags "-X main.version=... -X main.commit=..."
var (
	version = ""
	commit  = ""
)

const usage = `usage: ay <command> [args]

  run <profile> [claude args...]  start claude code with a profile
  list                            list profiles
  shell-init [zsh|bash]           print one shell function per profile
  env <profile> [claude args...]  print the environment and argv run would use
  login [account] [flags]         sign in, name the account, then set up its aliases and,
                                  for claude, a pin key and a claude-<account> profile
                                  flags: --provider p, --name n, --gateway g, --yes, --no-browser
  logout <account>                remove the account's pin, key, profile and aliases
  fix-aliases [account...]        rewrite model aliases on account credentials
  doctor                          check config, claude, gateways and credentials
  version                         print version and commit
`

type app struct {
	env    map[string]string
	home   string
	stdin  io.Reader
	isTTY  func() bool
	stdout io.Writer
	stderr io.Writer
	now    func() time.Time
	exec   func(*launch.Plan) error

	http    *http.Client // management API calls, nil = default
	pinOpts pins.Options
}

func main() {
	home, _ := os.UserHomeDir()
	a := &app{
		env:    environ(),
		home:   home,
		stdin:  os.Stdin,
		isTTY:  stdinIsTTY,
		stdout: os.Stdout,
		stderr: os.Stderr,
		now:    time.Now,
		exec:   launch.Exec,
	}
	os.Exit(a.main(os.Args[1:]))
}

func stdinIsTTY() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func environ() map[string]string {
	env := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}

func (a *app) main(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.stderr, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "run":
		err = a.run(rest)
	case "env":
		err = a.envCmd(rest)
	case "list":
		err = a.list(rest)
	case "shell-init":
		err = a.shellInit(rest)
	case "login":
		err = a.login(rest)
	case "logout":
		err = a.logout(rest)
	case "fix-aliases":
		err = a.fixAliases(rest)
	case "doctor":
		err = a.doctor(rest)
	case "version":
		fmt.Fprintln(a.stdout, versionString())
	case "help", "-h", "--help":
		fmt.Fprint(a.stdout, usage)
	default:
		err = config.Usagef("unknown command %q\n\n%s", cmd, usage)
	}
	if err == nil {
		return 0
	}
	fmt.Fprintf(a.stderr, "ay: %v\n", err)
	if config.IsUsage(err) {
		return 2
	}
	return 1
}

func (a *app) load() (*config.Config, error) {
	return config.Load(config.DefaultPath(a.env, a.home), a.home)
}

func (a *app) plan(args []string, cmd string) (*launch.Plan, error) {
	if len(args) == 0 {
		return nil, config.Usagef("usage: ay %s <profile> [claude args...]", cmd)
	}
	c, err := a.load()
	if err != nil {
		return nil, err
	}
	return launch.Build(launch.Input{Config: c, Profile: args[0], Args: args[1:], Env: a.env, Now: a.now(), Home: a.home})
}

func (a *app) run(args []string) error {
	plan, err := a.plan(args, "run")
	if err != nil {
		return err
	}
	for _, n := range plan.Notices {
		fmt.Fprintln(a.stderr, n)
	}
	return a.exec(plan)
}

func (a *app) envCmd(args []string) error {
	plan, err := a.plan(args, "env")
	if err != nil {
		return err
	}
	for _, n := range plan.Notices {
		fmt.Fprintln(a.stderr, n)
	}
	fmt.Fprint(a.stdout, launch.Format(plan, a.env))
	return nil
}

func (a *app) list(args []string) error {
	if len(args) > 0 {
		return config.Usagef("usage: ay list")
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "PROFILE\tLABEL\tMAIN MODEL\tWINDOW\tGATEWAY\tACCOUNT")
	for _, name := range c.ProfileNames() {
		p := c.Profiles[name]
		if p.AliasOf != "" {
			fmt.Fprintf(w, "%s%s\t-> %s\t\t\t\t\n", c.Prefix(), name, p.AliasOf)
			continue
		}
		m, err := c.ResolveModels(p)
		if err != nil {
			return err
		}
		main := m.Main
		win := "-"
		if p.Window > 0 {
			win = strconv.Itoa(p.Window)
			if p.Window > launch.OneM && !strings.HasSuffix(main, "[1m]") {
				main += "[1m]"
			}
		}
		if p.WindowEnv != "" {
			win += " $" + p.WindowEnv
		}
		gw := c.GatewayFor(p)
		if p.GatewayURL != "" {
			gw += " " + p.GatewayURL
		}
		acct := p.Account
		if acct == "" {
			acct = "-"
		}
		label := p.Label
		if label == "" {
			label = "-"
		}
		fmt.Fprintf(w, "%s%s\t%s\t%s\t%s\t%s\t%s\n", c.Prefix(), name, label, main, win, gw, acct)
	}
	return w.Flush()
}

func (a *app) shellInit(args []string) error {
	shell := filepath.Base(a.env["SHELL"])
	if shell != "bash" {
		shell = "zsh"
	}
	switch {
	case len(args) == 1 && (args[0] == "zsh" || args[0] == "bash"):
		shell = args[0]
	case len(args) > 0:
		return config.Usagef("usage: ay shell-init [zsh|bash]")
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "# ay shell-init %s: eval \"$(ay shell-init %s)\"\n", shell, shell)
	// tells ay login the functions are loaded
	fmt.Fprintln(a.stdout, "export AY_SHELL_INIT=1")
	for _, name := range c.ProfileNames() {
		fmt.Fprintf(a.stdout, "%s%s() { ay run %s \"$@\"; }\n", c.Prefix(), name, name)
	}
	return nil
}

func (a *app) fixAliases(args []string) error {
	c, err := a.load()
	if err != nil {
		return err
	}
	names := args
	if len(names) == 0 {
		names = c.AccountNames()
	}
	for _, n := range names {
		if c.Accounts[n] == nil {
			return config.Usagef("unknown account %q", n)
		}
	}
	failed := 0
	for _, n := range names {
		changed, err := accounts.FixAliases(c, n)
		switch {
		case errors.Is(err, accounts.ErrNoAliasRules):
			fmt.Fprintf(a.stdout, "%s: skipped, no alias rules for %s\n", n, c.Accounts[n].Provider)
		case err != nil:
			fmt.Fprintf(a.stderr, "%s: %v\n", n, err)
			failed++
		case changed:
			fmt.Fprintf(a.stdout, "%s: updated\n", n)
		default:
			fmt.Fprintf(a.stdout, "%s: unchanged\n", n)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d account(s) failed", failed)
	}
	return nil
}

func (a *app) doctor(args []string) error {
	if len(args) > 0 {
		return config.Usagef("usage: ay doctor")
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	bad := 0
	report := func(ok bool, format string, v ...any) {
		state := "ok  "
		if !ok {
			state = "FAIL"
			bad++
		}
		fmt.Fprintf(a.stdout, "%s %s\n", state, fmt.Sprintf(format, v...))
	}
	report(true, "config %s", c.Path)
	if p, err := launch.LookPath("claude", a.env); err != nil {
		report(false, "claude: %v", err)
	} else {
		report(true, "claude %s", p)
	}
	for _, n := range c.GatewayNames() {
		g := c.Gateways[n]
		key, err := gateway.ReadKey(g.Config, g.KeyEnv, a.env)
		switch {
		case err != nil:
			report(false, "gateway %s: %v", n, err)
		case key == "":
			report(false, "gateway %s: empty client key", n)
		default:
			if err := gateway.Probe(context.Background(), g.URL, key); err != nil {
				report(false, "gateway %s %s: %v", n, g.URL, err)
			} else {
				report(true, "gateway %s %s", n, g.URL)
			}
		}
	}
	for _, n := range c.AccountNames() {
		acct := c.Accounts[n]
		cred, err := accounts.Find(acct, c.Gateways[acct.Gateway].AuthDirs)
		if err != nil {
			report(false, "account %s: %v", n, err)
			continue
		}
		note := ""
		if acct.Provider == "claude" {
			if _, _, err := accounts.LoginToken(cred, a.now()); err != nil {
				note = fmt.Sprintf(" (%v, the gateway refreshes it)", err)
			}
		}
		report(true, "account %s: credential updated %s%s", n, cred.ModTime.Local().Format("2006-01-02 15:04"), note)
	}
	a.doctorPins(c, report)
	if bad > 0 {
		return fmt.Errorf("doctor found %d problem(s)", bad)
	}
	return nil
}

func versionString() string {
	v, c := version, commit
	if info, ok := debug.ReadBuildInfo(); ok {
		if v == "" && info.Main.Version != "" {
			v = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && c == "" {
				c = s.Value
			}
		}
	}
	if v == "" {
		v = "dev"
	}
	if c == "" {
		c = "unknown"
	}
	return "ay " + v + " " + c
}
