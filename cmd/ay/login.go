package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/pins"
)

const loginUsage = "usage: ay login [account] [--provider claude|codex|copilot|antigravity] [--name account] [--gateway name] [--yes] [--no-browser]"

// loginProviders are the providers ay knows that the gateway has a login
// flag for, in menu order
var loginProviders = []struct{ id, label string }{
	{"claude", "Claude"},
	{"codex", "ChatGPT / Codex"},
	{"copilot", "GitHub Copilot"},
	{"antigravity", "Gemini (Antigravity)"},
}

var providerAliases = map[string]string{"chatgpt": "codex", "openai": "codex", "github": "copilot", "gemini": "antigravity"}

func providerID(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if id, ok := providerAliases[s]; ok {
		return id, true
	}
	for _, p := range loginProviders {
		if p.id == s {
			return s, true
		}
	}
	return "", false
}

// account names ay login writes, and accepts for a new account
var newNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

type loginOpts struct {
	name, provider, gateway string
	yes, noBrowser          bool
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
		case "provider":
			dst = &o.provider
		case "name":
			dst = &o.name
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
	if o.provider != "" {
		id, ok := providerID(o.provider)
		if !ok {
			return o, config.Usagef("unknown provider %q (claude, codex, copilot, antigravity)", o.provider)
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

var errNoProvider = config.Usagef("ay login asks for the provider on a terminal; without one, pass --provider claude|codex|copilot|antigravity")

func (a *app) login(args []string) error {
	o, err := parseLoginArgs(args)
	if err != nil {
		return err
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	if acct := c.Accounts[o.name]; o.name != "" && acct != nil {
		if o.provider != "" && o.provider != acct.Provider {
			return config.Usagef("account %s is a %s account, not %s", o.name, acct.Provider, o.provider)
		}
		if o.gateway != "" && o.gateway != acct.Gateway {
			return config.Usagef("account %s is on gateway %s, not %s", o.name, acct.Gateway, o.gateway)
		}
		if err := accounts.Login(c, o.name, a.now, a.loginIO(o.noBrowser)); err != nil {
			return err
		}
		if err := a.setupAccount(c, o.name); err != nil {
			return err
		}
		ident := acct.Email
		if cred, err := accounts.Find(acct, c.Gateways[acct.Gateway].AuthDirs); err == nil && ident == "" {
			ident = accounts.Identity(acct.Provider, cred)
		}
		a.loginSummary(c, o.name, ident)
		return nil
	}
	return a.loginNew(c, o)
}

// loginNew signs in an account the config does not have yet, then writes
// it to the config and sets it up like a declared one.
func (a *app) loginNew(c *config.Config, o loginOpts) error {
	tty := a.isTTY != nil && a.isTTY()
	in := bufio.NewReader(a.input())
	if o.name != "" {
		if err := checkNewName(c, o.name, o.provider); err != nil {
			return config.Usagef("%v", err)
		}
	}
	if o.provider == "" {
		if !tty {
			return errNoProvider
		}
		p, err := a.askProvider(in)
		if errors.Is(err, io.EOF) {
			// /dev/null is a character device too, so it passes for a terminal
			fmt.Fprintln(a.stdout)
			return errNoProvider
		}
		if err != nil {
			return err
		}
		o.provider = p
		if o.name != "" {
			if err := checkNewName(c, o.name, o.provider); err != nil {
				return config.Usagef("%v", err)
			}
		}
	}
	gw, err := pickGateway(c, o.gateway)
	if err != nil {
		return err
	}

	cred, err := accounts.LoginNew(c, gw, o.provider, a.now, a.loginIO(o.noBrowser))
	if err != nil {
		return err
	}
	ident := accounts.Identity(o.provider, cred)
	if ident == "" && o.provider == "claude" {
		return fmt.Errorf("the new claude credential %s has no email, ay cannot tell which account it is", filepath.Base(cred.Path))
	}

	if known := knownAccount(c, gw, o.provider, ident); known != "" {
		if o.name != "" && o.name != known {
			return fmt.Errorf("%s is already account %s; run ay login %s", ident, known, known)
		}
		fmt.Fprintf(a.stdout, "Signed in as %s, which is account %s.\n", ident, known)
		if err := accounts.Finish(c, known, a.stdout); err != nil {
			return err
		}
		if err := a.setupAccount(c, known); err != nil {
			return err
		}
		a.loginSummary(c, known, ident)
		return nil
	}

	name := o.name
	if name == "" {
		if name, err = a.askName(in, tty && !o.yes, c, ident, o.provider); err != nil {
			return err
		}
	}
	entry := config.NewAccount{Provider: o.provider, Gateway: gw}
	if o.provider != "copilot" {
		entry.Email = ident
	}
	if err := config.PutAccount(c.Path, a.home, name, entry); err != nil {
		return fmt.Errorf("write account %s: %w", name, err)
	}
	fmt.Fprintf(a.stdout, "%s: account written to %s\n", name, c.Path)
	if c, err = a.load(); err != nil {
		return err
	}
	if err := accounts.Finish(c, name, a.stdout); err != nil {
		return fmt.Errorf("%w; the account is saved, run ay login %s to finish", err, name)
	}
	if err := a.setupAccount(c, name); err != nil {
		return fmt.Errorf("%w; the account is saved, run ay login %s to finish", err, name)
	}
	a.loginSummary(c, name, ident)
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

func (a *app) askProvider(in *bufio.Reader) (string, error) {
	fmt.Fprintln(a.stdout, "Which provider?")
	for i, p := range loginProviders {
		fmt.Fprintf(a.stdout, "  %d) %s\n", i+1, p.label)
	}
	for {
		fmt.Fprint(a.stdout, "Provider [1]: ")
		ans, err := readLine(in)
		if err != nil {
			return "", fmt.Errorf("no provider chosen: %w", err)
		}
		if ans == "" {
			return loginProviders[0].id, nil
		}
		if n, err := strconv.Atoi(ans); err == nil && n >= 1 && n <= len(loginProviders) {
			return loginProviders[n-1].id, nil
		}
		if id, ok := providerID(ans); ok {
			return id, nil
		}
		fmt.Fprintf(a.stdout, "%q is not in the list, type its number\n", ans)
	}
}

// askName proposes a name from the identity and, when ask is set, lets
// the user keep it with Enter or type another.
func (a *app) askName(in *bufio.Reader, ask bool, c *config.Config, ident, provider string) (string, error) {
	taken := func(n string) bool { return checkNewName(c, n, provider) != nil }
	proposal := accounts.ProposeName(ident, provider, taken)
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
		if err := checkNewName(c, ans, provider); err != nil {
			fmt.Fprintln(a.stdout, err)
			continue
		}
		return ans, nil
	}
}

// checkNewName says why name cannot be a new account. provider may be
// empty when it is not known yet.
func checkNewName(c *config.Config, name, provider string) error {
	if !newNameRe.MatchString(name) {
		return fmt.Errorf("account name %q: use lower-case letters, digits and dashes, 40 at most", name)
	}
	for _, r := range reserved {
		if name == r {
			return fmt.Errorf("account name %q is an ay command, pick another", name)
		}
	}
	if c.Accounts[name] != nil {
		return fmt.Errorf("account %s already exists", name)
	}
	for _, n := range c.AccountNames() {
		if pn, err := pins.PinName(n); err == nil && pn == name {
			return fmt.Errorf("account name %s would share its pin with account %s", name, n)
		}
	}
	if pn := config.ProfileName(name); provider == "claude" && c.Profiles[pn] != nil {
		return fmt.Errorf("profile %s already exists", pn)
	}
	return nil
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
// same provider and gateway, and the same email, or for copilot the same
// host (ay cannot tell two github.com users apart).
func knownAccount(c *config.Config, gw, provider, ident string) string {
	for _, n := range c.AccountNames() {
		x := c.Accounts[n]
		if x.Provider != provider || x.Gateway != gw {
			continue
		}
		if provider == "copilot" && x.CopilotHost() == "github.com" {
			return n
		}
		if ident != "" && strings.EqualFold(x.Email, ident) {
			return n
		}
	}
	return ""
}

func (a *app) loginSummary(c *config.Config, name, ident string) {
	acct := c.Accounts[name]
	w := a.stdout
	run := ""
	if acct.Provider == "claude" {
		// setup wrote the profile and maybe the default after c was loaded
		if fresh, err := a.load(); err == nil {
			c = fresh
		}
		pname := config.ProfileName(name)
		cmd := ""
		if c.Profiles[pname] != nil {
			cmd = a.linkProfile(c, name, pname)
		}
		switch d, _ := c.DefaultProfile(); {
		case d == pname:
			run = "ay"
		case cmd != "":
			run = cmd
		default:
			run = "ay " + name
		}
	}
	fmt.Fprintf(w, "\nDone.\n  account    %s (%s, gateway %s)\n", name, acct.Provider, acct.Gateway)
	if ident != "" {
		fmt.Fprintf(w, "  signed in  %s\n", ident)
	}
	if acct.Provider != "claude" {
		fmt.Fprintf(w, "  profile    none, ay writes Claude Code profiles for claude accounts only\n")
		if acct.Provider == "copilot" && len(acct.Aliases) == 0 {
			fmt.Fprintf(w, "  aliases    none yet: list them under accounts.%s.aliases, then run ay fix-aliases %s\n", name, name)
		}
		return
	}
	fmt.Fprintf(w, "\nrun: %s\n", run)
}
