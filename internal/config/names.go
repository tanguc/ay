package config

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// CommandProvider is a provider as commands and profile names spell it:
// gemini for antigravity, any other id as is.
func CommandProvider(provider string) string {
	if provider == "antigravity" {
		return "gemini"
	}
	return provider
}

// providerNames are the providers in command form, in menu order.
var providerNames = []string{"claude", "codex", "copilot", "gemini"}

// SplitName takes a leading provider off a name: codex-foo is codex and
// foo, antigravity-foo is antigravity and foo. provider is empty when the
// name starts with none.
func SplitName(name string) (provider, rest string) {
	for id := range providers {
		for _, p := range []string{id, CommandProvider(id)} {
			if r, ok := strings.CutPrefix(name, p+"-"); ok && r != "" {
				return id, r
			}
		}
	}
	return "", name
}

// AccountName is what an account is called under its provider: its key in
// accounts, without the provider when the key starts with it.
func AccountName(key, provider string) string {
	if p, rest := SplitName(key); p == provider {
		return rest
	}
	return key
}

// ProfileName is the profile ay login writes for the account called name:
// claude-work, codex-work, gemini-work. Its command is ay-<profile>.
func ProfileName(provider, name string) string {
	return CommandProvider(provider) + "-" + AccountName(name, provider)
}

// AccountProfile is the profile name of the account with this key.
func (c *Config) AccountProfile(key string) string {
	a := c.Accounts[key]
	if a == nil {
		return ""
	}
	// an account keyed claude-x had claude-claude-x before names dropped
	// the provider; a config that has it keeps it
	if old := "claude-" + key; a.Provider == "claude" && c.Profiles[old] != nil && c.Profiles[old].Account == key {
		return old
	}
	return ProfileName(a.Provider, key)
}

// AccountsOf lists a provider's account keys in config file order.
func (c *Config) AccountsOf(provider string) []string {
	var out []string
	for _, k := range c.accountOrder {
		if a := c.Accounts[k]; a != nil && a.Provider == provider {
			out = append(out, k)
		}
	}
	return out
}

// Starter reports the claude profile the installer writes, as it wrote it.
// It names no account, so it runs on any Claude account of its gateway. With
// anything changed in it, it is a profile of the user's own.
func (c *Config) Starter(name string) bool {
	p := c.Profiles[name]
	return name == "claude" && p != nil && reflect.DeepEqual(*p, Profile{Gateway: p.Gateway,
		Models: &Models{Opus: "{opus}", Sonnet: "{sonnet}", Haiku: "{haiku}", Main: "{opus}"}})
}

// AllClaude is what the starter goes by on the command line while it runs on
// several Claude accounts. The config still calls it claude.
const AllClaude = "claude-all"

// AllClaudeLabel says in words what AllClaude is.
const AllClaudeLabel = "all Claude accounts"

// Pool lists the accounts the starter runs on when they are several, in
// config file order, else nothing.
func (c *Config) Pool() []string {
	if !c.Starter("claude") {
		return nil
	}
	gw := c.GatewayFor(c.Profiles["claude"])
	var out []string
	for _, k := range c.AccountsOf("claude") {
		if p := c.Profiles[c.AccountProfile(k)]; p != nil && p.Account == k && c.Accounts[k].Gateway == gw {
			out = append(out, k)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// Pooled reports the profile that runs on several Claude accounts.
func (c *Config) Pooled(profile string) bool {
	return profile == "claude" && len(c.Pool()) > 0
}

// AllClaudeOwner is the user's own profile or account that is called
// AllClaude, "" for none. It keeps the name.
func (c *Config) AllClaudeOwner() string {
	for _, n := range c.ProfileNames() {
		if strings.EqualFold(n, AllClaude) {
			return "profile " + n
		}
	}
	for _, k := range c.AccountsOf("claude") {
		if strings.EqualFold(c.AccountProfile(k), AllClaude) {
			return "account " + k
		}
	}
	return ""
}

// ShownName is the name a profile has on the command line: its own, but
// AllClaude for the starter while it goes by that.
func (c *Config) ShownName(profile string) string {
	if c.Pooled(profile) && c.AllClaudeOwner() == "" {
		return AllClaude
	}
	return profile
}

// Bare lists the profiles of the accounts a provider's name alone (claude,
// codex, copilot, gemini) could mean, in config file order. It is empty when
// a profile of the user's own has that name.
func (c *Config) Bare(name string) []string {
	if !slices.Contains(providerNames, name) || c.Profiles[name] != nil && !c.Starter(name) {
		return nil
	}
	var out []string
	for _, k := range c.accountOrder {
		a := c.Accounts[k]
		if a == nil || CommandProvider(a.Provider) != name {
			continue
		}
		pn := c.AccountProfile(k)
		if p := c.Profiles[pn]; p != nil && p.Account == k {
			out = append(out, pn)
		}
	}
	return out
}

// BareNames are the names Bare knows.
func BareNames() []string { return slices.Clone(providerNames) }

// ResolveProfile maps what a user typed to a profile: the profile of that
// name, else the starter for AllClaude, else a provider's only account (codex), else the one account called
// that (foo for codex-foo). The error is a UsageError; when several accounts
// could be meant it lists their commands.
func (c *Config) ResolveProfile(name string) (string, error) {
	all := c.ShownName("claude") == AllClaude
	switch bare := c.Bare(name); {
	case name == AllClaude && all:
		return "claude", nil
	case len(bare) == 1:
		return bare[0], nil
	case len(bare) > 1:
		more := ""
		if name == "claude" && all {
			more = ", ay-" + AllClaude + " (uses them all)"
		}
		return "", Usagef("there are several %s accounts, use one of: ay-%s%s", name, strings.Join(bare, ", ay-"), more)
	case c.Profiles[name] != nil:
		return name, nil
	}
	if p, rest := SplitName(name); p != "" && c.Profiles[ProfileName(p, rest)] != nil {
		return ProfileName(p, rest), nil // antigravity-foo
	}
	var found []string
	for _, p := range providerNames {
		pn := p + "-" + name
		// claude-<x> was always reachable as x, account or not
		if q := c.Profiles[pn]; q != nil && (p == "claude" || q.Account != "") {
			found = append(found, pn)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return "", &UnknownError{fmt.Sprintf("unknown profile %q", name)}
	}
	return "", Usagef("several accounts are called %s, use one of: ay-%s", name, strings.Join(found, ", ay-"))
}

// UnknownError is ResolveProfile's and ResolveAccount's answer when
// nothing has the name.
type UnknownError struct{ msg string }

func (e *UnknownError) Error() string { return e.msg }

// ResolveAccount maps what a user typed to an account key: the full name
// (codex-foo), else the one account called that. provider narrows the
// search when it is not empty.
func (c *Config) ResolveAccount(name, provider string) (string, error) {
	var short, full []string
	prov, rest := SplitName(name)
	for _, k := range c.AccountNames() {
		a := c.Accounts[k]
		if provider != "" && a.Provider != provider {
			continue
		}
		n := AccountName(k, a.Provider)
		switch {
		case c.AccountProfile(k) == name || a.Provider == prov && n == rest:
			return k, nil
		case n == name:
			short = append(short, k)
			full = append(full, c.AccountProfile(k))
		}
	}
	switch len(short) {
	case 1:
		return short[0], nil
	case 0:
		return "", &UnknownError{fmt.Sprintf("unknown account %q", name)}
	}
	return "", Usagef("several accounts are called %s, use one of: %s", name, strings.Join(full, ", "))
}
