// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"fmt"
	"strings"

	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
	"github.com/tanguc/ay/internal/launch"
	"github.com/tanguc/ay/internal/pins"
)

// clientKeys reads both key lists of a gateway for ay doctor: from its config
// file, else through the management API. nil when neither can be read, which
// other checks report.
func (a *app) clientKeys(gw *config.Gateway, r *gateway.Remote) *gateway.Keys {
	var keys gateway.Keys
	var err error
	switch {
	case r != nil && r.Err != nil:
		return nil
	case r != nil:
		keys, err = r.M.ClientKeys()
	case gw.Config != "":
		keys, err = gateway.ClientKeys(gw.Config)
	default:
		var m *gateway.Mgmt
		if m, err = a.mgmt(gw); err == nil {
			m.HTTP = a.http
			keys, err = m.ClientKeys()
		}
	}
	if err != nil {
		return nil
	}
	return &keys
}

// ruledKey is a working key with rules, to probe a gateway that has no other.
func (a *app) ruledKey(gw *config.Gateway, r *gateway.Remote) string {
	keys := a.clientKeys(gw, r)
	if keys == nil || gw.KeyEnv != "" {
		return ""
	}
	for _, m := range keys.Managed {
		for _, k := range m.Keys {
			key, st := keys.Find(gateway.KeySum(strings.TrimSpace(k.Key)))
			if pr := st.Problem(a.now()); key != "" && (pr == nil || !pr.Blocked) {
				return key
			}
		}
	}
	return ""
}

// doctorNoFirstKey names the profiles that need the gateway's first plain key
// when it has none.
func (a *app) doctorNoFirstKey(c *config.Config, gwName string, report func(bool, string, ...any)) {
	var need []string
	for _, n := range c.ProfileNames() {
		p := c.Profiles[n]
		if p.AliasOf == "" && p.Pick == nil && p.KeySHA256 == "" && p.KeyEnv == "" && c.GatewayFor(p) == gwName {
			need = append(need, n)
		}
	}
	if len(need) > 0 {
		report(false, "gateway %s: every client key has rules, so there is none for profile %s; add one to access.api-keys in the gateway config",
			gwName, strings.Join(need, ", "))
	}
}

// doctorKey checks that the gateway has the key of a profile, and that it
// works and goes on doing so. keys is nil when the lists are not known.
func (a *app) doctorKey(c *config.Config, name, gwName, key string, keys *gateway.Keys, report func(bool, string, ...any)) {
	if keys == nil {
		report(true, "profile %s key found", name)
		return
	}
	p, gw := c.Profiles[name], c.Gateways[gwName]
	sum, pin := gateway.KeySum(key), ""
	if p.Account != "" {
		pin, _ = pins.PinName(p.Account)
	}
	fix := func(pr *gateway.KeyProblem) string { return launch.KeyFix(c, name, p, gw, pr) }
	if found, _ := keys.Find(sum); found == "" {
		do := "give it another key"
		if p.Account != "" {
			do = "run ay login " + c.AccountProfile(p.Account)
		}
		report(false, "profile %s: gateway %s does not have the client key it uses; %s", name, gwName, do)
		return
	}
	st := keys.State(sum, pin)
	if pr := st.Problem(a.now()); pr != nil {
		report(false, "profile %s: its client key %s; %s", name, pr.Text, fix(pr))
		return
	}
	// an older gateway leaves the rules in its config file, but takes no key
	// that has any
	if st != nil && gateway.Refuses(gw.URL, key) {
		do := "ask who runs the gateway"
		if p.Account != "" {
			do = "run ay login " + c.AccountProfile(p.Account)
		}
		report(false, "profile %s: gateway %s refuses its client key, which has rules; gateways up to 0.6 do not know those; %s", name, gwName, do)
		return
	}
	more := ""
	if say := st.Short(a.now()); say != "" {
		more = " (" + say + ")"
	}
	report(true, "profile %s key found%s", name, more)
	if st != nil && st.EndsAt != nil {
		fmt.Fprintf(a.stdout, "note profile %s: a newer key is there already; %s\n", name, fix(&gateway.KeyProblem{Replaced: true}))
	}
}
