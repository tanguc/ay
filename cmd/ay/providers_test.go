package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/gateway"
	"github.com/tanguc/ay/internal/testmgmt"
)

var (
	codexFree    = []string{"gpt-6-chat-thinking", "gpt-6-luna", "gpt-5.6-terra", "gpt-5.6-luna", "codex-auto-review"}
	codexPlus    = []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra", "gpt-6-luna", "gpt-5.6-luna"}
	geminiAll    = []string{"claude-opus-5-5-high", "gemini-4-hydrogen-xhigh", "gemini-3.8-flash-tiered", "gemini-3.5-flash-lite"}
	copilotSeat  = []string{"copilot/claude-opus-5.5", "copilot/claude-sonnet-5.5", "copilot/claude-haiku-5.5", "copilot/gpt-6-luna"}
	copilotBuilt = append([]string{"copilot/claude-fable-5", "copilot/grok-4.7"}, copilotSeat...)
)

const (
	codexFile   = "codex-0a1b-jane@acme.example-free.json"
	geminiFile  = "antigravity-jane@acme.example.json"
	copilotFile = "copilot-42.json"
)

// signIn makes the next login write a credential and the gateway list
// models for it
func (p *pinHarness) signIn(t *testing.T, file, body string, models []string) {
	t.Helper()
	p.fakeGateway(t, file, body)
	if p.gw.Models == nil {
		p.gw.Models = map[string][]string{}
	}
	p.gw.Models[file] = models
	p.gw.Builtin = map[string][]string{"copilot": copilotBuilt}
}

// googleClient sets the two variables the gateway's antigravity login needs
func (p *pinHarness) googleClient() {
	p.app.env["AY_ANTIGRAVITY_CLIENT_ID"], p.app.env["AY_ANTIGRAVITY_CLIENT_SECRET"] = "fake-id", "fake-secret"
}

func (p *pinHarness) codex(t *testing.T) {
	p.signIn(t, codexFile, `{"type":"codex","email":"jane@acme.example","access_token":"fake"}`, codexFree)
}

func (p *pinHarness) ok(t *testing.T, tty bool, input string, args ...string) string {
	t.Helper()
	if code := p.run(t, tty, input, args...); code != 0 {
		t.Fatalf("ay %s: exit %d: %s\n%s", strings.Join(args, " "), code, p.errOut.String(), p.out.String())
	}
	return p.out.String()
}

func want(t *testing.T, out string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in:\n%s", s, out)
		}
	}
}

// every provider: the command exists right after login, runs the account's
// own models on a key whose pin matches that credential only
func TestLoginEveryProvider(t *testing.T) {
	for _, tc := range []struct {
		provider, menu, file, body string
		models                     []string
		profile, main, haiku       string
		window                     string
	}{
		{"codex", "2", codexFile, `{"type":"codex","email":"jane@acme.example"}`, codexFree,
			"codex-foo", "gpt-6-luna[1m]", "gpt-5.6-luna[1m]", "250000"},
		{"codex", "2", "codex-9f-jane@acme.example-plus.json", `{"type":"codex","email":"jane@acme.example"}`, codexPlus,
			"codex-foo", "gpt-6.2-sol[1m]", "gpt-5.6-luna[1m]", "250000"},
		{"copilot", "3\n", copilotFile, `{"type":"copilot","username":"Octo_Cat"}`, copilotSeat,
			"copilot-foo", "copilot/claude-sonnet-5.5[1m]", "copilot/claude-haiku-5.5[1m]", "190000"},
		{"antigravity", "4", geminiFile, `{"type":"antigravity","email":"jane@acme.example"}`, geminiAll,
			"gemini-foo", "gemini-4-hydrogen-xhigh[1m]", "gemini-3.5-flash-lite[1m]", "950000"},
	} {
		t.Run(tc.profile+" "+tc.main, func(t *testing.T) {
			p := newPinHarness(t, starterCfg)
			p.googleClient()
			p.signIn(t, tc.file, tc.body, tc.models)
			out := p.ok(t, true, tc.menu+"\nfoo\n", "login")
			cmd := "ay-" + tc.profile
			short := strings.TrimSuffix(cmd, "-foo")
			want(t, out, "command "+cmd+" linked in ", "\nrun: "+cmd+", or ay (the default)\n")
			if _, err := os.Lstat(p.bin(short)); err == nil || p.linkTarget(t, cmd) != "ay" {
				t.Error("links")
			}

			c := p.config(t)
			if a := c.Accounts[tc.profile]; a == nil || a.Provider != tc.provider {
				t.Fatalf("accounts %v", c.Accounts)
			}
			pin, _ := p.pins(t)[tc.profile].(map[string]any)
			if creds, _ := pin["credentials"].([]any); len(creds) != 1 || creds[0] != tc.file {
				t.Errorf("pin %v", pin)
			}
			keys := clientKeys(p)
			pinKey := keys[len(keys)-1].(string)
			if len(keys) != 2 || c.Profiles[tc.profile].KeySHA256 != gateway.KeySum(pinKey) {
				t.Errorf("keys %d profile %+v", len(keys), c.Profiles[tc.profile])
			}

			for _, argv0 := range []string{cmd, short, "ay-foo"} {
				p.plan = nil
				if code := p.app.dispatch(argv0, []string{"-c"}); code != 0 {
					t.Fatalf("%s: exit %d: %s", argv0, code, p.errOut.String())
				}
				env := p.plan.Env
				if p.plan.Profile != tc.profile || env["ANTHROPIC_AUTH_TOKEN"] != pinKey || env["ANTHROPIC_MODEL"] != tc.main ||
					env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != tc.haiku || env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] != tc.window {
					t.Errorf("%s: %s main %s haiku %s window %s", argv0, p.plan.Profile, env["ANTHROPIC_MODEL"], env["ANTHROPIC_DEFAULT_HAIKU_MODEL"], env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"])
				}
				if n := env["ANTHROPIC_DEFAULT_HAIKU_MODEL_NAME"]; !strings.HasSuffix(n, "(foo)") {
					t.Errorf("picker label %q", n)
				}
			}

			// a repeated login keeps the key, the profile and an edited model
			before := p.configText(t)
			out = p.ok(t, false, "", "login", tc.profile)
			want(t, out, "pin "+tc.profile+" already in place", "\nrun: "+cmd)
			if p.configText(t) != before || len(clientKeys(p)) != 2 {
				t.Error("a repeated login changed something")
			}

			p.ok(t, false, "", "logout", "foo")
			if c := p.config(t); c.Profiles[tc.profile] != nil || c.Accounts[tc.profile] == nil || len(p.pins(t)) != 0 || len(clientKeys(p)) != 1 {
				t.Errorf("after logout: profiles %v pins %v", c.Profiles, p.pins(t))
			}
			for _, l := range []string{cmd, short} {
				if _, err := os.Lstat(p.bin(l)); err == nil {
					t.Errorf("%s survived logout", l)
				}
			}
		})
	}
}

func TestSameNameUnderTwoProviders(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	p.ok(t, false, "", "login", "foo", "--provider", "claude")
	p.codex(t)
	out := p.ok(t, false, "", "login", "foo", "--provider", "codex")
	want(t, out, "\nrun: ay-codex-foo\n")
	c := p.config(t)
	if c.Accounts["foo"].Provider != "claude" || c.Accounts["codex-foo"].Provider != "codex" || c.Default != "claude-foo" || len(p.pins(t)) != 2 {
		t.Fatalf("accounts %v default %s pins %v", c.Accounts, c.Default, p.pins(t))
	}

	both := "several accounts are called foo, use one of: "
	for _, args := range [][]string{{"foo"}, {"env", "foo"}, {"default", "foo"}} {
		if code := p.run(t, false, "", args...); code != 2 || !strings.Contains(p.errOut.String(), both+"ay-claude-foo, ay-codex-foo") {
			t.Errorf("%v: exit %d %q", args, code, p.errOut.String())
		}
	}
	for _, args := range [][]string{{"logout", "foo"}, {"fix-aliases", "foo"}, {"login", "foo"}} {
		if code := p.run(t, false, "", args...); code != 2 || !strings.Contains(p.errOut.String(), both+"codex-foo, claude-foo") && !strings.Contains(p.errOut.String(), both+"claude-foo, codex-foo") {
			t.Errorf("%v: exit %d %q", args, code, p.errOut.String())
		}
	}
	for name, profile := range map[string]string{"codex-foo": "codex-foo", "claude-foo": "claude-foo", "codex": "codex-foo", "claude": "claude-foo"} {
		p.ok(t, false, "", name)
		if p.plan.Profile != profile {
			t.Errorf("ay %s ran %s", name, p.plan.Profile)
		}
	}
	p.ok(t, false, "", "fix-aliases", "claude-foo", "codex-foo")
	p.ok(t, false, "", "logout", "claude-foo")
	if c := p.config(t); c.Profiles["claude-foo"] != nil || c.Profiles["codex-foo"] == nil {
		t.Errorf("profiles %v", c.Profiles)
	}
	p.ok(t, false, "", "foo")
}

func TestSecondAccountOfAProvider(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.codex(t)
	want(t, p.ok(t, false, "", "login", "codex"), "Account name: acme\n", "run: ay-codex-acme")
	p.signIn(t, "codex-bob@acme.example-plus.json", `{"type":"codex","email":"bob@acme.example"}`, codexPlus)
	out := p.ok(t, false, "", "login", "--provider", "chatgpt")
	want(t, out, "Account name: acme-2\n", "\nrun: ay-codex-acme-2\n")
	if strings.Contains(out, "command ay-codex linked") {
		t.Errorf("the second account took ay-codex:\n%s", out)
	}
	p.refused(t, 2, "there are several codex accounts, use one of: ay-codex-acme, ay-codex-acme-2", "codex")
	if len(p.pins(t)) != 2 {
		t.Errorf("pins %v", p.pins(t))
	}
	// signing in the first one again under a new name is refused
	p.codex(t)
	if code := p.run(t, false, "", "login", "codex-other"); code != 0 || !strings.Contains(p.out.String(), "This is already ay-codex-acme; its sign-in was renewed.") {
		t.Errorf("exit %d %q", code, p.errOut.String())
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(p.dir, "auth", "codex-bob@acme.example-plus.json"), old, old)
	// the wrong person signing in to a known account is refused
	if code := p.run(t, false, "", "login", "codex-acme-2"); code != 1 || !strings.Contains(p.errOut.String(), "belongs to an account at @acme.example (account codex-acme)") {
		t.Errorf("exit %d %q", code, p.errOut.String())
	}
	// ay codex is the only account again
	p.ok(t, false, "", "logout", "codex-acme")
	p.ok(t, false, "", "codex")
	if p.plan.Profile != "codex-acme-2" {
		t.Errorf("ay codex ran %s", p.plan.Profile)
	}
}

func TestTwoCopilotUsers(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.signIn(t, "copilot-1.json", `{"type":"copilot","username":"amy"}`, copilotSeat)
	p.ok(t, false, "", "login", "--provider", "copilot")
	p.signIn(t, "copilot-2.json", `{"type":"copilot","username":"bob"}`, copilotSeat)
	want(t, p.ok(t, false, "", "login", "--provider", "github"), "run: ay-copilot-bob")
	pins := p.pins(t)
	for name, file := range map[string]string{"copilot-amy": "copilot-1.json", "copilot-bob": "copilot-2.json"} {
		pin, _ := pins[name].(map[string]any)
		if creds, _ := pin["credentials"].([]any); len(creds) != 1 || creds[0] != file {
			t.Errorf("%s: %v", name, pin)
		}
		if u := p.config(t).Accounts[name].User; "copilot-"+u != name {
			t.Errorf("%s: user %q", name, u)
		}
	}
}

func TestNameWithProviderInFront(t *testing.T) {
	for _, tc := range []struct {
		input string
		tty   bool
		args  []string
	}{
		{"2\ncodex-foo\n", true, []string{"login"}},
		{"", false, []string{"login", "codex-foo"}},
		{"", false, []string{"login", "codex-foo", "--provider", "codex"}},
	} {
		p := newPinHarness(t, starterCfg)
		p.codex(t)
		want(t, p.ok(t, tc.tty, tc.input, tc.args...), "\nrun: ay-codex-foo,")
		if p.config(t).Accounts["codex-foo"] == nil {
			t.Errorf("%v: accounts %v", tc.args, p.config(t).Accounts)
		}
	}
	// gemini either way
	p := newPinHarness(t, starterCfg)
	p.googleClient()
	p.signIn(t, geminiFile, `{"type":"antigravity","email":"jane@acme.example"}`, geminiAll)
	want(t, p.ok(t, false, "", "login", "antigravity-foo"), "\nrun: ay-gemini-foo,")
	p.ok(t, false, "", "antigravity-foo")
}

// personal is the gateway's default scope, no pin may have that name
func TestClaudeAccountCalledPersonal(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	want(t, p.ok(t, false, "", "login", "personal", "--provider", "claude"), "\nrun: ay-claude-personal,")
	if p.pins(t)["claude-personal"] == nil || p.config(t).Accounts["claude-personal"] == nil {
		t.Errorf("pins %v", p.pins(t))
	}
	p.ok(t, false, "", "personal")
	p.ok(t, false, "", "logout", "personal")
}

func TestHandWrittenProfileWins(t *testing.T) {
	p := newPinHarness(t, starterCfg+"  codex: {model: my-model}\n  codex-foo: {model: my-foo}\n")
	p.codex(t)
	if code := p.run(t, false, "", "login", "codex-foo"); code != 2 || !strings.Contains(p.errOut.String(), "profile codex-foo already exists") {
		t.Errorf("exit %d %q", code, p.errOut.String())
	}
	out := p.ok(t, false, "", "login", "codex-bar")
	want(t, out, "run: ay-codex-bar")
	if strings.Contains(out, "command ay-codex linked") {
		t.Errorf("took ay-codex:\n%s", out)
	}
	p.ok(t, false, "", "codex")
	if p.plan.Env["ANTHROPIC_MODEL"] != "my-model" {
		t.Errorf("ay codex ran %s", p.plan.Profile)
	}
}

// an account an older version declared, with a hand-written profile where
// ay login would write one
func TestLoginLeavesOwnProfileAlone(t *testing.T) {
	src := strings.Replace(starterCfg, "\nprofiles:", "\naccounts:\n  foo: {provider: codex, gateway: main}\n\nprofiles:", 1) + "  codex-foo: {model: my-foo}\n"
	p := newPinHarness(t, src)
	p.codex(t)
	want(t, p.ok(t, false, "", "login", "foo"), "profile codex-foo is yours and not for this account", "command    none yet")
	if len(p.pins(t)) != 0 || p.config(t).Profiles["codex-foo"].Model != "my-foo" {
		t.Errorf("pins %v", p.pins(t))
	}
}

func TestLoginNoKnownModels(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.signIn(t, codexFile, `{"type":"codex","email":"jane@acme.example"}`, []string{"gpt-image-9", "codex-auto-review"})
	out := p.ok(t, false, "", "login", "codex-foo")
	want(t, out, "none for Claude Code, it lists gpt-image-9, codex-auto-review", "  codex-foo:\n    account: codex-foo\n", "then run ay login codex-foo again", "command    none yet")
	c := p.config(t)
	if c.Accounts["codex-foo"] == nil || c.Profiles["codex-foo"] != nil || len(p.pins(t)) != 0 || strings.Contains(out, "\nrun:") {
		t.Errorf("profiles %v pins %v", c.Profiles, p.pins(t))
	}
	if code := p.run(t, false, "", "codex-foo"); code != 2 || !strings.Contains(p.errOut.String(), "account codex-foo has no profile; run ay login codex-foo") {
		t.Errorf("exit %d %q", code, p.errOut.String())
	}

	// the profile the message asks for, then login again
	f, _ := os.OpenFile(filepath.Join(p.dir, "config.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("  codex-foo:\n    account: codex-foo\n    models: {opus: gpt-9-nova, sonnet: gpt-9-nova, haiku: gpt-9-old}\n    window: 100000\n")
	f.Close()
	p.gw.Models[codexFile] = []string{"gpt-9-nova"}
	want(t, p.ok(t, false, "", "login", "codex-foo"), "profile codex-foo now uses the pin key", "the account does not list gpt-9-old; choose others with ay models codex-foo", "\nrun: ay-codex-foo")
	p.ok(t, false, "", "codex-foo")
	if p.plan.Env["ANTHROPIC_MODEL"] != "gpt-9-nova" {
		t.Errorf("model %s", p.plan.Env["ANTHROPIC_MODEL"])
	}
}

// before it asked GitHub the gateway lists every copilot model it knows:
// that is not what the account has
func TestCopilotWaitsForTheAccountsOwnList(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.signIn(t, copilotFile, `{"type":"copilot","username":"amy"}`, copilotBuilt)
	asked := 0
	p.gw.BeforeModels = func(s *testmgmt.Server) {
		if asked++; asked == 3 {
			s.Models[copilotFile] = []string{"copilot/claude-haiku-4.5", "copilot/gpt-6-luna"}
		}
	}
	p.gw.Limits = map[string]int{"copilot/gpt-6-luna": 128000}
	p.ok(t, false, "", "login", "--provider", "copilot")
	prof := p.config(t).Profiles["copilot-amy"]
	if m := prof.Models; m.Opus != "copilot/gpt-6-luna" || m.Main != "copilot/gpt-6-luna" || m.Haiku != "copilot/claude-haiku-4.5" || prof.Window != 121600 {
		t.Errorf("profile %+v models %+v", prof, m)
	}

	// it never came: no profile rather than a guess
	p = newPinHarness(t, starterCfg)
	p.signIn(t, copilotFile, `{"type":"copilot","username":"amy"}`, copilotBuilt)
	want(t, p.ok(t, false, "", "login", "--provider", "copilot"), "gateway main lists none for it yet")
	if p.config(t).Profiles["copilot-amy"] != nil {
		t.Error("a profile was written from the built-in list")
	}
}

func TestLoginCodexWithoutManagementKey(t *testing.T) {
	p := newPinHarness(t, strings.Replace(starterCfg, "    management_key_file: DIR/main.management-key\n", "", 1))
	p.codex(t)
	p.gw.Listed = append([]string{"claude-opus-5-5"}, codexFree...)
	want(t, p.ok(t, false, "", "login", "codex-foo"), "codex-foo: no pin (gateway main has no management key); the only codex account", "\nrun: ay-codex-foo")
	if prof := p.config(t).Profiles["codex-foo"]; prof.KeySHA256 != "" || prof.Models.Opus != "gpt-6-luna" {
		t.Errorf("profile %+v", prof)
	}
}

// the ay-<name> commands older versions made become ay-claude-<name> with
// the next login, of any provider
func TestLoginReplacesOldCommands(t *testing.T) {
	p := newPinHarness(t, pinCfg)
	p.login(t, "work", "me@example.com")
	p.login(t, "home", "home@example.com")
	for _, n := range []string{"work", "home"} {
		os.Remove(p.bin("ay-claude-" + n))
		os.Symlink("ay", p.bin("ay-"+n))
	}
	os.Remove(p.bin("ay-home"))
	os.WriteFile(p.bin("ay-home"), []byte("mine"), 0o755)
	p.codex(t)
	want(t, p.ok(t, false, "", "login", "codex-foo"), "command ay-work is now ay-claude-work")
	if _, err := os.Lstat(p.bin("ay-work")); err == nil || p.linkTarget(t, "ay-claude-work") != "ay" {
		t.Error("ay-work not replaced")
	}
	if data, _ := os.ReadFile(p.bin("ay-home")); string(data) != "mine" {
		t.Error("touched a file that is not ours")
	}
}

const twoClaude = "profiles:\n  claude: {gateway: main, models: {opus: \"{opus}\", sonnet: \"{sonnet}\", haiku: \"{haiku}\", main: \"{opus}\"}}\n"

func (p *pinHarness) has(name string) bool { _, err := os.Lstat(p.bin(name)); return err == nil }

// once there is an account, every command names one or says all
func TestNoCommandWithoutAnAccountName(t *testing.T) {
	p := newPinHarness(t, strings.Replace(pinCfg, "profiles:\n", twoClaude, 1))
	old := func() { os.Remove(p.bin("ay-claude")); os.Symlink("ay", p.bin("ay-claude")) }
	old() // from the installer
	p.login(t, "work", "me@example.com")
	if p.has("ay-claude") {
		t.Errorf("one account, and ay-claude is there:\n%s", p.out.String())
	}
	want(t, p.out.String(), "command ay-claude is now ay-claude-work")
	for _, args := range [][]string{{"claude"}, {"run", "claude"}} {
		if p.ok(t, false, "", args...); p.plan.Profile != "claude-work" {
			t.Errorf("%v ran %s", args, p.plan.Profile)
		}
	}

	if p.has("ay-claude-all") {
		t.Error("ay-claude-all with one account")
	}
	p.refused(t, 2, "unknown profile", "claude-all")

	p.login(t, "home", "home@example.com")
	want(t, p.out.String(), "command ay-claude-all linked in", ", it uses all Claude accounts\n")
	// an older ay made ay-claude with the second account
	os.Remove(p.bin("ay-claude-all"))
	old()
	want(t, p.ok(t, false, "", "links"), "created ay-claude-all -> ay (all Claude accounts)\n", "removed ay-claude (now ay-claude-all)\n")
	if p.has("ay-claude") || !p.has("ay-claude-all") || !p.has("ay-claude-home") || !p.has("ay-claude-work") {
		t.Errorf("two accounts:\n%s", p.out.String())
	}
	old()
	p.out.Reset()
	p.app.main([]string{"doctor"})
	want(t, p.out.String(), "ok   all Claude accounts: ay-claude-all uses work, home\n", "note links: ay-claude is now ay-claude-all\n")

	// ay claude picks none for the user
	const list = "there are several claude accounts, use one of: ay-claude-work, ay-claude-home, ay-claude-all (uses them all)\n"
	for _, args := range [][]string{{"claude"}, {"run", "claude"}, {"env", "claude"}, {"default", "claude"}} {
		p.plan = nil
		if p.refused(t, 2, list, args...); p.plan != nil {
			t.Errorf("%v ran %s", args, p.plan.Profile)
		}
	}

	// ay-claude did use them all, so it still does, and is renamed
	p.errOut.Reset()
	p.plan = nil
	if code := p.app.dispatch(p.bin("ay-claude"), []string{"-c"}); code != 0 || p.plan.Profile != "claude" || p.has("ay-claude") {
		t.Errorf("ay-claude: exit %d, there: %v", code, p.has("ay-claude"))
	}
	want(t, p.errOut.String(), "ay-claude is now ay-claude-all\n")

	all := func(what string) {
		t.Helper()
		e := p.plan.Env
		if p.plan.Profile != "claude" || e["ANTHROPIC_AUTH_TOKEN"] != "sk-default" {
			t.Errorf("%s ran %s with the key %s", what, p.plan.Profile, e["ANTHROPIC_AUTH_TOKEN"])
		}
		if e["AY_LABEL"] != "all Claude accounts" || e["ANTHROPIC_DEFAULT_OPUS_MODEL_NAME"] != "Opus 5.5 (all Claude accounts)" {
			t.Errorf("%s: label %q, model %q", what, e["AY_LABEL"], e["ANTHROPIC_DEFAULT_OPUS_MODEL_NAME"])
		}
		if !strings.Contains(strings.Join(p.plan.Argv, " "), "--effort high") || p.plan.Argv[len(p.plan.Argv)-1] != "-c" {
			t.Errorf("%s: %q", what, p.plan.Argv)
		}
	}
	for _, args := range [][]string{{"claude-all", "-c"}, {"run", "claude-all", "-c"}} {
		p.plan = nil
		p.ok(t, false, "", args...)
		all(strings.Join(args, " "))
	}
	p.plan = nil
	if code := p.app.dispatch(p.bin("ay-claude-all"), []string{"-c"}); code != 0 {
		t.Fatalf("ay-claude-all: exit %d %s", code, p.errOut.String())
	}
	all("ay-claude-all")

	want(t, p.ok(t, false, "", "shell-init"), "claude-all() { ay run claude-all \"$@\"; }\n")
	if out := p.out.String(); strings.Contains(out, "claude()") {
		t.Errorf("%s", out)
	}

	// plain ay has its default until the user makes it all of them
	p.ok(t, false, "")
	if p.plan.Profile != "claude-work" {
		t.Errorf("ran %s", p.plan.Profile)
	}
	want(t, p.ok(t, false, "", "default", "claude-all"), "default profile: claude-all\n")
	want(t, p.ok(t, false, "", "default"), "claude-all\n")
	want(t, strings.Join(strings.Fields(p.ok(t, false, "", "list")), " "), "claude-all (default) ay-claude-all all Claude accounts ")
	if p.ok(t, false, ""); p.plan.Profile != "claude" {
		t.Errorf("ran %s", p.plan.Profile)
	}

	want(t, p.ok(t, false, "", "logout", "home"), "command ay-claude-all removed")
	if p.has("ay-claude") || p.has("ay-claude-all") {
		t.Errorf("back to one account:\n%s", p.out.String())
	}
}

// an account called all has the name, and all accounts together none
func TestAccountCalledAllKeepsItsCommand(t *testing.T) {
	p := newPinHarness(t, strings.Replace(pinCfg, "profiles:\n", "  all: {provider: claude, gateway: main, email: all@example.com}\n"+twoClaude, 1))
	p.login(t, "work", "me@example.com")
	p.login(t, "home", "home@example.com")
	p.login(t, "all", "all@example.com")
	const note = "all Claude accounts have no common command: ay-claude-all belongs to your profile claude-all"
	want(t, p.out.String(), "all: "+note)
	want(t, p.ok(t, false, "", "links"), "note "+note)
	p.ok(t, false, "", "claude-all")
	if p.plan.Profile != "claude-all" || !p.has("ay-claude-all") {
		t.Errorf("ran %s", p.plan.Profile)
	}
	p.refused(t, 2, "use one of: ay-claude-work, ay-claude-home, ay-claude-all\n", "claude")
	p.out.Reset()
	p.app.main([]string{"doctor"})
	want(t, p.out.String(), "note links: "+note)
	// signed out, the account is still in the config
	p.ok(t, false, "", "logout", "all")
	want(t, p.ok(t, false, "", "links"), "belongs to your account all")
	p.refused(t, 2, "account all has no profile; run ay login claude-all", "claude-all")
}

func TestOwnClaudeProfileKeepsItsCommand(t *testing.T) {
	p := newPinHarness(t, strings.Replace(pinCfg, "profiles:\n", "profiles:\n  claude: {model: my-model}\n", 1))
	p.login(t, "work", "me@example.com")
	p.login(t, "home", "home@example.com")
	p.ok(t, false, "", "links")
	p.ok(t, false, "", "claude")
	if !p.has("ay-claude") || p.plan.Env["ANTHROPIC_MODEL"] != "my-model" {
		t.Errorf("ay-claude there: %v, ran %s", p.has("ay-claude"), p.plan.Profile)
	}
}

// whoever updates ay by hand gets the new names with the next start
func TestStartReplacesOldCommands(t *testing.T) {
	p := newPinHarness(t, strings.Replace(pinCfg, "profiles:\n", "profiles:\n  claude: {gateway: main, models: {opus: \"{opus}\", sonnet: \"{sonnet}\", haiku: \"{haiku}\", main: \"{opus}\"}}\n", 1))
	p.login(t, "work", "me@example.com")
	os.Remove(p.bin("ay-claude-work"))
	for _, n := range []string{"ay-work", "ay-claude"} {
		os.Symlink("ay", p.bin(n))
	}
	p.errOut.Reset()
	if code := p.app.dispatch(p.bin("ay-claude"), nil); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if p.plan.Profile != "claude-work" {
		t.Errorf("ay-claude ran %s", p.plan.Profile)
	}
	want(t, p.errOut.String(), "ay-claude is now ay-claude-work\n", "ay-work is now ay-claude-work\n")
	for _, n := range []string{"ay-work", "ay-claude"} {
		if _, err := os.Lstat(p.bin(n)); err == nil {
			t.Errorf("%s is still there", n)
		}
	}
	if p.linkTarget(t, "ay-claude-work") != "ay" {
		t.Error("no ay-claude-work")
	}
	p.errOut.Reset()
	p.app.dispatch(p.bin("ay-claude-work"), nil)
	if strings.Contains(p.errOut.String(), "is now") {
		t.Errorf("said it twice: %s", p.errOut.String())
	}
}

func TestListAndDoctorWithAllProviders(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.codex(t)
	p.ok(t, false, "", "login", "codex-foo")
	p.googleClient()
	p.signIn(t, geminiFile, `{"type":"antigravity","email":"jane@acme.example"}`, geminiAll)
	p.ok(t, false, "", "login", "gemini-foo")
	want(t, p.ok(t, false, "", "list"), "codex-foo (default)  ay-codex-foo", "ay-gemini-foo")
	p.gw.Listed = []string{"gpt-6-luna"}
	want(t, p.ok(t, false, "", "links"), "0 created", "2 unchanged")
	out := p.ok(t, false, "", "doctor")
	want(t, out, "ok   profile codex-foo: pin codex-foo matches account codex-foo", "ok   profile gemini-foo: pin gemini-foo matches account gemini-foo", "ok   commands in ")
}

func TestGeminiNeedsAGoogleClient(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.signIn(t, geminiFile, `{"type":"antigravity","email":"jane@acme.example"}`, geminiAll)
	msg := "signing in to Gemini needs your own Google OAuth client: set "
	refused := func(input, missing string, args ...string) {
		t.Helper()
		if code := p.run(t, input != "", input, args...); code != 2 || p.errOut.String() != "ay: "+msg+missing+"\n" {
			t.Errorf("%v: exit %d %q", args, code, p.errOut.String())
		}
		if _, err := os.Stat(filepath.Join(p.dir, "args")); err == nil {
			t.Fatal("the gateway login ran")
		}
	}
	both := "AY_ANTIGRAVITY_CLIENT_ID and AY_ANTIGRAVITY_CLIENT_SECRET"
	refused("", both, "login", "--provider", "gemini")
	refused("", both, "login", "--provider", "antigravity")
	refused("", both, "login", "gemini-foo")
	refused("gemini\n", both, "login")
	if strings.Contains(p.out.String(), "Gemini") {
		t.Errorf("menu offers Gemini:\n%s", p.out.String())
	}
	p.app.env["AY_ANTIGRAVITY_CLIENT_ID"] = "fake-id"
	refused("", "AY_ANTIGRAVITY_CLIENT_SECRET", "login", "--provider", "gemini")
	p.googleClient()
	want(t, p.ok(t, true, "4\nfoo\n", "login"), "  4) Gemini (Antigravity)\n", "run: ay-gemini-foo")

	// a config that has such an account goes on without them
	delete(p.app.env, "AY_ANTIGRAVITY_CLIENT_ID")
	delete(p.app.env, "AY_ANTIGRAVITY_CLIENT_SECRET")
	want(t, p.ok(t, false, "", "login", "gemini-foo"), "run: ay-gemini-foo")
	want(t, p.ok(t, true, "4\n", "login"), "  4) Gemini (Antigravity)\n", "This is already ay-gemini-foo; its sign-in was renewed.")
}
