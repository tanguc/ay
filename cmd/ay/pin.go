package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
	"github.com/tanguc/ay/internal/launch"
	"github.com/tanguc/ay/internal/pins"
)

// claudeAccounts counts claude accounts on a gateway.
func claudeAccounts(c *config.Config, gw string) int {
	n := 0
	for _, a := range c.Accounts {
		if a.Provider == "claude" && a.Gateway == gw {
			n++
		}
	}
	return n
}

func (a *app) mgmt(gw *config.Gateway) (*gateway.Mgmt, error) {
	key, err := gateway.ManagementKey(gw.ManagementKeyFile, a.env)
	if err != nil {
		return nil, err
	}
	return &gateway.Mgmt{URL: gw.URL, Key: key}, nil
}

// keyEnvName is the env var a profile on a gateway with no local config
// reads its pin key from.
func keyEnvName(account string) string {
	r := strings.NewReplacer("-", "_", ".", "_")
	return "AY_KEY_" + strings.ToUpper(r.Replace(account))
}

// setupAccount runs after a claude login: pin key, pin and profile. The
// only claude account on a gateway may go without a pin when the gateway
// has no management key or no account-scope plugin; it then gets a profile
// on the gateway key.
func (a *app) setupAccount(c *config.Config, name string) error {
	acct := c.Accounts[name]
	if acct.Provider != "claude" {
		return nil
	}
	gw := c.Gateways[acct.Gateway]
	pname := config.ProfileName(name)
	existing := c.Profiles[pname]
	if existing != nil && existing.Account != name {
		return fmt.Errorf("profile %s exists and is not for account %s; rename it, then run ay login %s again", pname, name, name)
	}
	alone := claudeAccounts(c, acct.Gateway) == 1
	unpinned := func(why string) error {
		fmt.Fprintf(a.stdout, "%s: no pin (%s); the only claude account on gateway %s uses the gateway key\n", name, why, acct.Gateway)
		if existing != nil {
			return nil
		}
		return a.writeProfile(c, name, "", "")
	}

	m, err := a.mgmt(gw)
	if errors.Is(err, gateway.ErrNoManagementKey) && alone {
		return unpinned("gateway " + acct.Gateway + " has no management key")
	}
	if err != nil {
		return fmt.Errorf("gateway %s: %w", acct.Gateway, err)
	}
	m.HTTP = a.http
	cred, err := accounts.Find(acct, gw.AuthDirs)
	if err != nil {
		return err
	}
	pin, err := pins.PinName(name)
	if err != nil {
		return err
	}
	reuse := ""
	if existing != nil {
		reuse = existing.KeySHA256
	}
	// extra credentials first, the login file last, or under shared
	creds := append([]string{}, acct.ExtraCredentials...)
	var shared []string
	if acct.Shared {
		shared = []string{pins.Glob(cred.Path, gw.AuthDirs)}
	} else {
		creds = append(creds, pins.Glob(cred.Path, gw.AuthDirs))
	}
	res, err := pins.Ensure(m, pin, creds, shared, reuse, a.pinOpts)
	if errors.Is(err, pins.ErrPluginMissing) && alone {
		return unpinned("ay-bulkhead is not installed")
	}
	if err != nil {
		return fmt.Errorf("pin %s on gateway %s: %w", pin, acct.Gateway, err)
	}
	if res.Changed {
		fmt.Fprintf(a.stdout, "%s: pin %s set on gateway %s, key sha256 %s...\n", name, pin, acct.Gateway, res.Sum[:8])
	} else {
		fmt.Fprintf(a.stdout, "%s: pin %s already in place\n", name, pin)
	}
	keyEnv := ""
	if gw.Config == "" {
		keyEnv = keyEnvName(name)
		if existing != nil && existing.KeyEnv != "" {
			keyEnv = existing.KeyEnv
		}
	}
	switch {
	case existing == nil:
		if err := a.writeProfile(c, name, res.Sum, keyEnv); err != nil {
			return err
		}
	case existing.KeySHA256 != res.Sum || existing.KeyEnv != keyEnv:
		if err := config.SetProfileKey(c.Path, a.home, pname, res.Sum, keyEnv); err != nil {
			return fmt.Errorf("update profile %s: %w", pname, err)
		}
		fmt.Fprintf(a.stdout, "%s: profile %s now uses the pin key\n", name, pname)
	}
	if keyEnv != "" {
		fmt.Fprintf(a.stdout, "%s: gateway %s has no local config, so profile %s reads the key from $%s: export the gateway's access.api-keys entry whose sha256 starts with %s\n",
			name, acct.Gateway, pname, keyEnv, res.Sum[:8])
	}
	return nil
}

// otherAccountProfiles are the claude-<account> profiles other than
// pname, the kind plain ay falls back to with no default.
func otherAccountProfiles(c *config.Config, pname string) []string {
	var out []string
	for _, n := range c.ProfileNames() {
		p := c.Profiles[n]
		if n != pname && strings.HasPrefix(n, "claude-") && p.Account != "" && p.AliasOf == "" {
			out = append(out, n)
		}
	}
	return out
}

func (a *app) writeProfile(c *config.Config, name, sum, keyEnv string) error {
	pname := config.ProfileName(name)
	if err := config.PutProfile(c.Path, a.home, pname, config.NewAccountProfile(name, sum, keyEnv, c.ClaudeModels.Fable != "")); err != nil {
		return fmt.Errorf("write profile %s: %w", pname, err)
	}
	fmt.Fprintf(a.stdout, "%s: profile %s written to %s\n", name, pname, c.Path)
	// the first account profile becomes what plain ay runs. A later one
	// never does: when plain ay was running the only account profile, that
	// one is written as the default so it stays what plain ay runs
	others := otherAccountProfiles(c, pname)
	switch {
	case c.Default != "":
	case len(others) == 1:
		if err := config.SetDefault(c.Path, a.home, others[0]); err != nil {
			return fmt.Errorf("write default: %w", err)
		}
		fmt.Fprintf(a.stdout, "%s: default stays %s; change it with ay default\n", name, others[0])
	case len(others) > 1:
		fmt.Fprintf(a.stdout, "%s: default profile left unset, other account profiles exist; ay default <name> picks what plain ay runs\n", name)
	default:
		if err := config.SetDefault(c.Path, a.home, pname); err != nil {
			return fmt.Errorf("write default: %w", err)
		}
		fmt.Fprintf(a.stdout, "%s: default profile set to %s\n", name, pname)
	}
	return nil
}

func (a *app) logout(args []string) error {
	if len(args) != 1 {
		return config.Usagef("usage: ay logout <account>")
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	name := args[0]
	acct := c.Accounts[name]
	if acct == nil {
		return config.Usagef("unknown account %q", name)
	}
	gw := c.Gateways[acct.Gateway]
	pname := config.ProfileName(name)
	prof := c.Profiles[pname]
	if prof != nil && prof.Account != name {
		prof = nil
	}

	if acct.Provider == "claude" {
		pin, err := pins.PinName(name)
		if err != nil {
			return err
		}
		sum := ""
		if prof != nil {
			sum = prof.KeySHA256
		}
		m, err := a.mgmt(gw)
		switch {
		case errors.Is(err, gateway.ErrNoManagementKey) && sum == "":
			fmt.Fprintf(a.stdout, "%s: gateway %s has no management key, no pin to check\n", name, acct.Gateway)
		case err != nil:
			return fmt.Errorf("gateway %s: %w", acct.Gateway, err)
		default:
			m.HTTP = a.http
			r, err := pins.Remove(m, pin, sum)
			if err != nil {
				return fmt.Errorf("pin %s on gateway %s: %w", pin, acct.Gateway, err)
			}
			if r.Keys > 0 {
				fmt.Fprintf(a.stdout, "%s: %d client key(s) removed from gateway %s\n", name, r.Keys, acct.Gateway)
			}
			if r.Pin {
				fmt.Fprintf(a.stdout, "%s: pin %s removed\n", name, pin)
			}
			if r.Disabled {
				fmt.Fprintf(a.stdout, "%s: no pin left, account-scope disabled and no longer required\n", name)
			}
		}
	}
	if prof != nil {
		deleted, err := config.RemoveProfile(c.Path, a.home, pname)
		if err != nil {
			return fmt.Errorf("remove profile %s: %w", pname, err)
		}
		if deleted {
			fmt.Fprintf(a.stdout, "%s: profile %s removed\n", name, pname)
			a.unlinkProfile(c, name, pname)
			if c.Default == pname {
				fmt.Fprintf(a.stdout, "%s: default profile cleared\n", name)
			}
		} else {
			fmt.Fprintf(a.stdout, "%s: profile %s has keys of your own, kept it without its pin key\n", name, pname)
		}
	}
	changed, err := accounts.ClearAliases(c, name)
	switch {
	case errors.Is(err, accounts.ErrNotFound):
	case err != nil:
		return fmt.Errorf("clear aliases: %w", err)
	case changed:
		fmt.Fprintf(a.stdout, "%s: aliases removed from the credential\n", name)
	}
	fmt.Fprintf(a.stdout, "%s: the credential and accounts.%s stay; delete the %s-*.json in %s to sign the account out of the gateway\n",
		name, name, acct.Provider, strings.Join(gw.AuthDirs, ", "))
	return nil
}

// doctorPins checks every profile with its own key, and on each gateway
// with a management key, that pins and profiles agree.
func (a *app) doctorPins(c *config.Config, report func(bool, string, ...any)) {
	for _, n := range c.ProfileNames() {
		p := c.Profiles[n]
		if p.KeySHA256 == "" && p.KeyEnv == "" {
			continue
		}
		gwName := c.GatewayFor(p)
		gw := c.Gateways[gwName]
		if _, err := launch.ClientKey(n, p, gwName, gw, gw.Config, a.env); err != nil {
			report(false, "profile %s key: %v", n, err)
		} else {
			report(true, "profile %s key found", n)
		}
	}
	for _, gwName := range c.GatewayNames() {
		gw := c.Gateways[gwName]
		var pinned []string
		for _, n := range c.ProfileNames() {
			p := c.Profiles[n]
			if p.KeySHA256 != "" && p.Account != "" && c.GatewayFor(p) == gwName {
				pinned = append(pinned, n)
			}
		}
		m, err := a.mgmt(gw)
		if errors.Is(err, gateway.ErrNoManagementKey) {
			if len(pinned) > 0 {
				fmt.Fprintf(a.stdout, "note gateway %s: no management key, pins not checked\n", gwName)
			}
			continue
		}
		if err != nil {
			report(false, "gateway %s management key: %v", gwName, err)
			continue
		}
		m.HTTP = a.http
		st, err := pins.Inspect(m)
		if err != nil {
			report(false, "gateway %s pins: %v", gwName, err)
			continue
		}
		active := st.Plugin != nil && st.Plugin.Registered && st.Plugin.EffectiveEnabled
		switch {
		case len(st.Pins) == 0 && len(pinned) == 0:
			continue
		case !st.Plugin.Installed():
			report(false, "gateway %s: %d pinned profile(s) but ay-bulkhead (account-scope) is not installed", gwName, len(pinned))
		case !active:
			report(false, "gateway %s: account-scope is not active; an ay-bulkhead release that predates pins-only configs refuses one, upgrade it (gateway log: grep account-scope)", gwName)
		default:
			report(true, "gateway %s: account-scope %s active, %d pin(s)", gwName, st.Plugin.Version(), len(st.Pins))
		}
		claimed := map[string]bool{}
		for _, n := range pinned {
			p := c.Profiles[n]
			pinName := ""
			for name, pin := range st.Pins {
				if pin.Has(p.KeySHA256) {
					pinName = name
				}
			}
			if pinName == "" {
				report(false, "profile %s: no pin on gateway %s lists its key; run ay login %s", n, gwName, p.Account)
				continue
			}
			claimed[pinName] = true
			acct := c.Accounts[p.Account]
			cred, err := accounts.Find(acct, gw.AuthDirs)
			if err != nil {
				report(false, "profile %s: pin %s, account %s: %v", n, pinName, p.Account, err)
				continue
			}
			pin, id := st.Pins[pinName], pins.ID(cred.Path, gw.AuthDirs)
			if acct.Shared && !pin.SharedMatches(id) {
				report(false, "profile %s: pin %s does not share %s's credential %s; run ay login %s", n, pinName, p.Account, filepath.Base(cred.Path), p.Account)
				continue
			}
			if !acct.Shared && !pin.Matches(id) {
				report(false, "profile %s: pin %s does not match %s's credential %s; run ay login %s", n, pinName, p.Account, filepath.Base(cred.Path), p.Account)
				continue
			}
			if miss := pin.Missing(acct.ExtraCredentials); len(miss) > 0 {
				report(false, "profile %s: pin %s lacks extra_credentials %s; run ay login %s", n, pinName, strings.Join(miss, ", "), p.Account)
				continue
			}
			report(true, "profile %s: pin %s matches account %s", n, pinName, p.Account)
		}
		for _, an := range c.AccountNames() {
			if c.Accounts[an].Gateway != gwName {
				continue
			}
			pn, err := pins.PinName(an)
			if err != nil {
				continue
			}
			if _, ok := st.Pins[pn]; ok && !claimed[pn] {
				report(false, "gateway %s: pin %s has no profile; run ay login %s or ay logout %s", gwName, pn, an, an)
			}
		}
	}
}
