package accounts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/config"
)

// ErrNoAliasRules means the provider has no alias rewrite in v0.1.
var ErrNoAliasRules = errors.New("no alias rules for this provider")

// FixAliases rewrites one account's newest credential. changed reports
// whether the file was replaced.
func FixAliases(c *config.Config, name string) (changed bool, err error) {
	a := c.Accounts[name]
	if a == nil {
		return false, config.Usagef("unknown account %q", name)
	}
	aliases, ok := Aliases(c, name, a)
	if !ok {
		return false, ErrNoAliasRules
	}
	cred, err := Find(a, c.Gateways[a.Gateway].AuthDirs)
	if err != nil {
		return false, err
	}
	return SafeRewrite(cred.Path, func(data []byte) ([]byte, error) {
		return Rewrite(data, a, aliases)
	})
}

// LoginArgs is the gateway command line for an account's login flow.
func LoginArgs(gw *config.Gateway, a *config.Account) []string {
	args := []string{"-config", gw.Config}
	switch a.Provider {
	case "claude":
		args = append(args, "-claude-login")
	case "codex":
		args = append(args, "-codex-login")
	case "antigravity":
		args = append(args, "-antigravity-login")
	case "copilot":
		args = append(args, "-copilot-login", "-copilot-host", a.CopilotHost())
	}
	return append(args, "-no-browser")
}

// Login runs the gateway's login flow for an account, checks the fresh
// credential belongs to it, then applies its aliases.
func Login(c *config.Config, name string, now func() time.Time, stdout io.Writer) error {
	a := c.Accounts[name]
	if a == nil {
		return config.Usagef("unknown account %q", name)
	}
	gw := c.Gateways[a.Gateway]
	if gw.Binary == "" {
		return config.Usagef("gateway %s has no binary for login", a.Gateway)
	}
	if gw.Config == "" {
		return config.Usagef("gateway %s has no config for login", a.Gateway)
	}

	// mtimes can be coarser than the clock
	marker := now().Truncate(time.Second)
	cmd := exec.Command(gw.Binary, LoginArgs(gw, a)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gateway login: %w", err)
	}

	prefix, keep := matcher(a)
	var fresh []*Credential
	for _, cr := range candidates(gw.AuthDirs, prefix) {
		if !cr.ModTime.Before(marker) {
			fresh = append(fresh, cr)
		}
	}
	if newest(fresh, keep) == nil {
		if a.Provider == "claude" {
			if other := newest(fresh, func(*Credential) bool { return true }); other != nil {
				return mismatch(c, name, other)
			}
		}
		return fmt.Errorf("login finished but no new %s credential for %s turned up in %s", a.Provider, name, strings.Join(gw.AuthDirs, ", "))
	}

	if _, ok := Aliases(c, name, a); ok {
		changed, err := FixAliases(c, name)
		if err != nil {
			return fmt.Errorf("apply aliases: %w", err)
		}
		if changed {
			fmt.Fprintf(stdout, "%s: aliases applied\n", name)
		}
	}
	fmt.Fprintf(stdout, "%s: logged in\n", name)
	if gw.Isolated {
		fmt.Fprintf(stdout, "hint: restart the %s gateway if it does not pick up the rewritten credential\n", a.Gateway)
	}
	return nil
}

// mismatch names only the other credential's email domain, never the
// address or the file name (which carries the address).
func mismatch(c *config.Config, want string, other *Credential) error {
	email := other.str("email")
	domain := "an unknown domain"
	if i := strings.LastIndex(email, "@"); i >= 0 && i < len(email)-1 {
		domain = "@" + email[i+1:]
	}
	tag := ""
	for _, n := range c.AccountNames() {
		x := c.Accounts[n]
		if n != want && x.Provider == "claude" && strings.EqualFold(x.Email, email) {
			tag = fmt.Sprintf(" (account %s)", n)
			break
		}
	}
	return fmt.Errorf("the new claude credential belongs to an account at %s%s, not %s; move that claude-*.json out of %s and retry",
		domain, tag, want, filepath.Dir(other.Path))
}

// ClearAliases takes model_aliases, priority and weight off the account's
// newest credential, undoing FixAliases.
func ClearAliases(c *config.Config, name string) (changed bool, err error) {
	a := c.Accounts[name]
	if a == nil {
		return false, config.Usagef("unknown account %q", name)
	}
	cred, err := Find(a, c.Gateways[a.Gateway].AuthDirs)
	if err != nil {
		return false, err
	}
	return SafeRewrite(cred.Path, func(data []byte) ([]byte, error) {
		obj, err := parseObject(data)
		if err != nil {
			return nil, err
		}
		for _, k := range []string{"priority", "weight", "model-aliases", "model_aliases"} {
			obj = obj.del(k)
		}
		out := obj.marshal()
		if !bytes.HasSuffix(data, []byte("\n")) {
			out = bytes.TrimSuffix(out, []byte("\n"))
		}
		return out, nil
	})
}
