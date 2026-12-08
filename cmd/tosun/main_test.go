package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanguc/tosun/internal/launch"
)

const cfg = `
version: 1
shell_prefix: cc-
claude_models: {opus: claude-opus-5-5, sonnet: claude-sonnet-5-5, haiku: claude-haiku-5-5}
gateways:
  main: {url: "http://127.0.0.1:1", config: DIR/gw.yaml, auth_dirs: [DIR]}
accounts:
  work: {provider: claude, gateway: main, email: me@example.com, priority: 3}
  cx: {provider: codex, gateway: main}
profiles:
  glm: {model: zai/glm-5.2, window: 200000, label: GLM}
  work: {account: work, account_models: true}
  old-name: {alias_of: glm}
`

type harness struct {
	dir    string
	app    *app
	out    strings.Builder
	errOut strings.Builder
	plan   *launch.Plan
}

func newHarness(t *testing.T, src string) *harness {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(strings.ReplaceAll(src, "DIR", dir)), 0o600)
	os.WriteFile(filepath.Join(dir, "gw.yaml"), []byte("api-keys: [sk-test]\n"), 0o600)
	h := &harness{dir: dir}
	h.app = &app{
		env:    map[string]string{"TOSUN_CONFIG": path, "PATH": "/nonexistent"},
		home:   "/home/test",
		stdout: &h.out,
		stderr: &h.errOut,
		now:    time.Now,
		exec: func(p *launch.Plan) error {
			h.plan = p
			return nil
		},
	}
	return h
}

func TestShellInit(t *testing.T) {
	for _, shell := range []string{"zsh", "bash"} {
		h := newHarness(t, cfg)
		if code := h.app.main([]string{"shell-init", shell}); code != 0 {
			t.Fatalf("%s: exit %d: %s", shell, code, h.errOut.String())
		}
		want := "# tosun shell-init " + shell + ": eval \"$(tosun shell-init " + shell + ")\"\n" +
			"cc-glm() { tosun run glm \"$@\"; }\n" +
			"cc-old-name() { tosun run old-name \"$@\"; }\n" +
			"cc-work() { tosun run work \"$@\"; }\n"
		if h.out.String() != want {
			t.Errorf("%s:\n%s\nwant:\n%s", shell, h.out.String(), want)
		}
	}
	h := newHarness(t, cfg)
	if code := h.app.main([]string{"shell-init", "fish"}); code != 2 {
		t.Errorf("fish: exit %d", code)
	}
}

func TestRunAliasOf(t *testing.T) {
	h := newHarness(t, cfg)
	if code := h.app.main([]string{"run", "old-name", "-p", "hi"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	if !strings.Contains(h.errOut.String(), "old-name is now glm") {
		t.Errorf("stderr %q", h.errOut.String())
	}
	if h.plan.Profile != "glm" || h.plan.Env["ANTHROPIC_MODEL"] != "zai/glm-5.2[1m]" {
		t.Errorf("plan %s %v", h.plan.Profile, h.plan.Env["ANTHROPIC_MODEL"])
	}
	if got := strings.Join(h.plan.Argv, " "); got != "claude --dangerously-skip-permissions -p hi" {
		t.Errorf("argv %q", got)
	}
}

func TestExitCodes(t *testing.T) {
	cases := []struct {
		src  string
		args []string
		code int
	}{
		{cfg, []string{}, 2},
		{cfg, []string{"bogus"}, 2},
		{cfg, []string{"run"}, 2},
		{cfg, []string{"run", "nope"}, 2},
		{cfg + "extra: 1\n", []string{"list"}, 2},
		{cfg, []string{"list"}, 0},
		{cfg, []string{"version"}, 0},
		{strings.Replace(cfg, "config: DIR/gw.yaml", "config: DIR/missing.yaml", 1), []string{"run", "glm"}, 1},
	}
	for _, tc := range cases {
		h := newHarness(t, tc.src)
		if code := h.app.main(tc.args); code != tc.code {
			t.Errorf("%v: exit %d, want %d (%s)", tc.args, code, tc.code, h.errOut.String())
		}
	}
}

func TestEnvRedacts(t *testing.T) {
	h := newHarness(t, cfg)
	if code := h.app.main([]string{"env", "glm"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	out := h.out.String()
	if strings.Contains(out, "sk-test") || !strings.Contains(out, "ANTHROPIC_AUTH_TOKEN='<redacted>'") {
		t.Errorf("env output:\n%s", out)
	}
}

func TestList(t *testing.T) {
	h := newHarness(t, cfg)
	h.app.main([]string{"list"})
	out := h.out.String()
	for _, want := range []string{"cc-glm", "zai/glm-5.2[1m]", "200000", "cc-old-name", "-> glm", "claude-opus-5-5-work"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestFixAliasesCommand(t *testing.T) {
	h := newHarness(t, cfg)
	cred := filepath.Join(h.dir, "claude-a.json")
	os.WriteFile(cred, []byte(`{"email":"me@example.com","refresh_token":"fake"}`), 0o600)
	if code := h.app.main([]string{"fix-aliases"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	if !strings.Contains(h.out.String(), "work: updated") || !strings.Contains(h.out.String(), "cx: skipped") {
		t.Errorf("out %q", h.out.String())
	}
	data, _ := os.ReadFile(cred)
	if !strings.Contains(string(data), `"priority": 3`) {
		t.Errorf("credential:\n%s", data)
	}
	if code := h.app.main([]string{"fix-aliases", "nope"}); code != 2 {
		t.Errorf("unknown account exit %d", code)
	}
}
