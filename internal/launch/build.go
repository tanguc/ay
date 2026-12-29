// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

// Package launch builds the environment and argv for claude code and
// execs it.
package launch

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
)

// OneM is the window above which model ids get [1m]: claude code caps
// unknown models near 180K otherwise.
const OneM = 180000

type Input struct {
	Config  *config.Config
	Profile string
	Args    []string
	Env     map[string]string // inherited environment
	Now     time.Time
	Home    string

	// PickedFrom is the chooser profile that resolved to Profile
	PickedFrom string

	// Remote reaches a gateway with remote: true
	Remote func(*config.Gateway) *gateway.Remote
}

type Plan struct {
	Profile    string // after alias_of
	PickedFrom string // the chooser profile that named it, empty when none
	Env        map[string]string
	Argv       []string
	Notices    []string // stderr lines, in order

	// Pre runs before exec: the top-level commands, then the profile's.
	// They get Env plus AY_GATEWAY_URL set to GatewayURL.
	Pre        []config.Command
	GatewayURL string

	// GatewayKey and AuthDirs tell a signed-out gateway before exec
	GatewayKey string
	AuthDirs   []string

	// Config and Args are what the plan came from: Args are the user's own
	Config *config.Config
	Args   []string

	// Reminder is the reminder of the catalog for the model, empty for none
	Reminder string

	// MinClaude is the oldest Claude Code version this plan may start
	MinClaude string
}

// owned vars never pass through from the parent: ay sets them from
// the profile or leaves them out
var owned = []string{
	"ANTHROPIC_API_KEY",
	"ANTHROPIC_AUTH_TOKEN",
	"ANTHROPIC_BASE_URL",
	"ANTHROPIC_MODEL",
	"ANTHROPIC_SMALL_FAST_MODEL",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"CLAUDE_CODE_AUTO_COMPACT_WINDOW",
	"CLAUDE_AUTOCOMPACT_PCT_OVERRIDE",
	"AY_ACCOUNT",
	"AY_LOGIN_UNTIL",
	"AY_PROFILE",
	"AY_PICKED_FROM",
	"AY_LABEL",
	"AY_EXTRA_MODEL",
	// TODO(remove after one release): pre-rename names, scrubbed so stale
	// values from old shells never reach the child
	"TOSUN_ACCOUNT",
	"TOSUN_LOGIN_UNTIL",
}

func tierVar(tier, suffix string) string {
	return "ANTHROPIC_DEFAULT_" + strings.ToUpper(tier) + "_MODEL" + suffix
}

// startRow is the slot that holds the start model, or the id itself. Claude
// Code finds its own models among the rows of /model, but adds a row "Custom
// model" for any other id, even when a slot has it.
func startRow(id string, env map[string]string) string {
	if strings.HasPrefix(id, "claude-") {
		return id
	}
	for _, t := range []string{"opus", "fable", "sonnet", "haiku"} { // as /model lists them
		if env[tierVar(t, "")] == id {
			return t
		}
	}
	return id
}

// extraVar is the row of /model besides the slots.
const extraVar = "ANTHROPIC_CUSTOM_MODEL_OPTION"

func init() {
	for _, t := range config.Tiers {
		owned = append(owned, tierVar(t, ""), tierVar(t, "_NAME"), tierVar(t, "_DESCRIPTION"))
	}
}

// Profile looks up a profile and follows alias_of. notice is set when an
// old name was used.
func Profile(c *config.Config, name string) (string, *config.Profile, string, error) {
	p := c.Profiles[name]
	if p == nil {
		return "", nil, "", config.Usagef("unknown profile %q", name)
	}
	if p.AliasOf != "" {
		return p.AliasOf, c.Profiles[p.AliasOf], fmt.Sprintf("%s is now %s", name, p.AliasOf), nil
	}
	return name, p, "", nil
}

// Window returns the compaction window. set is false when none is
// configured. warn is non-empty when the value was clamped.
func Window(p *config.Profile, env map[string]string) (n int, set bool, warn string, err error) {
	src := "window"
	switch {
	case p.WindowEnv != "" && env[p.WindowEnv] != "":
		raw := env[p.WindowEnv]
		src = p.WindowEnv
		if strings.Trim(raw, "0123456789") != "" {
			return 0, false, "", config.Usagef("%s=%q: window must be digits", src, raw)
		}
		n, err = strconv.Atoi(raw)
		if err != nil {
			return 0, false, "", config.Usagef("%s=%q: %v", src, raw, err)
		}
	case p.Window > 0:
		n = p.Window
	default:
		return 0, false, "", nil
	}
	if n == 0 {
		return 0, false, "", config.Usagef("%s: window must be above 0", src)
	}
	if p.WindowMin > 0 {
		if n < p.WindowMin {
			return 0, false, "", config.Usagef("%s=%d is below window_min %d", src, n, p.WindowMin)
		}
		if p.MaxWindow > 0 && n > p.MaxWindow {
			return 0, false, "", config.Usagef("%s=%d is above max_window %d", src, n, p.MaxWindow)
		}
	} else if p.MaxWindow > 0 && n > p.MaxWindow {
		warn = fmt.Sprintf("%s=%d is above max_window, using %d", src, n, p.MaxWindow)
		n = p.MaxWindow
	}
	return n, true, warn, nil
}

func with1M(id string, window int) string {
	if window > OneM && !strings.HasSuffix(id, "[1m]") {
		return id + "[1m]"
	}
	return id
}

func sameURL(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// overrides applies inherited AY_GATEWAY_URL and AY_GATEWAY_CONFIG,
// ignoring (and dropping) those that would cross an isolation boundary or take
// the key a gateway gave to another one.
func overrides(c *config.Config, p *config.Profile, gwName string, gw *config.Gateway, in Input, child map[string]string, notices *[]string) (url, cfgPath string) {
	url, cfgPath = gw.URL, gw.Config
	envURL := in.Env["AY_GATEWAY_URL"]
	envCfg := config.ExpandHome(in.Env["AY_GATEWAY_CONFIG"], in.Home)

	isolatedBy := func(match func(*config.Gateway) bool) string {
		for _, n := range c.GatewayNames() {
			g := c.Gateways[n]
			if g.Isolated && n != gwName && match(g) {
				return n
			}
		}
		return ""
	}
	ignore := func(key, why string) {
		*notices = append(*notices, fmt.Sprintf("warning: ignoring inherited %s, %s", key, why))
		delete(child, key)
	}

	urlOwner := isolatedBy(func(g *config.Gateway) bool { return envURL != "" && sameURL(g.URL, envURL) })
	cfgOwner := isolatedBy(func(g *config.Gateway) bool { return envCfg != "" && g.Config == envCfg })
	if envURL != "" {
		switch {
		case p.Synced != nil && !sameURL(envURL, gw.URL):
			ignore("AY_GATEWAY_URL", "the key of this profile is for gateway "+gwName+" alone")
		case gw.Isolated && !sameURL(envURL, gw.URL):
			ignore("AY_GATEWAY_URL", "this profile uses isolated gateway "+gwName)
		case !gw.Isolated && urlOwner != "":
			ignore("AY_GATEWAY_URL", "it points at isolated gateway "+urlOwner)
		default:
			url = envURL
		}
	}
	if envCfg != "" {
		switch {
		case gw.Remote:
			ignore("AY_GATEWAY_CONFIG", "gateway "+gwName+" is remote, its config is not on this machine")
		case gw.Isolated && envCfg != gw.Config:
			ignore("AY_GATEWAY_CONFIG", "this profile uses isolated gateway "+gwName)
		case !gw.Isolated && cfgOwner != "":
			ignore("AY_GATEWAY_CONFIG", "it points at isolated gateway "+cfgOwner)
		default:
			cfgPath = envCfg
		}
	}
	return url, cfgPath
}

func scrubHeaders(h string) []string {
	var keep []string
	for _, line := range strings.Split(h, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, _, _ := strings.Cut(line, ":")
		if strings.EqualFold(strings.TrimSpace(name), "x-api-key") {
			continue
		}
		keep = append(keep, line)
	}
	return keep
}

// Build computes the child environment and argv for a profile. It reads
// the gateway key and the account credential but runs nothing.
func Build(in Input) (*Plan, error) {
	c := in.Config
	name, p, aliasNotice, err := Profile(c, in.Profile)
	if err != nil {
		return nil, err
	}
	if p.Pick != nil {
		return nil, config.Usagef("profile %s only picks a profile at launch, it cannot be built", name)
	}
	plan := &Plan{Profile: name, PickedFrom: in.PickedFrom, MinClaude: c.MinClaude(), Config: c, Args: in.Args}
	if aliasNotice != "" {
		plan.Notices = append(plan.Notices, aliasNotice)
	}

	models, err := c.ResolveModels(p)
	if err != nil {
		return nil, config.Usagef("profile %s: %v", name, err)
	}
	window, haveWindow, warn, err := Window(p, in.Env)
	if err != nil {
		return nil, err
	}
	if warn != "" {
		plan.Notices = append(plan.Notices, "warning: "+warn)
	}

	child := make(map[string]string, len(in.Env)+16)
	for k, v := range in.Env {
		child[k] = v
	}
	for _, k := range owned {
		delete(child, k)
	}
	// a slot this profile leaves empty (fable without a model, or one ay
	// does not know) would otherwise show a stale entry in /model
	for k := range child {
		if config.IsModelSlotVar(k) {
			delete(child, k)
		}
	}
	// the extra row of the family this session was started from
	if in.Env["AY_EXTRA_MODEL"] != "" {
		for _, x := range []string{"", "_NAME", "_DESCRIPTION"} {
			delete(child, extraVar+x)
		}
	}
	// env: comes after the scrub; it cannot name a variable ay sets
	for k, v := range config.MergeEnv(c.Env, p.Env) {
		if v == nil {
			delete(child, k)
		} else {
			child[k] = *v
		}
	}
	headers := scrubHeaders(in.Env["ANTHROPIC_CUSTOM_HEADERS"])

	gwName := c.GatewayFor(p)
	gw := c.Gateways[gwName]
	url, cfgPath := overrides(c, p, gwName, gw, in, child, &plan.Notices)
	if p.GatewayURL != "" {
		url = p.GatewayURL
	}
	files := accounts.Store{Dirs: gw.AuthDirs}
	if gw.Remote {
		files.Remote = &gateway.Remote{Err: errors.New("no way to reach it")}
		if in.Remote != nil {
			files.Remote = in.Remote(gw)
		}
	}
	key, state, err := ClientKey(c, name, p, gwName, gw, cfgPath, in.Env, files.Remote)
	if err != nil {
		return nil, err
	}
	if pr := state.Problem(in.Now); pr != nil {
		say := fmt.Sprintf("the client key of profile %s %s; %s", name, pr.Text, KeyFix(c, name, p, pr))
		// for one that a gateway gave, ay knows how it was at the last look
		if pr.Blocked && p.Synced == nil {
			return nil, errors.New(say)
		}
		plan.Notices = append(plan.Notices, "warning: "+say)
	}
	if files.Remote != nil && files.Remote.Stale != nil {
		plan.Notices = append(plan.Notices, fmt.Sprintf("warning: gateway %s did not give its client key (%v), using the one of the last start", gwName, files.Remote.Stale))
	}

	plan.GatewayKey, plan.AuthDirs = key, gw.AuthDirs

	var missing []string
	for _, f := range p.RequireFiles {
		if _, err := os.Stat(f); err != nil {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("profile %s needs missing files: %s", name, strings.Join(missing, ", "))
	}

	child["ANTHROPIC_BASE_URL"] = url
	child["AY_PROFILE"] = name
	if in.PickedFrom != "" {
		child["AY_PICKED_FROM"] = in.PickedFrom
	}
	if p.Label != "" {
		child["AY_LABEL"] = p.Label
	}
	for _, t := range append(config.Tiers, "main") {
		id := models.Get(t)
		if id == "" {
			continue // fable without a model
		}
		id = with1M(id, window)
		if t == "main" {
			child["ANTHROPIC_MODEL"] = startRow(id, child)
		} else {
			child[tierVar(t, "")] = id
		}
	}
	if f := p.Family; f != nil && f.Extra != "" {
		child[extraVar], child["AY_EXTRA_MODEL"] = with1M(f.Extra, window), "1"
		child[extraVar+"_NAME"] = c.Title(f.Account, f.Extra) + " (" + p.ShownAs(c) + ")"
		delete(child, extraVar+"_DESCRIPTION")
	}
	if p.SmallFast != "" {
		id, err := c.Expand(p.SmallFast)
		if err != nil {
			return nil, config.Usagef("profile %s: small_fast: %v", name, err)
		}
		child["ANTHROPIC_SMALL_FAST_MODEL"] = with1M(id, window)
	}
	if haveWindow {
		pct := p.AutocompactPct
		if pct == 0 {
			pct = 80
		}
		child["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] = strconv.Itoa(window)
		child["CLAUDE_AUTOCOMPACT_PCT_OVERRIDE"] = strconv.Itoa(pct)
	}
	setNames(c, name, p, models, child)

	loginOK := false
	if p.Account != "" {
		a := c.Accounts[p.Account]
		if a.LoginToken && in.Env["AY_ACCOUNT_LOGIN"] != "0" {
			tok, until, err := loginToken(a, files, in.Now)
			if err != nil {
				plan.Notices = append(plan.Notices, fmt.Sprintf("warning: %s account login unavailable (%v), using the gateway key", p.Account, err))
			} else {
				loginOK = true
				child["CLAUDE_CODE_OAUTH_TOKEN"] = tok
				child["AY_LOGIN_UNTIL"] = strconv.FormatInt(until.Unix(), 10)
				headers = append(headers, "X-Api-Key: "+key)
				plan.Notices = append(plan.Notices, fmt.Sprintf("%s account login, claude.ai features until %s", p.Account, until.Local().Format("15:04")))
			}
		}
	}
	if !loginOK {
		child["ANTHROPIC_AUTH_TOKEN"] = key
	}
	if len(headers) > 0 {
		child["ANTHROPIC_CUSTOM_HEADERS"] = strings.Join(headers, "\n")
	} else {
		delete(child, "ANTHROPIC_CUSTOM_HEADERS")
	}

	plan.Env = child
	args := c.ExpandArgs(in.Args)
	plan.Argv = argv(c, p, startEffort(c, p, args, child, in.Home), child, args)
	plan.Reminder = Reminds(c, p, child, OpenArgs(append(append([]string{}, p.ClaudeArgs...), args...)))
	plan.Pre = append(append([]config.Command{}, c.Pre...), p.Pre...)
	plan.GatewayURL = url
	if p.Banner != "" {
		plan.Notices = append(plan.Notices, p.Banner)
	}
	return plan, nil
}

// ClientKey is the key a profile sends: its key_env, else the gateway
// client key whose sha256 is key_sha256, else the gateway's first key. r
// has the keys of a remote gateway, nil for one on this machine. The state is
// nil when the key has no rules or ay cannot know without asking. A key that
// a gateway gave this computer is in a file of its own.
func ClientKey(c *config.Config, name string, p *config.Profile, gwName string, gw *config.Gateway, cfgPath string, env map[string]string, r *gateway.Remote) (string, *gateway.KeyState, error) {
	given := func() string { return gateway.SyncedKey(c.Synced.Dir, gwName, gw.URL, p.KeySHA256) }
	switch {
	case p.Synced != nil:
		key := given()
		if key == "" {
			return "", nil, fmt.Errorf("the key of %s from gateway %s is not on this computer, or has just changed; run ay sync, then start it again", name, gwName)
		}
		return key, &gateway.KeyState{Name: name, Paused: p.Synced.Paused, ExpiresAt: p.Synced.EndsAt}, nil
	case p.KeyEnv != "":
		key := strings.TrimSpace(env[p.KeyEnv])
		if key == "" {
			return "", nil, fmt.Errorf("profile %s: empty client key ($%s)", name, p.KeyEnv)
		}
		if p.KeySHA256 != "" && gateway.KeySum(key) != p.KeySHA256 {
			return "", nil, fmt.Errorf("profile %s: $%s does not match key_sha256", name, p.KeyEnv)
		}
		return key, nil, nil
	case r != nil && p.KeySHA256 != "" && given() != "":
		return given(), nil, nil
	case r != nil && (p.KeySHA256 != "" || gw.KeyEnv == ""):
		key, err := r.ClientKey(p.KeySHA256)
		if err != nil {
			return "", nil, fmt.Errorf("gateway %s is remote and did not give its client keys: %w", gwName, err)
		}
		switch {
		case key != "":
			return key, r.State, nil
		case p.KeySHA256 != "":
			return "", nil, fmt.Errorf("profile %s: gateway %s has no client key with key_sha256 %s...; %s", name, gwName, p.KeySHA256[:8], keyGone(name, p))
		}
		return "", nil, fmt.Errorf("gateway %s: no client key in its access.api-keys", gwName)
	case p.KeySHA256 != "":
		if cfgPath == "" {
			return "", nil, fmt.Errorf("profile %s: key_sha256 needs the gateway config file; gateway %s has none, set key_env on the profile", name, gwName)
		}
		keys, err := gateway.ClientKeys(cfgPath)
		if err != nil {
			return "", nil, fmt.Errorf("gateway %s: %w", gwName, err)
		}
		key, state := keys.Find(p.KeySHA256)
		if key == "" {
			return "", nil, fmt.Errorf("profile %s: no client key with key_sha256 %s... in %s; %s", name, p.KeySHA256[:8], cfgPath, keyGone(name, p))
		}
		return key, state, nil
	}
	key, err := gateway.ReadKey(cfgPath, gw.KeyEnv, env)
	if err != nil {
		return "", nil, fmt.Errorf("gateway %s: %w", gwName, err)
	}
	if key == "" {
		src := cfgPath + " access.api-keys"
		if gw.KeyEnv != "" {
			src = "$" + gw.KeyEnv
		}
		return "", nil, fmt.Errorf("gateway %s: empty client key (%s)", gwName, src)
	}
	return key, nil, nil
}

func loginToken(a *config.Account, files accounts.Store, now time.Time) (string, time.Time, error) {
	cred, err := files.Find(a)
	if err != nil {
		if errors.Is(err, accounts.ErrNotFound) {
			return "", time.Time{}, errors.New("no credential")
		}
		return "", time.Time{}, err
	}
	return accounts.LoginToken(cred, now)
}

// setNames fills the /model picker labels. A profile with an account gets
// "Opus 5.5 (<label>)" per slot, from the model id and its label (else the
// account or pool name); others get the label as is. names: wins.
func setNames(c *config.Config, profile string, p *config.Profile, models config.Models, env map[string]string) {
	for _, t := range config.Tiers {
		id := models.Get(t)
		if id == "" {
			continue
		}
		name, desc := p.Label, p.Description
		switch {
		case p.Synced != nil:
			name = fmt.Sprintf("%s (%s)", config.PrettyName(strings.TrimSuffix(id, "[1m]")), p.Synced.Label(profile))
		case p.Account != "":
			label := p.ShownAs(c)
			if p.AccountModels {
				// the resolved id carries the -<account> alias suffix
				id = c.ClaudeModels.ID(t)
			}
			name = fmt.Sprintf("%s (%s)", config.PrettyName(strings.TrimSuffix(id, "[1m]")), label)
		case p.Label != "" && c.ClaudeModels.ID(t) != "" && strings.TrimSuffix(id, "[1m]") == c.ClaudeModels.ID(t):
			// several accounts behind one key: the label alone would be on every row
			name = fmt.Sprintf("%s (%s)", config.PrettyName(strings.TrimSuffix(id, "[1m]")), p.Label)
		}
		if n, ok := p.Names[t]; ok {
			if n.Name != "" {
				name = n.Name
			}
			if n.Description != "" {
				desc = n.Description
			}
		}
		if name != "" {
			env[tierVar(t, "_NAME")] = name
		}
		if desc != "" {
			env[tierVar(t, "_DESCRIPTION")] = desc
		}
	}
}

func argv(c *config.Config, p *config.Profile, effort string, env map[string]string, user []string) []string {
	out := []string{"claude"}
	skip := c.SkipPerms()
	if p.SkipPermissions != nil {
		skip = *p.SkipPermissions
	}
	if skip {
		out = append(out, "--dangerously-skip-permissions")
	}
	if effort != "" {
		out = append(out, "--effort", effort)
	}
	for _, d := range p.PluginDirs {
		out = append(out, "--plugin-dir", d)
	}
	if p.MCPConfig != "" {
		out = append(out, "--mcp-config", p.MCPConfig)
	}
	if len(p.DisallowedTools) > 0 {
		// joined: the flag is variadic, so separate values would swallow a trailing prompt
		out = append(out, "--disallowedTools="+strings.Join(p.DisallowedTools, ","))
	}
	add, rest := systemPrompt(c, p, env, user)
	return append(append(out, add...), rest...)
}

func keyGone(name string, p *config.Profile) string {
	if p.Account != "" {
		return "run ay login " + p.Account
	}
	return "put the sha256 of another key in key_sha256 of profile " + name + ", or remove the profile"
}

// KeyFix says what to do about the key of a profile.
func KeyFix(c *config.Config, name string, p *config.Profile, pr *gateway.KeyProblem) string {
	switch {
	case p.Synced != nil:
		return "whoever runs gateway " + p.Gateway + " can change that"
	case pr.Replaced && p.Account != "":
		return "run ay login " + c.AccountProfile(p.Account)
	case pr.Replaced:
		return "put the sha256 of the new key in key_sha256 of profile " + name
	case pr.Paused:
		return "run ay key resume " + pr.Key
	}
	return "give it a later date with ay key limits " + pr.Key + " --expires <date>"
}
