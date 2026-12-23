package config

import (
	"fmt"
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

// Shortcuts maps codex, copilot and gemini to the profile of that
// provider's first account, unless a profile has the name.
func (c *Config) Shortcuts() map[string]string {
	out := map[string]string{}
	for provider := range providers {
		name := CommandProvider(provider)
		if provider == "claude" || c.Profiles[name] != nil {
			continue
		}
		for _, k := range c.AccountsOf(provider) {
			pn := c.AccountProfile(k)
			if p := c.Profiles[pn]; p != nil && p.Account == k {
				out[name] = pn
				break
			}
		}
	}
	return out
}

// ResolveProfile maps what a user typed to a profile: the profile of that
// name, else a provider's first account (codex), else the one account
// called that (foo for codex-foo). The error is a UsageError; when several
// accounts have the name it lists their commands.
func (c *Config) ResolveProfile(name string) (string, error) {
	if c.Profiles[name] != nil {
		return name, nil
	}
	if pn := c.Shortcuts()[name]; pn != "" {
		return pn, nil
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
