// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// what a business account lists, with some that Copilot then refuses
var copilotAll = []string{
	"copilot/claude-fable-5.2", "copilot/claude-haiku-5.5", "copilot/claude-opus-5", "copilot/claude-opus-5.5", "copilot/claude-sonnet-5.5",
	"copilot/gemini-4-argon", "copilot/gemini-4-carbon", "copilot/gemini-4-hydrogen", "copilot/gemini-4-neon",
	"copilot/gpt-5.3-codex", "copilot/gpt-6-luna", "copilot/gpt-6-sol", "copilot/gpt-6.1-terra", "copilot/gpt-6.2-astra", "copilot/gpt-6.2-sol",
	"copilot/grok-4.6", "copilot/grok-4.7", "copilot/text-embedding-3-small",
}

// newMixed is signed in to a Copilot account called amy with all of these
func newMixed(t *testing.T) *pinHarness {
	t.Helper()
	p := newPinHarness(t, starterCfg)
	p.app.home = filepath.Join(p.dir, "home")
	p.signIn(t, copilotFile, amy, copilotAll)
	p.gw.Names = map[string]string{"copilot/gemini-4-carbon": "Gemini 4 Carbon (Copilot)", "copilot/gemini-4-neon": "Gemini 4 Neon", "copilot/gemini-4-hydrogen": "Gemini 4 Hydrogen", "copilot/grok-4.7": "Grok 4.7"}
	p.ok(t, false, "", "login", "--provider", "copilot")
	p.syncGateway(t)
	return p
}

// commands are the ay-* links there are
func (p *pinHarness) commands(t *testing.T) string {
	t.Helper()
	var out []string
	files, _ := os.ReadDir(filepath.Join(p.dir, "bin"))
	for _, f := range files {
		if n, ok := strings.CutPrefix(f.Name(), "ay-"); ok {
			out = append(out, n)
		}
	}
	return strings.Join(out, " ")
}

func (p *pinHarness) hasCommands(t *testing.T, want string) {
	t.Helper()
	if got := p.commands(t); got != want {
		t.Errorf("commands %q, want %q", got, want)
	}
}

func (p *pinHarness) env(t *testing.T, command string) map[string]string {
	t.Helper()
	p.plan = nil
	if code := p.app.dispatch(command, nil); code != 0 {
		t.Fatalf("%s: exit %d: %s", command, code, p.errOut.String())
	}
	return p.plan.Env
}

const mixedCommands = "copilot-amy copilot-amy-claude copilot-amy-gemini copilot-amy-gpt"

func TestLoginMakesFamilyCommands(t *testing.T) {
	p := newMixed(t)
	out := p.out.String()
	want(t, out, "command ay-copilot-amy-gpt linked in ", "\nrun: ay-copilot-amy, or ay (the default)\n", "\nA command per family of its models:\n",
		"  ay-copilot-amy-gemini  Gemini 4 Carbon, Gemini 4 Neon, Gemini 4 Hydrogen\n", "  ay-copilot-amy-gpt     GPT-6.2 Astra, GPT-6.2 Sol, GPT-6.1 Terra, GPT-6 Luna\n", "type: ay models copilot-amy-claude")
	if strings.Contains(out, "grok") {
		t.Errorf("two models make no command:\n%s", out)
	}
	p.hasCommands(t, mixedCommands)

	// one key, one pin, and nothing but the account's own profile in config.yaml
	c := p.config(t)
	if len(p.pins(t)) != 1 || len(clientKeys(p)) != 2 || len(c.Profiles) != 2 || strings.Contains(p.configText(t), "families") {
		t.Errorf("%d pins, %d keys, profiles %v", len(p.pins(t)), len(clientKeys(p)), c.ProfileNames())
	}
	own := p.env(t, "ay-copilot-amy")
	if own["ANTHROPIC_DEFAULT_FABLE_MODEL"] != "" || own["ANTHROPIC_MODEL"] != "copilot/claude-sonnet-5.5[1m]" {
		t.Errorf("the account's own command changed: %v", own)
	}
	e := p.env(t, "ay-copilot-amy-gemini")
	for k, v := range map[string]string{
		"ANTHROPIC_AUTH_TOKEN": own["ANTHROPIC_AUTH_TOKEN"], "AY_PROFILE": "copilot-amy-gemini", "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "190000",
		"ANTHROPIC_MODEL": "copilot/gemini-4-neon[1m]", "ANTHROPIC_DEFAULT_OPUS_MODEL": "copilot/gemini-4-carbon[1m]", "ANTHROPIC_DEFAULT_OPUS_MODEL_NAME": "Gemini 4 Carbon (amy)",
		"ANTHROPIC_DEFAULT_FABLE_MODEL": "copilot/gemini-4-carbon[1m]", "ANTHROPIC_DEFAULT_FABLE_MODEL_DESCRIPTION": "the same model again, Claude Code always has this row",
	} {
		if e[k] != v {
			t.Errorf("%s is %q, want %q", k, e[k], v)
		}
	}
	for _, name := range []string{"copilot-amy-gpt", "amy-gpt"} {
		if p.ok(t, false, "", name); p.plan.Env["AY_PROFILE"] != "copilot-amy-gpt" {
			t.Errorf("ay %s starts %s", name, p.plan.Env["AY_PROFILE"])
		}
	}
	want(t, p.ok(t, false, "", "list"), "copilot-amy (default)  ay-copilot-amy ", "copilot-amy-gemini     ay-copilot-amy-gemini  -      copilot/gemini-4-neon[1m]")
	want(t, p.ok(t, false, "", "shell-init", "zsh"), "cc-copilot-amy-gpt() { ay run copilot-amy-gpt \"$@\"; }")

	p.app.env["AY_PROFILE"] = "copilot-amy-gpt"
	want(t, p.ok(t, false, "", "statusline", "--segment"), "Copilot amy GPT\n")
	delete(p.app.env, "AY_PROFILE")

	p.gw.Listed = copilotAll
	p.ok(t, false, "", "doctor")
	want(t, p.out.String(), "ok   profile copilot-amy: pin copilot-amy matches account copilot-amy", "ok   profile copilot-amy-gpt: the gateway offers its models", "ok   commands in ")
	if n := strings.Count(p.out.String(), "key found"); n != 1 {
		t.Errorf("the one key is checked %d times:\n%s", n, p.out.String())
	}
	want(t, p.ok(t, false, "", "links"), "4 unchanged")
}

func TestOneFamilyMakesNoCommand(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.codex(t)
	p.ok(t, false, "", "login", "--provider", "codex")
	p.signIn(t, copilotFile, amy, copilotSeat) // one GPT next to Claude
	p.ok(t, false, "", "login", "--provider", "copilot")
	p.hasCommands(t, "codex-acme copilot-amy")
	if p.read(t, "families.yaml") != "" || strings.Contains(p.ok(t, false, "", "models", "amy"), "family") {
		t.Error("families for an account of one maker")
	}
	want(t, p.ok(t, false, "", "models", "copilot-amy-gpt"), "ay-copilot-amy-gpt (no command: ay makes one from 3 models on; for fewer, add a family of your own to config.yaml)\n")
	want(t, p.ok(t, false, "", "models", "copilot-amy-claude"), "ay-copilot-amy-claude (no command: ")
	p.hasCommands(t, "codex-acme copilot-amy")
	// the user can have it anyway
	p.edit(t, "profiles:\n", "families:\n  - {name: GPT, match: [\"gpt-*\"]}\nprofiles:\n")
	want(t, p.ok(t, false, "", "models", "copilot-amy-gpt"), "ay-copilot-amy-gpt (no command: ay login copilot-amy makes it)\n")
	p.hasCommands(t, "codex-acme copilot-amy")
	p.ok(t, false, "", "login", "copilot-amy")
	p.hasCommands(t, "codex-acme copilot-amy copilot-amy-gpt")
}

// an update brings no command, nor does a look, a sign-in does
func TestFamiliesOfAnOlderAccount(t *testing.T) {
	p := newMixed(t)
	for _, n := range []string{"claude", "gemini", "gpt"} {
		os.Remove(p.bin("ay-copilot-amy-" + n))
	}
	os.Remove(filepath.Join(p.dir, "families.yaml"))
	for _, args := range [][]string{{"links"}, {"list"}, {"copilot-amy"}, {"fix-aliases"}} {
		p.ok(t, false, "", args...)
	}
	p.refused(t, 1, "does not hand out keys to computers", "sync")
	p.app.cache = t.TempDir()
	p.app.backgroundSync(context.Background())
	p.hasCommands(t, "copilot-amy")
	want(t, p.ok(t, false, "", "models", "amy"), "It has models of several makers: Claude, Gemini, GPT. For a command per family, sign in again: ay login copilot-amy\n")
	p.hasCommands(t, "copilot-amy")
	p.refused(t, 2, "no models of the family qwen, only of: claude, gemini, gpt, grok", "models", "amy-qwen", "--name", "x")

	// what somebody chooses for one before counts then
	want(t, p.ok(t, false, "", "models", "amy-gpt"), "ay-copilot-amy-gpt (no command: ay login copilot-amy makes it)\n")
	p.ok(t, false, "", "models", "amy-gpt", "--name", "gpt6")
	p.refused(t, 1, "does not hand out keys to computers", "sync")
	p.app.now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	p.app.backgroundSync(context.Background())
	p.app.now = time.Now
	p.hasCommands(t, "copilot-amy")
	before := p.configText(t)
	p.ok(t, false, "", "login", "copilot-amy")
	p.hasCommands(t, "copilot-amy copilot-amy-claude copilot-amy-gemini gpt6")
	if p.configText(t) != before {
		t.Errorf("config changed:\n%s", p.configText(t))
	}
}

// whatever comes later leaves the user's changes alone, and new models come into
// what they did not touch
func TestFamilyChangesStay(t *testing.T) {
	p := newMixed(t)
	out := p.ok(t, false, "", "models", "amy-gpt", "--opus", "gpt-6-sol", "--extra", "gpt-5.3-codex", "--main", "opus", "--name", "ay-gpt6")
	want(t, out, "command ay-copilot-amy-gpt removed", "command ay-gpt6 linked", "Strong (opus)       GPT-6 Sol (copilot/gpt-6-sol, your choice)", "Starts on           GPT-6 Sol",
		"Extra               GPT-5.3 Codex", "More GPT models: copilot/gpt-6.2-sol\nTo start one: ay-gpt6 --model copilot/gpt-6.2-sol", "Saved.")
	p.hasCommands(t, "copilot-amy copilot-amy-claude copilot-amy-gemini gpt6")
	cfg := p.configText(t)
	want(t, cfg, "    families:\n      gpt:\n        models:\n          extra: copilot/gpt-5.3-codex\n          main: opus\n          opus: copilot/gpt-6-sol\n        name: gpt6\n")

	e := p.env(t, "ay-gpt6")
	if e["ANTHROPIC_MODEL"] != "copilot/gpt-6-sol[1m]" || e["ANTHROPIC_CUSTOM_MODEL_OPTION"] != "copilot/gpt-5.3-codex[1m]" || e["ANTHROPIC_CUSTOM_MODEL_OPTION_NAME"] != "GPT-5.3 Codex (amy)" {
		t.Errorf("env %v", e)
	}
	// a session that starts another one does not hand its extra row on
	p.app.env["AY_EXTRA_MODEL"], p.app.env["ANTHROPIC_CUSTOM_MODEL_OPTION"] = "1", "copilot/gpt-5.3-codex"
	if e := p.env(t, "ay-copilot-amy-claude"); e["ANTHROPIC_CUSTOM_MODEL_OPTION"] != "" || e["AY_EXTRA_MODEL"] != "" {
		t.Errorf("extra %q", e["ANTHROPIC_CUSTOM_MODEL_OPTION"])
	}
	delete(p.app.env, "AY_EXTRA_MODEL")
	if e := p.env(t, "ay-copilot-amy-claude"); e["ANTHROPIC_CUSTOM_MODEL_OPTION"] == "" {
		t.Error("the user's own extra row is gone")
	}
	delete(p.app.env, "ANTHROPIC_CUSTOM_MODEL_OPTION")

	p.gw.Models[copilotFile] = append([]string{"copilot/gpt-7-sol", "copilot/gpt-7-terra", "copilot/claude-opus-6", "copilot/gemini-5-carbon"}, copilotAll...)
	want(t, p.ok(t, false, "", "sync"), "account copilot-amy: looked at its models", "changed  ay-copilot-amy-claude: Opus 6, Sonnet 5.5, Haiku 5.5", "changed  ay-gpt6: GPT-6.2 Astra, GPT-6 Sol, GPT-7 Terra, GPT-6 Luna")
	want(t, p.ok(t, false, "", "sync"), "nothing has changed")
	p.ok(t, false, "", "login", "copilot-amy")
	p.ok(t, false, "", "links")
	p.hasCommands(t, "copilot-amy copilot-amy-claude copilot-amy-gemini gpt6")
	if p.configText(t) != cfg {
		t.Errorf("config changed:\n%s", p.configText(t))
	}
	if m := p.config(t).Profiles["copilot-amy"].Models; m.Opus != "copilot/claude-opus-5.5" {
		t.Errorf("the account's own models moved: %+v", m)
	}

	// and back
	p.ok(t, false, "", "models", "gpt6", "--opus", "default", "--main", "sonnet", "--extra", "none", "--name", "copilot-amy-gpt")
	p.hasCommands(t, mixedCommands)
	if strings.Contains(p.configText(t), "families") {
		t.Errorf("left in the config:\n%s", p.configText(t))
	}
	want(t, p.ok(t, false, "", "models", "amy-gpt", "--name", "copilot-amy-gpt"), "Nothing was changed.")
	if e := p.env(t, "ay-copilot-amy-gpt"); e["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "copilot/gpt-7-sol[1m]" {
		t.Errorf("opus is %s", e["ANTHROPIC_DEFAULT_OPUS_MODEL"])
	}
}

// what somebody writes by hand counts at once, comments and all
func TestFamiliesByHand(t *testing.T) {
	p := newMixed(t)
	p.edit(t, "    user: amy\n", "    user: amy\n    families:\n      # luna is enough\n      GPT: {models: {opus: gpt-6-luna, sonnet: copilot/gpt-6-luna}}\n      claude: {name: opus} # short\n")
	p.edit(t, "profiles:\n", "families:\n  - {name: Small, match: [\"*-haiku-*\", \"*-luna\"]}\nprofiles:\n")
	if e := p.env(t, "ay-copilot-amy-gpt"); e["ANTHROPIC_MODEL"] != "copilot/gpt-6-luna[1m]" || e["ANTHROPIC_DEFAULT_FABLE_MODEL"] != "copilot/gpt-6.2-astra[1m]" {
		t.Errorf("env %v", e)
	}
	cfg := p.configText(t)
	p.ok(t, false, "", "sync") // a family of one's own needs the list
	p.ok(t, false, "", "links")
	p.hasCommands(t, "copilot-amy copilot-amy-gemini copilot-amy-gpt copilot-amy-small opus")
	if e := p.env(t, "ay-copilot-amy-small"); e["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "copilot/gpt-6-luna[1m]" || e["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "copilot/claude-haiku-5.5[1m]" {
		t.Errorf("env %v", e)
	}
	p.ok(t, false, "", "login", "copilot-amy")
	if p.configText(t) != cfg {
		t.Errorf("config changed:\n%s", p.configText(t))
	}
	p.ok(t, false, "", "models", "amy-gpt", "--haiku", "gpt-6-sol")
	want(t, p.configText(t), "      # luna is enough\n      GPT:", "      claude: {name: opus} # short\n")
	// without its definition it goes at the next look, also one that ay knows by itself
	p.edit(t, "  - {name: Small, match: [\"*-haiku-*\", \"*-luna\"]}\n", "  - {name: Grok, match: [\"grok-*\"]}\n")
	want(t, p.ok(t, false, "", "sync"), "gone     ay-copilot-amy-small", "new      ay-copilot-amy-grok: ")
	p.hasCommands(t, "copilot-amy copilot-amy-gemini copilot-amy-gpt copilot-amy-grok opus")
	p.edit(t, "families:\n  - {name: Grok, match: [\"grok-*\"]}\n", "")
	want(t, p.ok(t, false, "", "sync"), "gone     ay-copilot-amy-grok")
	p.hasCommands(t, "copilot-amy copilot-amy-gemini copilot-amy-gpt opus")
	want(t, p.ok(t, false, "", "sync"), "nothing has changed")
	p.edit(t, "claude: {name: opus}", "claud: {name: opus}")
	p.run(t, false, "", "doctor")
	want(t, p.out.String(), "note accounts.copilot-amy.families.claud: copilot-amy has no models of such a family, only of: claude, gemini, gpt, grok")
	p.edit(t, "claud: {name: opus}", "claude: [no]")
	p.refused(t, 2, "config:", "list")
}

func TestFamilyNamesInUse(t *testing.T) {
	p := newPinHarness(t, starterCfg+"  copilot-amy-gpt: {gateway: main, model: mine}\n")
	p.app.home = filepath.Join(p.dir, "home")
	os.MkdirAll(p.bin("ay-copilot-amy-gemini"), 0o755) // somebody's own
	p.signIn(t, copilotFile, amy, copilotAll)
	out := p.ok(t, false, "", "login", "--provider", "copilot")
	want(t, out, "note: copilot-amy: no command for its GPT models: there is a profile copilot-amy-gpt already. To give it another name, type: ay models copilot-amy-gpt --name <name>",
		"no ay-copilot-amy-gemini command: ", "is a directory", "ay-copilot-amy-gpt         no command: there is a profile copilot-amy-gpt already")
	if e := p.env(t, "ay-copilot-amy-gpt"); e["ANTHROPIC_MODEL"] != "mine" {
		t.Errorf("the profile runs %s", e["ANTHROPIC_MODEL"])
	}
	if st, err := os.Lstat(p.bin("ay-copilot-amy-gemini")); err != nil || !st.IsDir() {
		t.Error("somebody's own file is gone")
	}
	before := p.configText(t)
	for name, why := range map[string]string{
		"copilot-amy": "there is a profile copilot-amy already", "amy": "ay amy starts ay-copilot-amy already", "models": "ay models is a command of ay",
		"copilot": "all accounts of that provider", "a/b": "cannot be a command", "copilot-amy-claude": "the Claude models of copilot-amy have the name", "copilot-amy-gemini": "",
	} {
		if why != "" {
			p.refused(t, 2, why, "models", "copilot-amy-gpt", "--name", name)
		}
	}
	if p.configText(t) != before {
		t.Error("a refused name was written")
	}
	// it has no command of its own to start a model with
	if out := p.ok(t, false, "", "models", "copilot-amy-gpt"); strings.Contains(out, "To start one") {
		t.Errorf("starts somebody else's profile:\n%s", out)
	}
	// and the file of that name is not ay's
	want(t, p.ok(t, false, "", "models", "copilot-amy"), "  ay run copilot-amy-gemini  ")
	want(t, p.ok(t, false, "", "models", "copilot-amy-gemini"), "To start one: ay run copilot-amy-gemini --model ")
	p.ok(t, false, "", "models", "copilot-amy-gpt", "--name", "amy-gpts")
	if e := p.env(t, "ay-amy-gpts"); e["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "copilot/gpt-6.2-sol[1m]" {
		t.Errorf("env %v", e)
	}

	// a new account does not take the name of a family command
	p.signIn(t, "copilot-7.json", `{"type":"copilot","username":"amy-claude"}`, copilotSeat)
	want(t, p.ok(t, false, "", "login", "--provider", "copilot"), "Account name: amy-claude-2")
	p.refused(t, 2, "ay-copilot-amy-claude starts the Claude models of copilot-amy already", "login", "--provider", "copilot", "--name", "amy-claude")
}

func TestLogoutTakesTheFamilies(t *testing.T) {
	p := newMixed(t)
	p.ok(t, false, "", "models", "amy-gpt", "--name", "gpt6")
	p.ok(t, false, "", "default", "gpt6")
	if p.config(t).Default != "copilot-amy" { // an older ay would not know it
		t.Errorf("default %s", p.config(t).Default)
	}
	if p.ok(t, false, ""); p.plan.Env["AY_PROFILE"] != "gpt6" {
		t.Errorf("plain ay starts %s", p.plan.Env["AY_PROFILE"])
	}
	// the default follows another name
	want(t, p.ok(t, false, "", "models", "gpt6", "--name", "gpt-6"), "default profile: gpt-6\n")
	out := p.ok(t, false, "", "logout", "amy")
	want(t, out, "command ay-gpt-6 removed", "command ay-copilot-amy-claude removed", "command ay-copilot-amy removed", "no default profile now")
	p.hasCommands(t, "")
	if strings.Contains(p.read(t, "families.yaml"), "copilot") {
		t.Errorf("still known:\n%s", p.read(t, "families.yaml"))
	}
	p.gw.Listed = copilotAll
	p.run(t, false, "", "doctor")
	if s := p.out.String(); strings.Contains(s, "gpt-6 ") || strings.Contains(s, "stale") {
		t.Errorf("doctor:\n%s", s)
	}
	// the next sign-in has the name again
	p.ok(t, false, "", "login", "copilot-amy")
	p.hasCommands(t, "copilot-amy copilot-amy-claude copilot-amy-gemini gpt-6")
}

// a profile with keys of the user's own outlives a logout, its families do not
func TestLogoutOfAKeptProfile(t *testing.T) {
	p := newMixed(t)
	p.edit(t, "    window: 190000", "    window: 190000\n    label: Acme")
	if e := p.env(t, "ay-copilot-amy-gpt"); e["ANTHROPIC_DEFAULT_OPUS_MODEL_NAME"] != "GPT-6.2 Sol (Acme)" {
		t.Errorf("name %s", e["ANTHROPIC_DEFAULT_OPUS_MODEL_NAME"])
	}
	want(t, p.ok(t, false, "", "logout", "amy"), "kept it without its pin key")
	p.hasCommands(t, "copilot-amy")
}

// a renewed key reaches the families without a change of theirs
func TestFamiliesFollowTheKey(t *testing.T) {
	p := newMixed(t)
	old := p.env(t, "ay-copilot-amy-gpt")["ANTHROPIC_AUTH_TOKEN"]
	if code := p.run(t, false, "", "key", "renew", "copilot-amy", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if strings.Contains(p.errOut.String(), "copilot-amy-gpt") {
		t.Errorf("a family is no profile of its own:\n%s", p.errOut.String())
	}
	p.syncGateway(t)
	if now := p.env(t, "ay-copilot-amy-gpt")["ANTHROPIC_AUTH_TOKEN"]; now == old || now != p.env(t, "ay-copilot-amy")["ANTHROPIC_AUTH_TOKEN"] {
		t.Error("the family starts with another key")
	}
}

// no answer, an empty list, a refused and a lost model
func TestFamiliesWithoutAList(t *testing.T) {
	p := newMixed(t)
	p.ok(t, false, "", "models", "amy-gemini", "--opus", "gemini-4-argon")
	file := p.read(t, "families.yaml")
	p.gw.Models[copilotFile] = nil
	p.refused(t, 1, "the models of copilot-amy: the gateway lists no models for it now; its commands stay as they are", "sync")
	want(t, p.ok(t, false, "", "login", "copilot-amy"), "its commands per model family stay as they are: ")
	key := filepath.Join(p.dir, "main.management-key")
	os.Rename(key, key+".away")
	p.refused(t, 1, "its commands stay as they are", "sync")
	want(t, p.ok(t, false, "", "models", "amy-gpt"), "The gateway did not say what this account has now (management key: ", "Strong (opus)       GPT-6.2 Sol")
	p.ok(t, false, "", "models", "amy-gpt", "--name", "x") // needs no list
	p.ok(t, false, "", "models", "x", "--name", "copilot-amy-gpt")
	os.Rename(key+".away", key)
	p.hasCommands(t, mixedCommands)
	if p.read(t, "families.yaml") != file {
		t.Errorf("families.yaml changed:\n%s", p.read(t, "families.yaml"))
	}

	// somebody asked for a model and Copilot turned it down
	p.gw.Models[copilotFile] = append([]string{"copilot/gpt-7-sol"}, copilotAll...)
	p.gw.Refusals = map[string][]string{copilotFile: {"copilot/gpt-7-sol", "claude-opus-5.5"}}
	want(t, p.ok(t, false, "", "sync"), "changed  ay-copilot-amy-claude: Opus 5, Sonnet 5.5")
	out := p.ok(t, false, "", "models", "amy-gpt")
	want(t, out, "Strong (opus)       GPT-6.2 Sol", "Refused by the provider when somebody used them: copilot/gpt-7-sol, copilot/claude-opus-5.5", "Copilot lists models that it can refuse")
	if strings.Contains(out, "More GPT models: copilot/gpt-7-sol") {
		t.Errorf("offers a refused model:\n%s", out)
	}
	p.gw.Refusals = nil // the gateway forgets it after some hours, ay does not
	want(t, p.ok(t, false, "", "sync"), "nothing has changed")
	p.ok(t, false, "", "login", "copilot-amy") // a new sign-in tries again
	if e := p.env(t, "ay-copilot-amy-gpt"); e["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "copilot/gpt-7-sol[1m]" {
		t.Errorf("opus is %s", e["ANTHROPIC_DEFAULT_OPUS_MODEL"])
	}

	// one ay chose is a note, one the user chose a failure, and stays
	p.gw.Listed = copilotAll
	p.gw.Models[copilotFile] = slices.DeleteFunc(slices.Clone(copilotAll), func(id string) bool { return id == "copilot/gemini-4-argon" })
	p.refused(t, 1, "doctor found 1 problem(s)", "doctor")
	want(t, p.out.String(), "FAIL profile copilot-amy-gemini: the account does not list copilot/gemini-4-argon; choose others with ay models copilot-amy-gemini",
		"note profile copilot-amy-gpt: the account does not list copilot/gpt-7-sol any more; ay sync chooses again")
	p.ok(t, false, "", "sync")
	if e := p.env(t, "ay-copilot-amy-gemini"); e["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "copilot/gemini-4-argon[1m]" {
		t.Errorf("a choice of the user is gone: %s", e["ANTHROPIC_DEFAULT_OPUS_MODEL"])
	}
	want(t, p.ok(t, false, "", "models", "amy-gemini"), "(copilot/gemini-4-argon, your choice, not in this account)")
	p.ok(t, false, "", "models", "amy-gemini", "--haiku", "gemini-4-neon")
	want(t, p.configText(t), "opus: copilot/gemini-4-argon", "haiku: copilot/gemini-4-neon")
	p.refused(t, 2, `has no model "gpt-9" for --opus, use one of: default, copilot/gpt-6.2-`, "models", "amy-gpt", "--opus", "gpt-9")

	// a family with nothing left has no command
	p.gw.Models[copilotFile] = slices.DeleteFunc(slices.Clone(copilotAll), func(id string) bool { return strings.Contains(id, "gpt") })
	want(t, p.ok(t, false, "", "sync"), "gone     ay-copilot-amy-gpt")
	p.hasCommands(t, "copilot-amy copilot-amy-claude copilot-amy-gemini")
}

// 0.25.0 could switch them off, in the config and with flags
func TestFamiliesSwitchedOffBefore(t *testing.T) {
	for old, cmds := range map[string]string{
		"families: false": mixedCommands,
		"families: off":   mixedCommands,
		"families: {gpt: false, gemini: {enabled: false, name: gem}}": "copilot-amy copilot-amy-claude copilot-amy-gpt gem",
	} {
		p := newMixed(t)
		p.edit(t, "    user: amy\n", "    user: amy\n    "+old+"\n")
		p.ok(t, false, "", "copilot-amy")
		p.ok(t, false, "", "login", "copilot-amy")
		p.ok(t, false, "", "links")
		p.hasCommands(t, cmds)
		p.ok(t, false, "", "models", "amy-gpt", "--name", "gpt6")
		if s := p.configText(t); strings.Contains(s, "false") || strings.Contains(s, "off") || !strings.Contains(s, "gpt6") {
			t.Errorf("%s: config:\n%s", old, s)
		}
	}
	p := newMixed(t)
	for _, flag := range []string{"--families=on", "--families=off", "--on", "--off"} {
		p.refused(t, 2, "unknown flag "+flag, "models", "copilot-amy", flag)
		p.refused(t, 2, "unknown flag "+flag, "models", "copilot-amy-gpt", flag)
	}
	p.refused(t, 2, "are for the command of a family", "models", "amy", "--name", "x")
}

// new models come by themselves too, once a day at most
func TestFamiliesInTheBackground(t *testing.T) {
	p := newMixed(t)
	p.app.cache = t.TempDir()
	now, started := time.Now(), 0
	p.app.now = func() time.Time { return now }
	p.app.syncer, p.app.syncWait = func() { started++ }, time.Second
	p.app.backgroundSync(context.Background()) // the gateway gives no keys, and is not asked again for a day
	p.ok(t, false, "", "copilot-amy")
	if started != 0 {
		t.Error("looks right after a sign-in")
	}
	now = now.Add(23 * time.Hour)
	p.ok(t, false, "", "copilot-amy")
	if started != 0 {
		t.Error("looks again on the same day")
	}
	now = now.Add(2 * time.Hour)
	p.ok(t, false, "", "copilot-amy")
	if started != 1 {
		t.Errorf("started %d looks", started)
	}
	p.gw.Models[copilotFile] = nil
	p.app.backgroundSync(context.Background()) // no list, and no second try soon
	p.gw.Models[copilotFile] = append([]string{"copilot/claude-opus-6"}, copilotAll...)
	p.app.backgroundSync(context.Background())
	opus := func() string { return p.env(t, "ay-copilot-amy-claude")["ANTHROPIC_DEFAULT_OPUS_MODEL"] }
	if got := opus(); got != "copilot/claude-opus-5.5[1m]" {
		t.Errorf("opus %s", got)
	}
	now = now.Add(2 * time.Hour)
	p.app.backgroundSync(context.Background())
	if got := opus(); got != "copilot/claude-opus-6[1m]" {
		t.Errorf("opus %s", got)
	}
}

func TestFamilyScreens(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	p.gw.Models = map[string][]string{"copilot-1.json": copilotAll}
	p.gw.Builtin = map[string][]string{"copilot": copilotBuilt}
	s := p.terminal(t, nil, "login", "--provider", "copilot", "--host", "github.com")
	s.see("ABCD-1234")
	p.signedIn(t)
	s.see("Command: ay-copilot-foobar")
	s.keys(kEnter)
	s.see("Which models should ay-copilot-foobar use?")
	s.keys(kEnter)
	s.see("Families      Claude, Gemini, GPT")
	s.see("Add another account?")
	s.keys("n")
	out := s.end(0)
	wantLines(t, out, "Open a new terminal and type one of:", "  ay-copilot-foobar", "  ay-copilot-foobar-claude", "  ay-copilot-foobar-gemini", "  ay-copilot-foobar-gpt")
	want(t, strings.Join(strings.Fields(out), " "), "ay-copilot-foobar has models of several makers, so each family has a command too. To change or rename one: ay models copilot-foobar")
	t.Logf("a sign-in ends with:\n%s", out)
	p.syncGateway(t)

	s = p.terminal(t, nil, "models")
	s.see("Which command do you want to change?")
	s.see("ay-copilot-foobar-gpt ")
	if strings.Contains(s.screen(), "grok") {
		t.Errorf("a family without a command:\n%s", s.screen())
	}
	t.Logf("ay models:\n%s", s.screen())
	s.keys(kDown, kDown, kDown, kEnter)
	s.see("What do you want to do with ay-copilot-foobar-gpt?")
	t.Logf("a family:\n%s", s.screen())
	s.keys(kEnter)
	s.see("Which models should ay-copilot-foobar-gpt use?")
	s.see("Strong (opus)      Default (GPT-6.2 Sol)")
	t.Logf("its models:\n%s", s.screen())
	s.keys(kDown, kDown, kEnter)
	s.see("Strong (opus): hard problems")
	s.keys(kDown, kDown, kDown, kEnter)
	s.see("> Strong (opus)      GPT-6.1 Terra")
	s.keys(kDown, kDown, kDown, kDown, kDown, kEnter)
	wantLines(t, s.end(0), "Strong (opus)       GPT-6.1 Terra (copilot/gpt-6.1-terra, your choice)")
	want(t, p.configText(t), "    families:\n      gpt:\n        models:\n          opus: copilot/gpt-6.1-terra\n")

	s = p.terminal(t, nil, "models", "copilot-foobar-gpt")
	s.see("What do you want to do with")
	s.keys(kDown, kEnter)
	s.see("What should ay-copilot-foobar-gpt be called?")
	s.keys("\x15", "copilot")
	s.see("all accounts of that provider")
	s.keys(kEnter, "-gpt")
	s.see("Command: ay-copilot-gpt")
	t.Logf("a name:\n%s", s.screen())
	s.keys(kEnter)
	want(t, s.end(0), "command ay-copilot-gpt linked", "Saved.")
	s = p.terminal(t, nil, "models", "copilot-gpt")
	s.see("What do you want to do with")
	s.keys(kEsc)
	wantLines(t, s.end(0), "Nothing was changed.")
	// one without a command has nothing to choose
	s = p.terminal(t, nil, "models", "copilot-foobar-grok")
	want(t, s.end(0), "ay-copilot-foobar-grok (no command: ")

	// the account's own row is the screen from before
	s = p.terminal(t, nil, "models", "copilot-foobar")
	s.see("Which command")
	s.keys(kEnter)
	s.see("Which models should ay-copilot-foobar use?")
	s.keys(kEsc)
	wantLines(t, s.end(0), "The models stay as they were.")
}

// what ay models shows is what the commands start
func TestAShownFamilyIsTheOneThatStarts(t *testing.T) {
	p := newMixed(t)
	p.gw.Models[copilotFile] = append([]string{"copilot/gpt-7-sol"}, copilotAll...)
	want(t, p.ok(t, false, "", "models", "amy"), "ay-copilot-amy-gpt     GPT-6.2 Astra, GPT-7 Sol,")
	if e := p.env(t, "ay-copilot-amy-gpt"); e["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "copilot/gpt-7-sol[1m]" {
		t.Errorf("opus is %s", e["ANTHROPIC_DEFAULT_OPUS_MODEL"])
	}
}

// the short name that ay knows a family by can be its command
func TestShortFamilyNames(t *testing.T) {
	p := newMixed(t)
	p.ok(t, false, "", "models", "copilot-amy-gpt", "--name", "amy-gpt")
	p.hasCommands(t, "amy-gpt copilot-amy copilot-amy-claude copilot-amy-gemini")
	// a profile of the user's own with such a name is none
	p.edit(t, "profiles:\n", "profiles:\n  amy-claude: {gateway: main, model: mine}\n")
	p.refused(t, 2, "unknown account", "models", "amy-claude", "--name", "x")
	p.edit(t, "  amy-claude: {gateway: main, model: mine}\n", "")

	// two accounts called amy: ay does not guess
	p.googleClient()
	p.signIn(t, geminiFile, `{"type":"antigravity","email":"jane@acme.example"}`, []string{"gemini-4-hydrogen-xhigh", "gemini-3.8-flash-tiered", "gemini-3.5-flash-lite", "claude-opus-5-5-high", "claude-sonnet-5-5-high", "claude-haiku-5-5"})
	p.ok(t, false, "", "login", "--provider", "gemini", "--name", "amy")
	p.refused(t, 2, "unknown account", "models", "amy-claude", "--name", "x")
	p.ok(t, false, "", "models", "gemini-amy-claude", "--name", "opus")
	p.hasCommands(t, "amy-gpt copilot-amy copilot-amy-claude copilot-amy-gemini gemini-amy gemini-amy-gemini opus")

	// two families of one name: the one with the command
	p.edit(t, "    user: amy\n    families:\n      gpt:\n        name: amy-gpt\n", "    user: amy\n    families: {gemini: {name: both}}\n")
	p.edit(t, "      claude:\n        name: opus\n", "      gemini: {name: both}\n")
	want(t, p.ok(t, false, "", "models", "both"), "(copilot/gemini-4-carbon)")
}

// a family that lists nothing for a while has its name and command again after
func TestFamilyComesBack(t *testing.T) {
	p := newMixed(t)
	p.ok(t, false, "", "models", "amy-gpt", "--name", "gpt6")
	p.gw.Models[copilotFile] = slices.DeleteFunc(slices.Clone(copilotAll), func(id string) bool { return strings.Contains(id, "gpt") })
	p.ok(t, false, "", "default", "gpt6")
	want(t, p.ok(t, false, "", "sync"), "gone     ay-gpt6")
	want(t, p.ok(t, false, "", "sync"), "nothing has changed")
	if p.ok(t, false, ""); p.plan.Env["AY_PROFILE"] != "copilot-amy" {
		t.Errorf("plain ay starts %s", p.plan.Env["AY_PROFILE"])
	}
	want(t, p.errOut.String(), "note: no models for gpt6: the account lists none of them now. This is ay-copilot-amy")
	p.refused(t, 1, "ay-copilot-amy starts without them", "gpt6")
	p.gw.Models[copilotFile] = copilotAll
	want(t, p.ok(t, false, "", "sync"), "back     ay-gpt6: GPT-6.2 Astra")
	p.hasCommands(t, "copilot-amy copilot-amy-claude copilot-amy-gemini gpt6")
	if p.ok(t, false, ""); p.plan.Env["AY_PROFILE"] != "gpt6" {
		t.Errorf("plain ay starts %s", p.plan.Env["AY_PROFILE"])
	}
}

// a look that began before a sign-in
func TestAnOldLookTakesNoCommand(t *testing.T) {
	p := newMixed(t)
	os.Remove(filepath.Join(p.dir, "families.yaml"))
	p.ok(t, false, "", "links")
	c, _ := p.app.loadOwn()
	m, err := p.app.lookFamilies(c, "copilot-amy", false)
	if err != nil {
		t.Fatal(err)
	}
	p.ok(t, false, "", "login", "copilot-amy")
	if err := p.app.takeFamilies(context.Background(), "copilot-amy", m); err != nil {
		t.Fatal(err)
	}
	p.hasCommands(t, mixedCommands)

	// a change on a screen that was open while somebody signed out
	if c, err = p.app.loadOwn(); err != nil {
		t.Fatal(err)
	}
	p.ok(t, false, "", "logout", "amy")
	f := familyIn(c.FamiliesOf("copilot-amy"), "gpt")
	if err := p.app.saveFamily(c, f, map[string]string{"name": "x"}); err == nil || !strings.Contains(err.Error(), "run the command again") {
		t.Errorf("saved: %v", err)
	}
	p.hasCommands(t, "")
}

// a families.yaml that ay cannot read costs the models, not the session
func TestBrokenFamiliesFile(t *testing.T) {
	p := newMixed(t)
	p.ok(t, false, "", "models", "amy-gpt", "--name", "gpt6")
	for _, name := range []string{"copilot-amy-gemini", "gpt6"} {
		p.ok(t, false, "", "default", name)
		file := filepath.Join(p.dir, "families.yaml")
		good := p.read(t, "families.yaml")
		os.WriteFile(file, []byte(strings.SplitAfter(good, "\n")[0]+"accounts: ["), 0o600)
		if p.ok(t, false, ""); p.plan.Env["AY_PROFILE"] != "copilot-amy" {
			t.Errorf("plain ay starts %s", p.plan.Env["AY_PROFILE"])
		}
		want(t, p.errOut.String(), "note: no models for "+name+": families.yaml is damaged; ay login <account> writes it again. This is ay-copilot-amy")
		p.refused(t, 1, "no models for "+name+": families.yaml is damaged", name)
		p.errOut.Reset()
		if code := p.app.dispatch("ay-"+name, nil); code != 1 || !strings.Contains(p.errOut.String(), "ay-copilot-amy starts without them") {
			t.Errorf("exit %d: %s", code, p.errOut.String())
		}
		p.ok(t, false, "", "login", "copilot-amy")
		if p.ok(t, false, ""); p.plan.Env["AY_PROFILE"] != name {
			t.Errorf("plain ay starts %s", p.plan.Env["AY_PROFILE"])
		}
	}
}
