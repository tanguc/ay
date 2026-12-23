package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
)

// starterCfg is what the installer writes: one gateway, the bare claude
// profile, no accounts
const starterCfg = `# written by the installer
version: 1
shell_prefix: cc-

claude_models:
  opus: claude-opus-5-5
  sonnet: claude-sonnet-5-5
  haiku: claude-haiku-5-5

gateways:
  main:
    url: URL
    config: DIR/gw.yaml
    management_key_file: DIR/main.management-key
    binary: DIR/fake-gateway
    auth_dirs: [DIR/auth]

profiles:
  # bare model ids on the gateway key
  claude:
    gateway: main
    models:
      opus: "{opus}"
      sonnet: "{sonnet}"
      haiku: "{haiku}"
      main: "{opus}"
`

// fakeGateway makes the gateway binary record its args and write file
// (in the auth dir) with body
func (p *pinHarness) fakeGateway(t *testing.T, file, body string) {
	t.Helper()
	script := "#!/bin/sh\necho \"$@\" > \"" + p.dir + "/args\"\ncat > \"" + filepath.Join(p.dir, "auth", file) + "\" <<'EOF'\n" + body + "\nEOF\n"
	if err := os.WriteFile(filepath.Join(p.dir, "fake-gateway"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (p *pinHarness) claudeGateway(t *testing.T, email string) {
	p.fakeGateway(t, "claude-"+email+".json", `{"type":"claude","email":"`+email+`","access_token":"fake-a","refresh_token":"fake-r"}`)
}

// run runs ay with input on stdin, on a terminal or not
func (p *pinHarness) run(t *testing.T, tty bool, input string, args ...string) int {
	t.Helper()
	p.app.stdin = strings.NewReader(input)
	p.app.isTTY = func() bool { return tty }
	p.out.Reset()
	p.errOut.Reset()
	code := p.app.main(args)
	p.syncGateway(t)
	return code
}

func (p *pinHarness) configText(t *testing.T) string {
	data, err := os.ReadFile(filepath.Join(p.dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLoginInteractiveNewClaudeAccount(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, true, "1\n\n", "login"); code != 0 {
		t.Fatalf("exit %d: %s%s", code, p.out.String(), p.errOut.String())
	}
	out := p.out.String()
	for _, want := range []string{
		"Which provider?\n  1) Claude\n  2) ChatGPT / Codex\n  3) GitHub Copilot\n  4) Gemini (Antigravity)\nProvider [1]: ",
		"Signed in as jane@acme.example. Account name [acme]: ",
		"acme: account written to",
		"acme: pin acme set on gateway main",
		"profile claude-acme written",
		"  account    acme (claude, gateway main)\n  signed in  jane@acme.example\n",
		"acme: default profile set to claude-acme",
		"\nrun: ay-acme, or ay (the default)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, bad := range []string{"shell-init", ".zshrc", "shell function", "cc-claude"} {
		if strings.Contains(out, bad) {
			t.Errorf("summary still mentions %q:\n%s", bad, out)
		}
	}
	args, _ := os.ReadFile(filepath.Join(p.dir, "args"))
	if want := "-config " + p.dir + "/gw.yaml -claude-login\n"; string(args) != want {
		t.Errorf("gateway args %q, want %q", args, want)
	}

	text := p.configText(t)
	for _, want := range []string{"# written by the installer", "# bare model ids on the gateway key", "# written by ay login\n", "# written by ay login acme"} {
		if !strings.Contains(text, want) {
			t.Errorf("config lost %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "accounts:") > strings.Index(text, "profiles:") {
		t.Errorf("accounts after profiles:\n%s", text)
	}
	c := p.config(t)
	acct := c.Accounts["acme"]
	if acct == nil || acct.Provider != "claude" || acct.Gateway != "main" || acct.Email != "jane@acme.example" {
		t.Fatalf("account %+v", acct)
	}
	keys := clientKeys(p)
	prof := c.Profiles["claude-acme"]
	if len(keys) != 2 || prof == nil || prof.KeySHA256 != gateway.KeySum(keys[1].(string)) {
		t.Fatalf("keys %d profile %+v", len(keys), prof)
	}
	cred, _ := os.ReadFile(filepath.Join(p.dir, "auth", "claude-jane@acme.example.json"))
	if !strings.Contains(string(cred), "claude-opus-5-5-acme") {
		t.Errorf("aliases not applied:\n%s", cred)
	}

	// the same sign-in again finds the account instead of adding acme-2
	if code := p.run(t, true, "1\n", "login"); code != 0 {
		t.Fatalf("again: exit %d: %s", code, p.errOut.String())
	}
	if !strings.Contains(p.out.String(), "which is account acme") || !strings.Contains(p.out.String(), "pin acme already in place") {
		t.Errorf("again:\n%s", p.out.String())
	}
	if n := len(p.config(t).Accounts); n != 1 {
		t.Errorf("%d accounts", n)
	}
}

func TestLoginTypedNameAndClash(t *testing.T) {
	src := strings.Replace(starterCfg, "\nprofiles:", "\naccounts:\n  acme: {provider: claude, gateway: main, email: boss@acme.example}\n\nprofiles:", 1)
	p := newPinHarness(t, src)
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, true, "claude\nBad Name\nacme\nteam\n", "login"); code != 0 {
		t.Fatalf("exit %d: %s%s", code, p.out.String(), p.errOut.String())
	}
	out := p.out.String()
	for _, want := range []string{
		"Account name [acme-2]: ",
		`account name "Bad Name": use lower-case letters, digits and dashes`,
		"account acme already exists",
		"\nrun: ay-team, or ay (the default)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	c := p.config(t)
	if c.Accounts["team"] == nil || c.Accounts["team"].Email != "jane@acme.example" || c.Profiles["claude-team"] == nil {
		t.Fatalf("accounts %v", c.Accounts)
	}
	if len(p.pins(t)) != 1 {
		t.Errorf("pins %v", p.pins(t))
	}
}

func TestLoginWebmailName(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane.doe@gmail.com")
	if code := p.run(t, false, "", "login", "--provider", "claude"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if !strings.Contains(p.out.String(), "Signed in as jane.doe@gmail.com. Account name: jane\n") || p.config(t).Accounts["jane"] == nil {
		t.Errorf("out:\n%s", p.out.String())
	}
}

func TestLoginWithoutTerminalNeedsProvider(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, false, "1\n", "login"); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(p.errOut.String(), "pass --provider claude|codex|copilot|antigravity") {
		t.Errorf("stderr %q", p.errOut.String())
	}
	if _, err := os.Stat(filepath.Join(p.dir, "args")); err == nil {
		t.Error("the gateway login ran")
	}
}

func TestLoginNonInteractiveFlags(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	// on a terminal, --yes skips the question
	if code := p.run(t, true, "", "login", "--provider=claude", "--name", "ci", "--yes", "--no-browser"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if strings.Contains(p.out.String(), "Account name") || strings.Contains(p.out.String(), "Which provider") {
		t.Errorf("asked:\n%s", p.out.String())
	}
	if !strings.Contains(p.out.String(), "\nrun: ay-ci, or ay (the default)\n") {
		t.Errorf("out:\n%s", p.out.String())
	}
	args, _ := os.ReadFile(filepath.Join(p.dir, "args"))
	if !strings.HasSuffix(string(args), "-claude-login -no-browser\n") {
		t.Errorf("args %q", args)
	}
	if p.config(t).Accounts["ci"] == nil {
		t.Error("account ci missing")
	}
}

func TestLoginUndeclaredNameAsksProvider(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, true, "1\n", "login", "lab"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if strings.Contains(p.out.String(), "Account name") || !strings.Contains(p.out.String(), "\nrun: ay-lab, or ay (the default)\n") {
		t.Errorf("out:\n%s", p.out.String())
	}
	if a := p.config(t).Accounts["lab"]; a == nil || a.Email != "jane@acme.example" {
		t.Errorf("account %+v", a)
	}
	// a bad name stops before the browser
	os.Remove(filepath.Join(p.dir, "args"))
	if code := p.run(t, true, "1\n", "login", "Lab.X"); code != 2 {
		t.Errorf("bad name: exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(p.dir, "args")); err == nil {
		t.Error("the gateway login ran for a bad name")
	}
}

func TestLoginNameOfOtherAccount(t *testing.T) {
	src := strings.Replace(starterCfg, "\nprofiles:", "\naccounts:\n  acme: {provider: claude, gateway: main, email: jane@acme.example}\n\nprofiles:", 1)
	p := newPinHarness(t, src)
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, false, "", "login", "other", "--provider", "claude"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(p.errOut.String(), "is already account acme; run ay login acme") || p.config(t).Accounts["other"] != nil {
		t.Errorf("stderr %q", p.errOut.String())
	}
}

func TestLoginNewCodexAccount(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, "codex-jane@acme.example-pro.json", `{"type":"codex","email":"jane@acme.example","access_token":"fake"}`)
	p.gw.Requests = nil
	if code := p.run(t, true, "2\n\n", "login"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	out := p.out.String()
	for _, want := range []string{"Account name [acme]: ", "acme: logged in", "account    acme (codex, gateway main)", "profile    none"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "run: ay") || len(p.gw.Requests) != 0 {
		t.Errorf("claude setup ran for codex: %v\n%s", p.gw.Requests, out)
	}
	args, _ := os.ReadFile(filepath.Join(p.dir, "args"))
	if !strings.Contains(string(args), "-codex-login") {
		t.Errorf("args %q", args)
	}
	c := p.config(t)
	if a := c.Accounts["acme"]; a == nil || a.Provider != "codex" || a.Email != "jane@acme.example" || c.Profiles["claude-acme"] != nil {
		t.Fatalf("account %+v", a)
	}
}

func TestLoginNewCopilotAccount(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, "copilot-42.json", `{"type":"copilot","username":"Octo_Cat","access_token":"fake"}`)
	if code := p.run(t, false, "", "login", "--provider", "github"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	out := p.out.String()
	for _, want := range []string{"Signed in as Octo_Cat. Account name: octo-cat", "aliases    none yet: list them under accounts.octo-cat.aliases"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if a := p.config(t).Accounts["octo-cat"]; a == nil || a.Provider != "copilot" || a.Email != "" {
		t.Fatalf("account %+v", a)
	}
}

func TestLoginNewOnlyAccountWithoutManagementKey(t *testing.T) {
	p := newPinHarness(t, strings.Replace(starterCfg, "    management_key_file: DIR/main.management-key\n", "", 1))
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, false, "", "login", "--provider", "claude"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if !strings.Contains(p.out.String(), "acme: no pin (gateway main has no management key)") || !strings.Contains(p.out.String(), "\nrun: ay-acme, or ay (the default)\n") {
		t.Errorf("out:\n%s", p.out.String())
	}
	if prof := p.config(t).Profiles["claude-acme"]; prof == nil || prof.KeySHA256 != "" {
		t.Errorf("profile %+v", prof)
	}
}

func TestLoginDeclaredAccountChecksProvider(t *testing.T) {
	p := newPinHarness(t, pinCfg)
	p.claudeGateway(t, "me@example.com")
	if code := p.run(t, false, "", "login", "work", "--provider", "codex"); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if code := p.run(t, false, "", "login", "work"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if !strings.Contains(p.out.String(), "work: logged in") || !strings.Contains(p.out.String(), "\nrun: ay-work, or ay (the default)\n") {
		t.Errorf("out:\n%s", p.out.String())
	}
}

func TestParseLoginArgs(t *testing.T) {
	o, err := parseLoginArgs([]string{"--provider=gemini", "lab", "-y", "--gateway", "edge"})
	if err != nil || o.provider != "antigravity" || o.name != "lab" || !o.yes || o.gateway != "edge" || o.noBrowser {
		t.Errorf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{"a", "b"}, {"--provider", "grok"}, {"--name"}, {"--wat"}, {"a", "--name", "b"}} {
		if _, err := parseLoginArgs(bad); !config.IsUsage(err) {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

func TestLoginSetsDefaultOnlyWhenUnset(t *testing.T) {
	p := newPinHarness(t, pinCfg)
	if code := p.login(t, "work", "me@example.com"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "claude-work" {
		t.Fatalf("default %q", d)
	}
	if !strings.Contains(p.out.String(), "\nrun: ay-work, or ay (the default)\n") {
		t.Errorf("first account:\n%s", p.out.String())
	}

	// a second account leaves the default alone and says how to run it
	if code := p.login(t, "home", "home@example.com"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "claude-work" {
		t.Errorf("default moved to %q", d)
	}
	if !strings.Contains(p.out.String(), "\nrun: ay-home\n") || strings.Contains(p.out.String(), "default profile set") {
		t.Errorf("second account:\n%s", p.out.String())
	}

	// logging in again to the default account still says ay runs it
	if code := p.login(t, "work", "me@example.com"); code != 0 || !strings.Contains(p.out.String(), "\nrun: ay-work, or ay (the default)\n") {
		t.Errorf("relogin exit %d:\n%s", code, p.out.String())
	}

	// plain ay runs the default account, ay home the other one
	if code := p.app.main(nil); code != 0 || p.plan.Profile != "claude-work" {
		t.Errorf("ay: exit %d plan %+v", code, p.plan)
	}
	if code := p.app.main([]string{"home", "-c"}); code != 0 || p.plan.Profile != "claude-home" || p.plan.Argv[len(p.plan.Argv)-1] != "-c" {
		t.Errorf("ay home: exit %d plan %+v", code, p.plan)
	}
}

func TestLoginKeepsAnExistingDefault(t *testing.T) {
	p := newPinHarness(t, strings.Replace(pinCfg, "version: 1\n", "version: 1\ndefault: glm\n", 1))
	if code := p.login(t, "work", "me@example.com"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "glm" {
		t.Errorf("default %q", d)
	}
	if !strings.Contains(p.out.String(), "\nrun: ay-work\n") {
		t.Errorf("out:\n%s", p.out.String())
	}
}

func TestLoginNewAccountWithoutPinSetsDefault(t *testing.T) {
	p := newPinHarness(t, strings.Replace(starterCfg, "    management_key_file: DIR/main.management-key\n", "", 1))
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, false, "", "login", "--provider", "claude"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "claude-acme" || !strings.Contains(p.out.String(), "\nrun: ay-acme, or ay (the default)\n") {
		t.Errorf("default %q:\n%s", d, p.out.String())
	}
}

func TestLoginCodexLeavesDefaultUnset(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, "codex-jane@acme.example-pro.json", `{"type":"codex","email":"jane@acme.example","access_token":"fake"}`)
	if code := p.run(t, false, "", "login", "--provider", "codex"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "" {
		t.Errorf("default %q", d)
	}
}

func TestLogoutClearsDefault(t *testing.T) {
	p := newPinHarness(t, pinCfg)
	p.login(t, "work", "me@example.com")
	p.login(t, "home", "home@example.com")

	// not the default: it stays
	if code := p.app.main([]string{"logout", "home"}); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "claude-work" || strings.Contains(p.out.String(), "default profile cleared") {
		t.Errorf("default %q:\n%s", d, p.out.String())
	}

	p.out.Reset()
	if code := p.app.main([]string{"logout", "work"}); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "" || !strings.Contains(p.out.String(), "work: default profile cleared") {
		t.Errorf("default %q:\n%s", d, p.out.String())
	}
	if strings.Contains(p.configText(t), "default:") {
		t.Errorf("config:\n%s", p.configText(t))
	}
}

func TestLogoutKeepsDefaultOfKeptProfile(t *testing.T) {
	// a profile with keys of its own survives logout, so it can stay the default
	p := newPinHarness(t, pinCfg+"  claude-work: {account: work, account_models: true, label: Work}\n")
	p.login(t, "work", "me@example.com")
	if err := config.SetDefault(filepath.Join(p.dir, "config.yaml"), "/home/test", "claude-work"); err != nil {
		t.Fatal(err)
	}
	if code := p.app.main([]string{"logout", "work"}); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if d := p.config(t).Default; d != "claude-work" {
		t.Errorf("default %q", d)
	}
}

func TestLogoutOfLastAccountThenPlainAyListsProfiles(t *testing.T) {
	p := newPinHarness(t, pinCfg)
	p.login(t, "work", "me@example.com")
	p.app.main([]string{"logout", "work"})
	p.out.Reset()
	p.errOut.Reset()
	if code := p.app.main(nil); code != 2 || !strings.Contains(p.errOut.String(), "no default profile") || !strings.Contains(p.out.String(), "glm") {
		t.Errorf("exit %d out %q err %q", code, p.out.String(), p.errOut.String())
	}
}

func TestLoginRefusesCommandNames(t *testing.T) {
	for _, name := range reserved {
		p := newPinHarness(t, starterCfg)
		p.claudeGateway(t, "jane@acme.example")
		if code := p.run(t, false, "", "login", name, "--provider", "claude"); code != 2 {
			t.Errorf("%s: exit %d", name, code)
		}
		if !strings.Contains(p.errOut.String(), "is an ay command") {
			t.Errorf("%s: stderr %q", name, p.errOut.String())
		}
		if _, err := os.Stat(filepath.Join(p.dir, "args")); err == nil {
			t.Errorf("%s: the gateway login ran", name)
		}
	}
}

func TestLoginTypedCommandNameIsAskedAgain(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	if code := p.run(t, true, "claude\nlist\ndefault\nwork\n", "login"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if n := strings.Count(p.out.String(), `account name "list" is an ay command`) + strings.Count(p.out.String(), `account name "default" is an ay command`); n != 2 {
		t.Errorf("out:\n%s", p.out.String())
	}
	if p.config(t).Accounts["work"] == nil {
		t.Errorf("accounts %v", p.config(t).Accounts)
	}
}

func TestLoginProposalSkipsCommandNames(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@run.example")
	if code := p.run(t, false, "", "login", "--provider", "claude"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if !strings.Contains(p.out.String(), "Account name: run-2\n") || p.config(t).Accounts["run-2"] == nil {
		t.Errorf("out:\n%s", p.out.String())
	}
}
