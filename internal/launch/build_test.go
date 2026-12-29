// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package launch

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/catalog"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
)

var now = time.Date(2030, 1, 2, 10, 0, 0, 0, time.UTC)

const cfgSrc = `
version: 1
skip_permissions: true
claude_models: {opus: claude-opus-5-5, sonnet: claude-sonnet-5-5, haiku: claude-haiku-5-5}
gateways:
  main: {url: "http://127.0.0.1:8317", config: DIR/main.yaml, auth_dirs: [DIR/auth]}
  client: {url: "http://127.0.0.1:8320", config: DIR/client.yaml, auth_dirs: [DIR/auth], isolated: true}
  envkey: {url: "http://127.0.0.1:9000", key_env: ENV_KEY}
accounts:
  work: {provider: claude, gateway: main, email: me@example.com, login_token: true, pools: [team]}
  plain: {provider: claude, gateway: main, email: other@example.com}
profiles:
  claude:
    account: work
    models: {opus: "{opus}[1m]", sonnet: "{sonnet}[1m]", haiku: "{haiku}"}
  claude-work: {account: work, account_models: true, label: Work}
  claude-team: {account: work, account_models: true, pool: team}
  plainp: {account: plain, model: "{sonnet}"}
  glm:
    model: zai/glm-5.2
    max_window: 950000
    window_env: CC_ZAI_WINDOW
    label: GLM 5.2
    description: big context
  bounded: {model: m, window: 150000, window_min: 100000, max_window: 200000, window_env: BW}
  codex:
    gateway_url: http://127.0.0.1:8319
    models: {opus: gpt-terra, sonnet: gpt-luna, haiku: gpt-mini, main: gpt-luna}
    window: 250000
    autocompact_pct: 90
    label: Codex
    names: {opus: {name: Terra, description: deep}}
  at180: {model: m, window: 180000}
  at180001: {model: m, window: 180001}
  client-p: {gateway: client, model: client-sonnet}
  envkey-p: {gateway: envkey, model: m}
  free:
    model: openrouter/free
    small_fast: openrouter/free
    window: 170000
    skip_permissions: false
    claude_args: [--no-chrome]
    append_system_prompt: be brief
    plugin_dirs: [DIR/plugin]
    mcp_config: DIR/mcp.json
    disallowed_tools: [WebSearch, WebFetch]
    require_files: [DIR/plugin/hooks.json]
    banner: "free router"
  old-name: {alias_of: glm}
`

type fixture struct {
	dir string
	cfg *config.Config
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "auth"), 0o700)
	os.MkdirAll(filepath.Join(dir, "plugin"), 0o700)
	os.WriteFile(filepath.Join(dir, "main.yaml"), []byte("api-keys:\n  - sk-main\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "client.yaml"), []byte("api-keys:\n  - sk-client\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "plugin", "hooks.json"), []byte("{}"), 0o600)
	c, err := config.Parse([]byte(strings.ReplaceAll(cfgSrc, "DIR", dir)), "/home/test")
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{dir, c}
}

func (f *fixture) cred(t *testing.T, email, expired string) {
	t.Helper()
	body := `{"email":"` + email + `","access_token":"fake-oauth","refresh_token":"fake-r","expired":"` + expired + `"}`
	os.WriteFile(filepath.Join(f.dir, "auth", "claude-1.json"), []byte(body), 0o600)
}

func (f *fixture) build(t *testing.T, profile string, env map[string]string, args ...string) *Plan {
	t.Helper()
	p, err := f.try(profile, env, args...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) try(profile string, env map[string]string, args ...string) (*Plan, error) {
	if env == nil {
		env = map[string]string{}
	}
	return Build(Input{Config: f.cfg, Profile: profile, Args: args, Env: env, Now: now, Home: "/home/test"})
}

func expectEnv(t *testing.T, p *Plan, want map[string]string) {
	t.Helper()
	for k, v := range want {
		got, ok := p.Env[k]
		if v == "" {
			if ok {
				t.Errorf("%s set to %q, want unset", k, got)
			}
			continue
		}
		if got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func hasNotice(p *Plan, sub string) bool {
	for _, n := range p.Notices {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}

// rule 1
func TestModelsAlwaysSet(t *testing.T) {
	f := setup(t)
	p := f.build(t, "glm", nil)
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_DEFAULT_OPUS_MODEL":   "zai/glm-5.2",
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "zai/glm-5.2",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":  "zai/glm-5.2",
		"ANTHROPIC_MODEL":                "opus",
	})
	p = f.build(t, "claude", map[string]string{"AY_ACCOUNT_LOGIN": "0"})
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_DEFAULT_OPUS_MODEL":   "claude-opus-5-5[1m]",
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "claude-sonnet-5-5[1m]",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":  "claude-haiku-5-5",
		"ANTHROPIC_MODEL":                "claude-opus-5-5[1m]", // main defaults to opus
	})
	p = f.build(t, "claude-work", map[string]string{"AY_ACCOUNT_LOGIN": "0"})
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "claude-sonnet-5-5-work",
		"ANTHROPIC_MODEL":                "claude-opus-5-5-work",
	})
	p = f.build(t, "claude-team", map[string]string{"AY_ACCOUNT_LOGIN": "0"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_DEFAULT_HAIKU_MODEL": "claude-haiku-5-5-team"})
}

// a start model that is in a slot is named by the slot, or /model shows it twice
func TestStartRow(t *testing.T) {
	env := map[string]string{
		"ANTHROPIC_DEFAULT_OPUS_MODEL": "x/a", "ANTHROPIC_DEFAULT_FABLE_MODEL": "x/b",
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "claude-opus-5-5", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "x/a",
	}
	for id, want := range map[string]string{"x/a": "opus", "x/b": "fable", "x/c": "x/c", "claude-opus-5-5": "claude-opus-5-5"} {
		if got := startRow(id, env); got != want {
			t.Errorf("%s starts as %q, want %q", id, got, want)
		}
	}
}

// rule 2
func TestWindow(t *testing.T) {
	f := setup(t)
	glm := f.cfg.Profiles["glm"]
	bounded := f.cfg.Profiles["bounded"]
	cases := []struct {
		name    string
		p       *config.Profile
		env     map[string]string
		want    int
		set     bool
		warn    bool
		wantErr bool
	}{
		{"no window", glm, nil, 0, false, false, false},
		{"env sets it", glm, map[string]string{"CC_ZAI_WINDOW": "500000"}, 500000, true, false, false},
		{"at max", glm, map[string]string{"CC_ZAI_WINDOW": "950000"}, 950000, true, false, false},
		{"clamped", glm, map[string]string{"CC_ZAI_WINDOW": "950001"}, 950000, true, true, false},
		{"not digits", glm, map[string]string{"CC_ZAI_WINDOW": "200k"}, 0, false, false, true},
		{"negative", glm, map[string]string{"CC_ZAI_WINDOW": "-5"}, 0, false, false, true},
		{"zero", glm, map[string]string{"CC_ZAI_WINDOW": "0"}, 0, false, false, true},
		{"empty env uses default", bounded, map[string]string{"BW": ""}, 150000, true, false, false},
		{"default", bounded, nil, 150000, true, false, false},
		{"at min", bounded, map[string]string{"BW": "100000"}, 100000, true, false, false},
		{"below min", bounded, map[string]string{"BW": "99999"}, 0, false, false, true},
		{"above max with min", bounded, map[string]string{"BW": "200001"}, 0, false, false, true},
		{"at max with min", bounded, map[string]string{"BW": "200000"}, 200000, true, false, false},
	}
	for _, tc := range cases {
		n, set, warn, err := Window(tc.p, tc.env)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err %v", tc.name, err)
			continue
		}
		if err != nil && !config.IsUsage(err) {
			t.Errorf("%s: want usage error", tc.name)
		}
		if n != tc.want || set != tc.set || (warn != "") != tc.warn {
			t.Errorf("%s: got %d %v %q", tc.name, n, set, warn)
		}
	}
}

func TestWindowEnvVars(t *testing.T) {
	f := setup(t)
	p := f.build(t, "glm", map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "1", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "1"})
	expectEnv(t, p, map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": ""})

	p = f.build(t, "glm", map[string]string{"CC_ZAI_WINDOW": "999999"})
	expectEnv(t, p, map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "950000", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "80"})
	if !hasNotice(p, "above max_window") {
		t.Errorf("no clamp warning: %v", p.Notices)
	}
	p = f.build(t, "codex", nil)
	expectEnv(t, p, map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "250000", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "90"})

	if _, err := f.try("glm", map[string]string{"CC_ZAI_WINDOW": "abc"}); err == nil || !config.IsUsage(err) {
		t.Errorf("bad window: %v", err)
	}
}

// rule 3
func TestOneMBoundary(t *testing.T) {
	f := setup(t)
	p := f.build(t, "at180", nil)
	expectEnv(t, p, map[string]string{"ANTHROPIC_MODEL": "opus", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "m"})
	p = f.build(t, "at180001", nil)
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_MODEL":                "opus",
		"ANTHROPIC_DEFAULT_OPUS_MODEL":   "m[1m]",
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "m[1m]",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":  "m[1m]",
	})
	p = f.build(t, "codex", nil)
	expectEnv(t, p, map[string]string{"ANTHROPIC_DEFAULT_OPUS_MODEL": "gpt-terra[1m]", "ANTHROPIC_DEFAULT_SONNET_MODEL": "gpt-luna[1m]", "ANTHROPIC_MODEL": "sonnet"})
	// ids that already carry [1m] are not doubled
	p = f.build(t, "glm", map[string]string{"CC_ZAI_WINDOW": "500000"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_MODEL": "opus", "ANTHROPIC_DEFAULT_OPUS_MODEL": "zai/glm-5.2[1m]"})
}

// rule 4
func TestPickerLabels(t *testing.T) {
	f := setup(t)
	p := f.build(t, "glm", nil)
	for _, tier := range []string{"OPUS", "SONNET", "HAIKU"} {
		expectEnv(t, p, map[string]string{
			"ANTHROPIC_DEFAULT_" + tier + "_MODEL_NAME":        "GLM 5.2",
			"ANTHROPIC_DEFAULT_" + tier + "_MODEL_DESCRIPTION": "big context",
		})
	}
	p = f.build(t, "codex", nil)
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_DEFAULT_OPUS_MODEL_NAME":          "Terra",
		"ANTHROPIC_DEFAULT_OPUS_MODEL_DESCRIPTION":   "deep",
		"ANTHROPIC_DEFAULT_SONNET_MODEL_NAME":        "Codex",
		"ANTHROPIC_DEFAULT_SONNET_MODEL_DESCRIPTION": "",
	})
	p = f.build(t, "claude-work", map[string]string{"AY_ACCOUNT_LOGIN": "0"})
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_DEFAULT_OPUS_MODEL_NAME":   "Opus 5.5 (Work)",
		"ANTHROPIC_DEFAULT_SONNET_MODEL_NAME": "Sonnet 5.5 (Work)",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL_NAME":  "Haiku 5.5 (Work)",
	})
	p = f.build(t, "claude-team", map[string]string{"AY_ACCOUNT_LOGIN": "0"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_DEFAULT_OPUS_MODEL_NAME": "Opus 5.5 (team)"})
	// a profile without labels drops inherited ones
	p = f.build(t, "at180", map[string]string{"ANTHROPIC_DEFAULT_OPUS_MODEL_NAME": "stale"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_DEFAULT_OPUS_MODEL_NAME": ""})
}

// rule 5
func TestGatewayAndKey(t *testing.T) {
	f := setup(t)
	p := f.build(t, "glm", nil)
	expectEnv(t, p, map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:8317", "ANTHROPIC_AUTH_TOKEN": "sk-main"})
	p = f.build(t, "codex", nil)
	expectEnv(t, p, map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:8319", "ANTHROPIC_AUTH_TOKEN": "sk-main"})
	p = f.build(t, "client-p", nil)
	expectEnv(t, p, map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:8320", "ANTHROPIC_AUTH_TOKEN": "sk-client"})
	p = f.build(t, "envkey-p", map[string]string{"ENV_KEY": "sk-env"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_AUTH_TOKEN": "sk-env"})

	// key rotation is picked up on the next run
	os.WriteFile(filepath.Join(f.dir, "main.yaml"), []byte("api-keys: [sk-rotated]\n"), 0o600)
	p = f.build(t, "glm", nil)
	expectEnv(t, p, map[string]string{"ANTHROPIC_AUTH_TOKEN": "sk-rotated"})

	os.WriteFile(filepath.Join(f.dir, "main.yaml"), []byte("api-keys: []\n"), 0o600)
	if _, err := f.try("glm", nil); err == nil || !strings.Contains(err.Error(), "empty client key") {
		t.Errorf("empty key: %v", err)
	}
	if _, err := f.try("envkey-p", nil); err == nil || !strings.Contains(err.Error(), "$ENV_KEY") {
		t.Errorf("empty env key: %v", err)
	}
}

// rule 6
func TestIsolation(t *testing.T) {
	f := setup(t)
	env := map[string]string{
		"AY_GATEWAY_URL":    "http://127.0.0.1:8320/",
		"AY_GATEWAY_CONFIG": filepath.Join(f.dir, "client.yaml"),
	}
	p := f.build(t, "glm", env)
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_BASE_URL":   "http://127.0.0.1:8317",
		"ANTHROPIC_AUTH_TOKEN": "sk-main",
		"AY_GATEWAY_URL":       "",
		"AY_GATEWAY_CONFIG":    "",
	})
	if !hasNotice(p, "AY_GATEWAY_URL, it points at isolated gateway client") || !hasNotice(p, "AY_GATEWAY_CONFIG, it points at isolated gateway client") {
		t.Errorf("notices %v", p.Notices)
	}

	// overrides that stay off isolated gateways are honored
	other := filepath.Join(f.dir, "other.yaml")
	os.WriteFile(other, []byte("api-keys: [sk-other]\n"), 0o600)
	p = f.build(t, "glm", map[string]string{"AY_GATEWAY_URL": "http://127.0.0.1:7000", "AY_GATEWAY_CONFIG": other})
	expectEnv(t, p, map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:7000", "ANTHROPIC_AUTH_TOKEN": "sk-other"})
	if len(p.Notices) != 0 {
		t.Errorf("unexpected notices %v", p.Notices)
	}

	// an isolated profile never takes another gateway's url or config
	p = f.build(t, "client-p", map[string]string{"AY_GATEWAY_URL": "http://127.0.0.1:8317", "AY_GATEWAY_CONFIG": filepath.Join(f.dir, "main.yaml")})
	expectEnv(t, p, map[string]string{"ANTHROPIC_BASE_URL": "http://127.0.0.1:8320", "ANTHROPIC_AUTH_TOKEN": "sk-client"})
	if !hasNotice(p, "uses isolated gateway client") {
		t.Errorf("notices %v", p.Notices)
	}
}

// rule 7
func TestScrubbing(t *testing.T) {
	f := setup(t)
	env := map[string]string{
		"ANTHROPIC_API_KEY":          "sk-leak",
		"AY_ACCOUNT":                 "work",
		"ANTHROPIC_CUSTOM_HEADERS":   "X-Trace: 1\nx-api-key: sk-old\nX-Other: two",
		"ANTHROPIC_SMALL_FAST_MODEL": "stale",
		"CLAUDE_CODE_OAUTH_TOKEN":    "stale-oauth",
		"AY_LOGIN_UNTIL":             "123",
		"ANTHROPIC_AUTH_TOKEN":       "stale-key",
		"HOME":                       "/home/test",
	}
	p := f.build(t, "glm", env)
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_API_KEY":          "",
		"AY_ACCOUNT":                 "",
		"ANTHROPIC_CUSTOM_HEADERS":   "X-Trace: 1\nX-Other: two",
		"ANTHROPIC_SMALL_FAST_MODEL": "",
		"CLAUDE_CODE_OAUTH_TOKEN":    "",
		"AY_LOGIN_UNTIL":             "",
		"ANTHROPIC_AUTH_TOKEN":       "sk-main",
		"HOME":                       "/home/test",
	})
	// a slot the profile leaves empty never passes through either: codex
	// has no fable model
	p = f.build(t, "codex", map[string]string{
		"ANTHROPIC_DEFAULT_FABLE_MODEL":             "claude-fable-5-2-other",
		"ANTHROPIC_DEFAULT_FABLE_MODEL_NAME":        "Fable (other wrapper)",
		"ANTHROPIC_DEFAULT_FABLE_MODEL_DESCRIPTION": "stale",
		"ANTHROPIC_DEFAULT_FUTURE_MODEL":            "x",
		"ANTHROPIC_DEFAULT_HEADERS_KEEP":            "kept",
	})
	expectEnv(t, p, map[string]string{
		"ANTHROPIC_DEFAULT_FABLE_MODEL":             "",
		"ANTHROPIC_DEFAULT_FABLE_MODEL_NAME":        "",
		"ANTHROPIC_DEFAULT_FABLE_MODEL_DESCRIPTION": "",
		"ANTHROPIC_DEFAULT_FUTURE_MODEL":            "",
		"ANTHROPIC_DEFAULT_HEADERS_KEEP":            "kept",
	})
	p = f.build(t, "glm", map[string]string{"ANTHROPIC_CUSTOM_HEADERS": "X-Api-Key: sk-old"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_CUSTOM_HEADERS": ""})

	p = f.build(t, "free", env)
	expectEnv(t, p, map[string]string{"ANTHROPIC_SMALL_FAST_MODEL": "openrouter/free"})

	// the account comes from the profile, not AY_ACCOUNT
	f.cred(t, "me@example.com", "2030-01-02T11:00:00Z")
	p = f.build(t, "plainp", map[string]string{"AY_ACCOUNT": "work"})
	expectEnv(t, p, map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "", "ANTHROPIC_AUTH_TOKEN": "sk-main"})
}

// rule 8
func TestLoginToken(t *testing.T) {
	f := setup(t)
	f.cred(t, "ME@example.com", "2030-01-02T11:30:00Z")
	p := f.build(t, "claude", map[string]string{"ANTHROPIC_CUSTOM_HEADERS": "X-Trace: 1\nX-Api-Key: sk-old", "ANTHROPIC_AUTH_TOKEN": "x"})
	until := time.Date(2030, 1, 2, 11, 30, 0, 0, time.UTC)
	expectEnv(t, p, map[string]string{
		"CLAUDE_CODE_OAUTH_TOKEN":  "fake-oauth",
		"AY_LOGIN_UNTIL":           "1893583800",
		"ANTHROPIC_CUSTOM_HEADERS": "X-Trace: 1\nX-Api-Key: sk-main",
		"ANTHROPIC_AUTH_TOKEN":     "",
	})
	if want := "work account login, claude.ai features until " + until.Local().Format("15:04"); !hasNotice(p, want) {
		t.Errorf("notices %v, want %q", p.Notices, want)
	}

	fallback := map[string]string{
		"CLAUDE_CODE_OAUTH_TOKEN":  "",
		"AY_LOGIN_UNTIL":           "",
		"ANTHROPIC_AUTH_TOKEN":     "sk-main",
		"ANTHROPIC_CUSTOM_HEADERS": "",
	}

	// disabled
	p = f.build(t, "claude", map[string]string{"AY_ACCOUNT_LOGIN": "0"})
	expectEnv(t, p, fallback)
	if len(p.Notices) != 0 {
		t.Errorf("disabled login printed %v", p.Notices)
	}

	// expired
	f.cred(t, "me@example.com", "2030-01-02T09:00:00Z")
	p = f.build(t, "claude", nil)
	expectEnv(t, p, fallback)
	if !hasNotice(p, "warning: work account login unavailable") || !hasNotice(p, "expired") {
		t.Errorf("notices %v", p.Notices)
	}

	// missing
	os.Remove(filepath.Join(f.dir, "auth", "claude-1.json"))
	p = f.build(t, "claude", nil)
	expectEnv(t, p, fallback)
	if !hasNotice(p, "no credential") {
		t.Errorf("notices %v", p.Notices)
	}

	// a profile without an account just uses the key
	p = f.build(t, "glm", nil)
	expectEnv(t, p, fallback)
}

// rule 9
func TestArgs(t *testing.T) {
	f := setup(t)
	p := f.build(t, "free", nil, "--resume", "abc")
	want := []string{
		"claude",
		"--plugin-dir", filepath.Join(f.dir, "plugin"),
		"--mcp-config", filepath.Join(f.dir, "mcp.json"),
		"--disallowedTools=WebSearch,WebFetch",
		"--append-system-prompt", catalog.Load().Text("openrouter/free") + "\n\nbe brief",
		"--no-chrome",
		"--resume", "abc",
	}
	if !reflect.DeepEqual(p.Argv, want) {
		t.Errorf("argv\n%q\nwant\n%q", p.Argv, want)
	}
	p = f.build(t, "glm", nil, "-p", "hi")
	if want := []string{"claude", "--dangerously-skip-permissions", "--append-system-prompt", catalog.Load().Text("glm"), "-p", "hi"}; !reflect.DeepEqual(p.Argv, want) {
		t.Errorf("argv %q", p.Argv)
	}
	if !hasNotice(f.build(t, "free", nil), "free router") {
		t.Error("no banner")
	}
}

func TestRequireFiles(t *testing.T) {
	f := setup(t)
	os.Remove(filepath.Join(f.dir, "plugin", "hooks.json"))
	if _, err := f.try("free", nil); err == nil || !strings.Contains(err.Error(), "hooks.json") {
		t.Errorf("err %v", err)
	}
}

func TestAliasOf(t *testing.T) {
	f := setup(t)
	p := f.build(t, "old-name", nil)
	if p.Profile != "glm" || p.Notices[0] != "old-name is now glm" {
		t.Errorf("%s %v", p.Profile, p.Notices)
	}
	expectEnv(t, p, map[string]string{"ANTHROPIC_MODEL": "opus", "ANTHROPIC_DEFAULT_OPUS_MODEL": "zai/glm-5.2"})
	if _, err := f.try("nope", nil); err == nil || !config.IsUsage(err) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestFormatRedacts(t *testing.T) {
	f := setup(t)
	f.cred(t, "me@example.com", "2030-01-02T11:30:00Z")
	inherited := map[string]string{"HOME": "/home/test", "ANTHROPIC_API_KEY": "sk-leak"}
	p := f.build(t, "claude", inherited, "it's")
	out := Format(p, inherited)
	for _, secret := range []string{"sk-main", "fake-oauth", "sk-leak"} {
		if strings.Contains(out, secret) {
			t.Errorf("%s leaked:\n%s", secret, out)
		}
	}
	for _, want := range []string{"CLAUDE_CODE_OAUTH_TOKEN='<redacted>'", "'X-Api-Key: <redacted>'", "unset ANTHROPIC_API_KEY", `argv: claude --dangerously-skip-permissions --effort high 'it'\''s'`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "HOME=") {
		t.Errorf("unchanged var printed:\n%s", out)
	}
}

func TestLookPath(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(t.TempDir(), "claude"), []byte(""), 0o644)
	got, err := LookPath("claude", map[string]string{"PATH": "/nonexistent:" + dir})
	if err != nil || got != filepath.Join(dir, "claude") {
		t.Errorf("%q %v", got, err)
	}
	if _, err := LookPath("claude", map[string]string{"PATH": "/nonexistent"}); err == nil {
		t.Error("found claude on empty PATH")
	}
}

func TestPinKey(t *testing.T) {
	f := setup(t)
	os.WriteFile(filepath.Join(f.dir, "main.yaml"), []byte("config-version: 8\naccess:\n  api-keys:\n    - sk-main\n    - sk-pin\n"), 0o600)
	sum := gateway.KeySum("sk-pin")
	f.cfg.Profiles["pinned"] = &config.Profile{Account: "plain", Model: "m", KeySHA256: sum}
	expectEnv(t, f.build(t, "pinned", nil), map[string]string{"ANTHROPIC_AUTH_TOKEN": "sk-pin"})

	// login token profiles send the pin key as X-Api-Key
	f.cred(t, "me@example.com", "2030-01-02T11:00:00Z")
	f.cfg.Profiles["pinned-login"] = &config.Profile{Account: "work", Model: "m", KeySHA256: sum}
	p := f.build(t, "pinned-login", nil)
	if p.Env["ANTHROPIC_CUSTOM_HEADERS"] != "X-Api-Key: sk-pin" {
		t.Errorf("headers %q", p.Env["ANTHROPIC_CUSTOM_HEADERS"])
	}

	f.cfg.Profiles["gone"] = &config.Profile{Account: "plain", Model: "m", KeySHA256: gateway.KeySum("sk-removed")}
	if _, err := f.try("gone", nil); err == nil || !strings.Contains(err.Error(), "run ay login plain") {
		t.Errorf("err %v", err)
	}
}

func TestPinKeyFromEnv(t *testing.T) {
	f := setup(t)
	sum := gateway.KeySum("sk-remote-pin")
	f.cfg.Profiles["remote"] = &config.Profile{Gateway: "envkey", Model: "m", KeySHA256: sum, KeyEnv: "AY_KEY_REMOTE"}
	p := f.build(t, "remote", map[string]string{"AY_KEY_REMOTE": "sk-remote-pin", "ENV_KEY": "sk-gw"})
	expectEnv(t, p, map[string]string{"ANTHROPIC_AUTH_TOKEN": "sk-remote-pin"})
	if _, err := f.try("remote", map[string]string{"AY_KEY_REMOTE": "sk-other"}); err == nil || !strings.Contains(err.Error(), "does not match key_sha256") {
		t.Errorf("err %v", err)
	}
	if _, err := f.try("remote", nil); err == nil || !strings.Contains(err.Error(), "$AY_KEY_REMOTE") {
		t.Errorf("err %v", err)
	}
	f.cfg.Profiles["nofile"] = &config.Profile{Gateway: "envkey", Model: "m", KeySHA256: sum}
	if _, err := f.try("nofile", map[string]string{"ENV_KEY": "sk-gw"}); err == nil || !strings.Contains(err.Error(), "set key_env") {
		t.Errorf("err %v", err)
	}
}
