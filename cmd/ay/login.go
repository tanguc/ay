package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
)

const loginUsage = "usage: ay login [account] [--provider claude|codex|copilot] [--name account] [--host acme.ghe.com] [--gateway name] [--yes] [--no-browser] [--verbose]"

const providerList = "claude, codex, copilot, or gemini with your own Google OAuth client"

type loginOpts struct {
	name, provider, gateway string
	host                    string // of a copilot account: github.com or a company's
	yes, noBrowser, verbose bool
}

// parseLoginArgs takes flags before or after the account name, as
// --flag value, --flag=value or with one dash.
func parseLoginArgs(args []string) (loginOpts, error) {
	var o loginOpts
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			pos = append(pos, arg)
			continue
		}
		key, val, hasVal := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		var dst *string
		switch key {
		case "yes", "y":
			o.yes = true
			continue
		case "no-browser":
			o.noBrowser = true
			continue
		case "verbose", "v":
			o.verbose = true
			continue
		case "provider":
			dst = &o.provider
		case "name":
			dst = &o.name
		case "host":
			dst = &o.host
		case "gateway":
			dst = &o.gateway
		default:
			return o, config.Usagef("unknown flag %s\n%s", arg, loginUsage)
		}
		if !hasVal {
			if i+1 >= len(args) {
				return o, config.Usagef("%s needs a value\n%s", arg, loginUsage)
			}
			i++
			val = args[i]
		}
		*dst = val
	}
	switch {
	case len(pos) > 1:
		return o, config.Usagef("%s", loginUsage)
	case len(pos) == 1 && o.name != "" && o.name != pos[0]:
		return o, config.Usagef("give the account name once: %s or --name %s", pos[0], o.name)
	case len(pos) == 1:
		o.name = pos[0]
	}
	if o.host != "" {
		h, err := accounts.ParseHost(o.host)
		if err != nil {
			return o, config.Usagef("--host: %v", err)
		}
		o.host = h
	}
	if o.provider != "" {
		id, ok := accounts.ProviderID(o.provider)
		if !ok {
			return o, config.Usagef("unknown provider %q (%s)", o.provider, providerList)
		}
		o.provider = id
	}
	return o, nil
}

func (a *app) loginIO(noBrowser bool) accounts.LoginIO {
	lio := accounts.LoginIO{Stdout: a.stdout, Stderr: a.stderr, NoBrowser: noBrowser}
	// the gateway may ask for a pasted callback URL; only a real stdin
	// goes to it, never the test input the prompts read
	if f, ok := a.stdin.(*os.File); ok {
		lio.Stdin = f
	}
	return lio
}

var errHostProvider = config.Usagef("--host is only for --provider copilot")

var errNoProvider = config.Usagef("ay login asks for the provider on a terminal; without one, pass --provider claude|codex|copilot")

func (a *app) login(args []string) error {
	o, err := parseLoginArgs(args)
	if err != nil {
		return err
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	// ay login codex: the provider, unless an account is called that
	if id, ok := accounts.ProviderID(o.name); ok && o.provider == "" && c.Accounts[o.name] == nil && accounts.ValidName(o.name) != nil {
		o.name, o.provider = "", id
	}
	if o.name == "" {
		return a.loginNew(c, o)
	}
	key, err := c.ResolveAccount(o.name, o.provider)
	if errors.As(err, new(*config.UnknownError)) {
		return a.loginNew(c, o)
	}
	if err != nil {
		return err
	}
	acct := c.Accounts[key]
	if o.gateway != "" && o.gateway != acct.Gateway {
		return config.Usagef("account %s is on gateway %s, not %s", key, acct.Gateway, o.gateway)
	}
	if o.host != "" && acct.Provider != "copilot" {
		return errHostProvider
	}
	if o.host != "" && !strings.EqualFold(o.host, acct.CopilotHost()) {
		return config.Usagef("account %s is on %s, not %s; give a new account another name", key, acct.CopilotHost(), o.host)
	}
	if tty := a.terminal(o); tty != nil {
		defer tty.Close()
		return a.loginPages(tty, c, o, acct.Gateway, key)
	}
	if err := accounts.Login(c, key, a.now, a.loginIO(o.noBrowser)); err != nil {
		return err
	}
	if err := a.setupAccount(c, key); err != nil {
		return err
	}
	ident := acct.Email
	if cred, err := accounts.Find(acct, c.Gateways[acct.Gateway].AuthDirs); err == nil && ident == "" {
		ident = accounts.Identity(acct.Provider, cred)
	}
	a.loginSummary(key, ident)
	return nil
}

// loginNew signs in an account the config does not have yet, then writes
// it to the config and sets it up like a declared one.
func (a *app) loginNew(c *config.Config, o loginOpts) error {
	tty := a.isTTY != nil && a.isTTY()
	in := bufio.NewReader(a.input())
	// codex-foo says the provider too
	if p, rest := config.SplitName(o.name); o.provider == "" && p != "" {
		o.provider, o.name = p, rest
	}
	if o.name != "" {
		o.name = accounts.CleanName(o.provider, o.name)
		if err := accounts.ValidName(o.name); err != nil {
			return config.Usagef("%v", err)
		}
	}
	if o.host != "" && o.provider == "" {
		o.provider = "copilot"
	}
	if o.host != "" && o.provider != "copilot" {
		return errHostProvider
	}
	if screen := a.terminal(o); screen != nil {
		defer screen.Close()
		if o.provider != "" {
			if err := a.checkNew(c, o); err != nil {
				return err
			}
		}
		gw, err := pickGateway(c, o.gateway)
		if err != nil {
			return err
		}
		return a.loginPages(screen, c, o, gw, "")
	}
	if o.provider == "" {
		if !tty {
			return errNoProvider
		}
		p, err := a.askProvider(in, accounts.LoginProviders(c, a.env))
		if errors.Is(err, io.EOF) {
			// /dev/null is a character device too, so it passes for a terminal
			fmt.Fprintln(a.stdout)
			return errNoProvider
		}
		if err != nil {
			return err
		}
		o.provider = p
	}
	if err := a.checkNew(c, o); err != nil {
		return err
	}
	gw, err := pickGateway(c, o.gateway)
	if err != nil {
		return err
	}

	if o.provider == "copilot" && o.host == "" {
		o.host = accounts.GitHubHost
		if tty && !o.yes {
			if o.host, err = a.askHost(in); err != nil {
				return err
			}
		}
	}
	cred, err := accounts.LoginNew(c, gw, o.provider, o.host, a.now, a.loginIO(o.noBrowser))
	if err != nil {
		return err
	}
	ident, err := newIdentity(o.provider, cred)
	if err != nil {
		return err
	}

	if known := knownAccount(c, gw, o.provider, o.host, ident); known != "" {
		if o.name != "" {
			return alreadyAccount(c, ident, known)
		}
		fmt.Fprintf(a.stdout, "Signed in as %s, which is account %s.\n", ident, known)
		if err := accounts.Finish(c, known, a.stdout); err != nil {
			return err
		}
		if err := a.setupAccount(c, known); err != nil {
			return err
		}
		a.loginSummary(known, ident)
		return nil
	}

	name := o.name
	if name == "" {
		if name, err = a.askName(in, tty && !o.yes, c, ident, o.provider, o.host); err != nil {
			return err
		}
	}
	key, err := a.addAccount(c, gw, o.provider, o.host, name, ident)
	if err != nil {
		return err
	}
	if err := a.finishNew(key); err != nil {
		return err
	}
	a.loginSummary(key, ident)
	return nil
}

// checkNew says why o cannot sign in a new account, before any login.
func (a *app) checkNew(c *config.Config, o loginOpts) error {
	if err := accounts.Available(c, o.provider, a.env); err != nil {
		return config.Usagef("%v", err)
	}
	if o.name != "" {
		if err := accounts.NameTaken(c, o.provider, o.name); err != nil {
			return config.Usagef("%v", err)
		}
	}
	return nil
}

func newIdentity(provider string, cred *accounts.Credential) (string, error) {
	ident := accounts.Identity(provider, cred)
	if ident == "" && provider == "claude" {
		return "", fmt.Errorf("the new claude credential %s has no email, ay cannot tell which account it is", filepath.Base(cred.Path))
	}
	return ident, nil
}

func alreadyAccount(c *config.Config, ident, known string) error {
	return fmt.Errorf("%s is already account %s; run ay login %s", ident, known, c.AccountProfile(known))
}

// addAccount writes a new account to the config and returns its key.
func (a *app) addAccount(c *config.Config, gw, provider, host, name, ident string) (string, error) {
	key := accounts.NewKey(c, provider, name)
	entry := config.NewAccount{Provider: provider, Gateway: gw}
	if provider == "copilot" {
		entry.User = ident
		if host != accounts.GitHubHost {
			entry.Host = host
		}
	} else {
		entry.Email = ident
	}
	if err := config.PutAccount(c.Path, a.home, key, entry); err != nil {
		return "", fmt.Errorf("write account %s: %w", key, err)
	}
	fmt.Fprintf(a.stdout, "%s: account written to %s\n", key, c.Path)
	return key, nil
}

// finishNew sets up an account addAccount wrote.
func (a *app) finishNew(key string) error {
	c, err := a.load()
	if err != nil {
		return err
	}
	if err = accounts.Finish(c, key, a.stdout); err == nil {
		err = a.setupAccount(c, key)
	}
	if err != nil {
		return fmt.Errorf("%w; the account is saved, run ay login %s to finish", err, c.AccountProfile(key))
	}
	return nil
}

func (a *app) input() io.Reader {
	if a.stdin == nil {
		return strings.NewReader("")
	}
	return a.stdin
}

// readLine reads one answer, trimmed. io.EOF only when nothing was typed.
func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func (a *app) askProvider(in *bufio.Reader, menu []accounts.Provider) (string, error) {
	fmt.Fprintln(a.stdout, "Which provider?")
	for i, p := range menu {
		fmt.Fprintf(a.stdout, "  %d) %s\n", i+1, p.Label)
	}
	for {
		fmt.Fprint(a.stdout, "Provider [1]: ")
		ans, err := readLine(in)
		if err != nil {
			return "", fmt.Errorf("no provider chosen: %w", err)
		}
		if ans == "" {
			return menu[0].ID, nil
		}
		if n, err := strconv.Atoi(ans); err == nil && n >= 1 && n <= len(menu) {
			return menu[n-1].ID, nil
		}
		if id, ok := accounts.ProviderID(ans); ok {
			return id, nil // one not in the menu is refused with the reason
		}
		fmt.Fprintf(a.stdout, "%q is not in the list, type its number\n", ans)
	}
}

// askHost is the plain question for a copilot account.
func (a *app) askHost(in *bufio.Reader) (string, error) {
	for {
		fmt.Fprint(a.stdout, "GitHub address, github.com or your company's such as acme.ghe.com [github.com]: ")
		ans, err := readLine(in)
		if err == io.EOF || err == nil && ans == "" {
			return accounts.GitHubHost, nil
		}
		if err != nil {
			return "", err
		}
		h, err := accounts.ParseHost(ans)
		if err == nil {
			return h, nil
		}
		fmt.Fprintln(a.stdout, err)
	}
}

// askName proposes a name from the identity and, when ask is set, lets
// the user keep it with Enter or type another.
func (a *app) askName(in *bufio.Reader, ask bool, c *config.Config, ident, provider, host string) (string, error) {
	proposal := accounts.ProposeName(c, provider, host, ident)
	who := ident
	if who == "" {
		who = "a " + provider + " account"
	}
	if !ask {
		fmt.Fprintf(a.stdout, "Signed in as %s. Account name: %s\n", who, proposal)
		return proposal, nil
	}
	for {
		fmt.Fprintf(a.stdout, "Signed in as %s. Account name [%s]: ", who, proposal)
		ans, err := readLine(in)
		if err != nil {
			return "", fmt.Errorf("no account name given: %w", err)
		}
		if ans == "" {
			return proposal, nil
		}
		ans = accounts.CleanName(provider, ans)
		if err := accounts.CheckName(c, provider, ans); err != nil {
			fmt.Fprintln(a.stdout, err)
			continue
		}
		return ans, nil
	}
}

// pickGateway is the one asked for, else the only gateway, else main.
func pickGateway(c *config.Config, want string) (string, error) {
	names := c.GatewayNames()
	switch {
	case want != "":
		if c.Gateways[want] == nil {
			return "", config.Usagef("unknown gateway %q", want)
		}
		return want, nil
	case len(names) == 1:
		return names[0], nil
	case c.Gateways["main"] != nil:
		return "main", nil
	case len(names) == 0:
		return "", config.Usagef("the config has no gateway")
	}
	return "", config.Usagef("several gateways and none named main, pass --gateway (%s)", strings.Join(names, ", "))
}

// knownAccount is the declared account a fresh credential belongs to:
// same provider and gateway, and the same email or GitHub user. A copilot
// account with no user in the config is any user of its host.
func knownAccount(c *config.Config, gw, provider, host, ident string) string {
	if host == "" {
		host = accounts.GitHubHost
	}
	anyone := ""
	for _, n := range c.AccountNames() {
		x := c.Accounts[n]
		if x.Provider != provider || x.Gateway != gw {
			continue
		}
		who := x.Email
		if provider == "copilot" {
			if !strings.EqualFold(x.CopilotHost(), host) {
				continue
			}
			if who = x.User; who == "" {
				anyone = n
			}
		}
		if ident != "" && strings.EqualFold(who, ident) {
			return n
		}
	}
	return anyone
}

// loginSummary makes the account's command and says how to start it.
func (a *app) loginSummary(key, ident string) {
	c, err := a.load() // setup wrote the profile and maybe the default
	if err != nil {
		return
	}
	acct, pname := c.Accounts[key], c.AccountProfile(key)
	run := a.accountCommand(c, key)
	if run != "" {
		if d, _ := c.DefaultProfile(); d == pname {
			run += ", or ay (the default)"
		}
	}
	w := a.stdout
	fmt.Fprintf(w, "\nDone.\n  account    %s (%s, gateway %s)\n", key, acct.Provider, acct.Gateway)
	if ident != "" {
		fmt.Fprintf(w, "  signed in  %s\n", ident)
	}
	if run == "" {
		fmt.Fprintf(w, "  command    none yet, the account needs a profile: see above\n")
		return
	}
	fmt.Fprintf(w, "\nrun: %s\n", run)
}

// accountCommand makes the command of an account and returns it, or how to
// run its profile without one. Empty when the account has no profile.
func (a *app) accountCommand(c *config.Config, key string) string {
	pname := c.AccountProfile(key)
	if p := c.Profiles[pname]; p == nil || p.Account != key {
		return ""
	}
	if cmd := a.linkProfile(c, key, pname); cmd != "" {
		return cmd
	}
	return "ay " + pname
}
