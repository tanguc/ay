// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestFamilyTools(t *testing.T) {
	p := newToolBox(t)
	c := p.server(t, "AY_PROFILE=copilot-amy-gpt")
	call := func(tool, args string, wantErr bool, subs ...string) string {
		t.Helper()
		got, bad := c.call(tool, args)
		if bad != wantErr {
			t.Errorf("%s %s: error %v\n%s", tool, args, bad, got)
		}
		want(t, got, subs...)
		for _, no := range []string{"ghe.com", p.dir, "mgmt-secret", "@"} {
			if strings.Contains(got, no) {
				t.Errorf("%s shows %q:\n%s", tool, no, got)
			}
		}
		return got
	}
	call("families_list", `{}`, false, `"accounts":[]`, "ay makes them at the sign-in")
	call("families_list", `{"account":"amy"}`, false, "ay models copilot-amy --families on")
	call("families_list", `{"account":"acme"}`, false, "its own command covers them")
	p.gw.Models["copilot-amy.json"] = copilotAll
	p.edit(t, "version: 1\n", "version: 1\nlinks_dir: "+filepath.Join(p.dir, "bin")+"\n")
	p.ok(t, false, "", "login", "copilot-amy")

	call("families_list", `{}`, false, `"family":"gpt","command":"ay-copilot-amy-gpt","enabled":true,"models":{"opus":"copilot/gpt-6.2-sol"`, `"more_models":["copilot/gpt-6-sol","copilot/gpt-5.3-codex"]`, `"family":"grok","command":"ay-copilot-amy-grok","enabled":false`)
	call("accounts_list", `{}`, false, `"family_commands":["ay-copilot-amy-claude","ay-copilot-amy-gemini","ay-copilot-amy-gpt"]`)
	call("status", `{}`, false, `"provider":"copilot","account":"amy"`, `"model_family":"gpt"`)
	call("family_set", `{"account":"amy","family":"GPT","opus":"gpt-6-sol","extra":"gpt-5.3-codex","main":"opus"}`, false,
		`"after":{"family":"gpt"`, `"starts_on":"copilot/gpt-6-sol"`, `"extra":"copilot/gpt-5.3-codex"`, `"chosen_by_user":["opus","main","extra"]`, "next start of this command")
	call("family_set", `{"account":"amy","family":"gemini","enabled":false}`, false, `"command":"ay-copilot-amy-gemini","enabled":false`)
	call("command_rename", `{"command":"ay-copilot-amy-gpt","name":"ay-gpt6"}`, false, `"after":{"family":"gpt","command":"ay-gpt6"`)
	call("default_set", `{"name":"gpt6"}`, false, `"after":"gpt6"`)
	p.hasCommands(t, "claude-acme copilot-amy copilot-amy-claude gpt6")

	call("command_rename", `{"command":"gpt6","name":"copilot-amy"}`, true, "there is a profile copilot-amy already")
	call("command_rename", `{"command":"ay-copilot-amy","name":"x"}`, true, "ay-copilot-amy is not the command of a model family")
	call("command_rename", `{"command":"ay-nobody","name":"x"}`, true, "no such command")
	// a profile of the user's own that has the name a family would have
	p.edit(t, "profiles:\n", "profiles:\n  copilot-amy-gemini: {gateway: main, model: mine}\n")
	before := p.configText(t)
	call("command_rename", `{"command":"ay-copilot-amy-gemini","name":"x"}`, true, "ay-copilot-amy-gemini is not the command of a model family")
	if p.configText(t) != before {
		t.Errorf("config:\n%s", p.configText(t))
	}
	call("family_set", `{"account":"amy","family":"gpt"}`, true, "nothing to change")
	call("family_set", `{"account":"amy","family":"gpt","opus":"gpt-9"}`, true, "use one of: default, copilot/gpt-6.2-")
	call("family_set", `{"account":"amy","family":"qwen","enabled":true}`, true, "only of: claude, gemini, gpt, grok")
	call("family_set", `{"account":"amy","family":"gpt","key":"x"}`, true, "bad arguments")
	p.gw.Models["copilot-amy.json"] = append([]string{"copilot/claude-opus-6"}, copilotAll...)
	call("sync", `{}`, false, "account copilot-amy: looked at its models", "ay-copilot-amy-claude: Opus 6")
	call("sync", `{}`, false, "nothing has changed")
	if c := p.config(t); c.Accounts["copilot-amy"].Families.Of["gpt"].Name != "gpt6" {
		t.Errorf("config:\n%s", p.configText(t))
	}
}
