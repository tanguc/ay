package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// newToolBox has a Claude account by name acme and a Copilot account on a
// company's GitHub.
func newToolBox(t *testing.T) *lineBox {
	p := newLineBox(t)
	p.signIn(t, "copilot-amy.json", `{"type":"copilot","username":"amy","github_host":"acme.ghe.com"}`, append([]string{"copilot/claude-opus-5.6"}, copilotSeat...))
	p.ok(t, false, "", "login", "--provider", "copilot", "--name", "amy", "--host", "acme.ghe.com")
	return p
}

// server starts the built ay mcp with more variables; nothing it does can
// leave this machine.
func (p *lineBox) server(t *testing.T, env ...string) *mcpClient {
	t.Helper()
	cmd := p.start(t, "mcp")
	cmd.Env = append(append(cmd.Env, "HTTPS_PROXY=http://127.0.0.1:1", "AY_TELEMETRY=0"), env...)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("ay mcp: %v", err)
		}
	})
	c := &mcpClient{t: t, in: in, sc: bufio.NewScanner(out)}
	c.sc.Buffer(nil, 1<<20)
	return c
}

func TestMCPAccountTools(t *testing.T) {
	p := newToolBox(t)
	c := p.server(t, "AY_PROFILE=claude-acme")
	var all strings.Builder
	call := func(tool, args, want string, wantErr bool) string {
		t.Helper()
		got, bad := c.call(tool, args)
		all.WriteString(got + "\n")
		if bad != wantErr || !strings.Contains(got, want) {
			t.Errorf("%s %s: error %v, no %s in\n%s", tool, args, bad, want, got)
		}
		return got
	}

	got := call("accounts_list", `{}`, `"session_profile":"claude-acme"`, false)
	want(t, got, `"default_profile":"claude-acme"`, `"name":"acme","provider":"claude","profile":"claude-acme","command":"ay-claude-acme"`,
		`"name":"copilot-amy","provider":"copilot","profile":"copilot-amy","command":"ay-copilot-amy","models":{"opus":"copilot/claude-opus-5.6"`)
	if s, _ := p.server(t).call("accounts_list", `{}`); !strings.Contains(s, `"session_profile":"unknown"`) {
		t.Errorf("not from ay: %s", s)
	}

	got = call("models_set", `{"account":"amy","opus":"gpt-6-luna","main":"opus"}`, `"before":{"opus":"copilot/claude-opus-5.6"`, false)
	want(t, got, `"after":{"opus":"copilot/gpt-6-luna"`, `"starts_on":"copilot/gpt-6-luna"`, "next start of this account")
	if m := p.config(t).Profiles["copilot-amy"].Models; m.Opus != "copilot/gpt-6-luna" || m.Main != m.Opus {
		t.Errorf("models %+v", m)
	}
	call("models_set", `{"account":"amy","opus":"gpt-6-luna"}`, "Nothing changed.", false)
	call("default_set", `{"name":"amy"}`, `{"after":"copilot-amy","before":"claude-acme"}`, false)
	if d := p.config(t).Default; d != "copilot-amy" {
		t.Errorf("default %s", d)
	}

	// what a command refuses, a tool refuses with the same words
	cfg := p.configText(t)
	for _, tc := range []struct {
		tool, args string
		cmd        []string
	}{
		{"models_set", `{"account":"amy","opus":"claude-opus-9"}`, []string{"models", "amy", "--opus", "claude-opus-9"}},
		{"models_set", `{"account":"amy","opus":""}`, []string{"models", "amy", "--opus="}},
		{"models_set", `{"account":"amy","main":"fable"}`, []string{"models", "amy", "--main", "fable"}},
		{"models_set", `{"account":"nobody","opus":"x"}`, []string{"models", "nobody", "--opus", "x"}},
		{"default_set", `{"name":"nobody"}`, []string{"default", "nobody"}},
	} {
		p.run(t, false, "", tc.cmd...)
		call(tc.tool, tc.args, strings.TrimSpace(strings.TrimPrefix(p.errOut.String(), "ay: ")), true)
	}
	for _, tc := range [][2]string{
		{"models_set", `{"account":"amy"}`}, {"models_set", `{"opus":"gpt-6-luna"}`}, {"models_set", `{"account":"--opus=x","haiku":"y"}`},
		{"models_set", `{"account":"amy","window":5}`}, {"models_set", `{"account":"amy","opus":5}`},
		{"default_set", `{}`}, {"default_set", `{"name":"amy","key":"x"}`}, {"accounts_list", `{"keys":true}`}, {"doctor", `{"fix":true}`}, {"updates_check", `{"install":true}`},
	} {
		call(tc[0], tc[1], "", true)
	}
	if p.configText(t) != cfg {
		t.Error("a refused call changed the config")
	}

	want(t, call("doctor", `{}`, `"ok":["config `, false), `"failed":["claude: claude not found on PATH`, `"errors_last_24h":[]`)
	call("updates_check", `{}`, "ay upgrade --check: cannot reach github.com", true)
	os.RemoveAll(filepath.Join(p.dir, "auth"))
	call("models_set", `{"account":"amy","opus":"claude-opus-5.6"}`, "account copilot-amy: no credential found", true)
	os.Chmod(filepath.Join(p.dir, "main.management-key"), 0o644)
	p.put(t, "auth/copilot-amy.json", `{"type":"copilot","username":"amy","github_host":"acme.ghe.com"}`)
	call("models_set", `{"account":"amy","opus":"claude-opus-5.6"}`, "management key file <path> is mode 0644", true)
	call("doctor", `{}`, `"failed"`, false)

	// a broken config stops all but the checks
	os.WriteFile(filepath.Join(p.dir, "config.yaml"), []byte("accounts: [jane@acme.example"), 0o600)
	call("accounts_list", `{}`, "does not load", true)
	call("doctor", `{}`, `"failed":["`, false)

	for _, x := range append(clientKeys(p.pinHarness), "jane@", "acme.example", "ghe.com", "mgmt-secret", p.dir, "key_sha256") {
		if strings.Contains(all.String(), x.(string)) {
			t.Errorf("%q is in the output:\n%s", x, all.String())
		}
	}
}

func TestMCPToolHints(t *testing.T) {
	for _, x := range mcpTools() {
		set := strings.HasSuffix(x.Name, "_set")
		if x.Annotations["readOnlyHint"] != !set || set && x.Annotations["idempotentHint"] != true ||
			slices.Contains([]string{"models_set", "default_set"}, x.Name) && x.Annotations["destructiveHint"] != true {
			t.Errorf("%s: %v", x.Name, x.Annotations)
		}
	}
}

func TestMCPOffForEveryone(t *testing.T) {
	p := newLineBox(t)
	c := p.server(t)
	p.edit(t, "version: 1\n", "version: 1\nmcp: false\n")
	if got := c.ask("tools/list", `{}`); !strings.Contains(got, `"tools":[]`) {
		t.Error(got)
	}
	for _, tool := range []string{"status", "doctor", "default_set"} {
		if _, bad := c.call(tool, `{"name":"acme"}`); !bad {
			t.Errorf("%s works", tool)
		}
	}
}

// doctor waits for claude --version, the rest does not wait for doctor
func TestMCPStaysResponsive(t *testing.T) {
	p := newLineBox(t)
	p.harness.claude(t, "/bin/sleep 2; echo '2.1.354 (Claude Code)'")
	c := p.server(t, "PATH="+filepath.Join(p.dir, "claude-bin"))
	fmt.Fprintln(c.in, `{"jsonrpc":"2.0","id":100,"method":"tools/call","params":{"name":"doctor","arguments":{}}}`)
	if got := c.ask("ping", `{}`); !strings.Contains(got, `"id":1,`) {
		t.Errorf("first answer %s", got)
	}
	if !c.sc.Scan() || !strings.Contains(c.sc.Text(), `"id":100,`) || !strings.Contains(c.sc.Text(), "2.1.354") {
		t.Errorf("then %s", c.sc.Text())
	}
}

func TestMCPTimeLimit(t *testing.T) {
	h := newLogsHarness(t, cfg)
	// left behind after the test it still runs, so it writes nothing
	h.claude(t, "/bin/sleep 1")
	old := mcpLimit
	mcpLimit = 100 * time.Millisecond
	defer func() { mcpLimit = old }()
	r := h.app.mcpAnswer([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"doctor"}}`))
	if b, _ := json.Marshal(r); !strings.Contains(string(b), "ay doctor did not finish within 100ms") || !strings.Contains(string(b), `"isError":true`) {
		t.Errorf("%s", b)
	}
	time.Sleep(1200 * time.Millisecond)
}

func TestMCPDoctorAndUpdates(t *testing.T) {
	h := newUpgradeHarness(t)
	h.app.env["AY_AUTO_UPGRADE"] = "0"
	past := h.app.now().Add(-time.Hour)
	os.Chtimes(h.app.env["AY_CONFIG"], past, past)
	h.app.main([]string{"run", "foobar@example.com"})
	h.app.main([]string{"doctor"}) // written down with account-2
	call := func(tool string) string {
		r := h.app.mcpAnswer([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + tool + `"}}`))
		return r.Result.(map[string]any)["content"].([]map[string]string)[0]["text"]
	}
	h.out.Reset()
	got := call("doctor")
	want(t, got, `"component":"ay","code":"usage_error"`, `"count":2,"component":"gateway","code":"model_not_found"`, "claude-opus-5-5-work", `"failed":["gateway main `, `"account cx: no credential found`, `"account work: no credential found`, `"message":"account work: no credential found"`)
	want(t, call("accounts_list"), `"name":"cx"`, `"name":"work"`)
	if strings.Contains(got, "account-") || strings.Contains(got, "example.com") || strings.Contains(got, h.dir) {
		t.Error(got)
	}
	want(t, call("updates_check"), `"update_available":true`, "ay upgrade", `{"name":"ay","installed":"0.11.0","newest":"0.13.0"}`, `"automatic_updates":"off (AY_AUTO_UPGRADE=0)"`)
	if h.ran != nil || h.out.Len() != 0 {
		t.Errorf("ran %v, printed %s", h.ran, h.out.String())
	}
}

func TestScrub(t *testing.T) {
	h := newHarness(t, cfg)
	got := h.app.scrub(`"GET /auth-files/claude-me%40example.com.json: jo.e+x@acme.co.uk sk-abcdef123456 ` + h.dir + `/gw.yaml: /home/test/x https://acme.ghe.com/a, task-manager"`)
	if got != `"GET /auth-files/<email>: <email> <key> <path>: ~/x https://<host>/a, task-manager"` {
		t.Error(got)
	}
}

const (
	fakeClaude = `echo "claude $*" >>"$HOME/calls"
case "$2" in
add) [ -e "$HOME/.claude.json" ] && { echo "MCP server ay already exists in user config" >&2; exit 1; }
  printf '{"mcpServers":{"ay":{"type":"stdio","command":"%s","args":["%s"]}}}' "$7" "$8" >"$HOME/.claude.json" ;;
remove) /bin/rm "$HOME/.claude.json" ;;
esac`
	fakeCodex = `#!/bin/sh
echo "codex $*" >>"$HOME/calls"
case "$2" in
get) [ -e "$HOME/codex" ] || { echo "Error: No MCP server named 'ay' found." >&2; exit 1; }; /bin/cat "$HOME/codex" ;;
add) printf '{"name":"ay","transport":{"type":"stdio","command":"%s","args":["%s"]}}' "$5" "$6" >"$HOME/codex" ;;
remove) /bin/rm "$HOME/codex" ;;
esac
`
)

func TestMCPInstall(t *testing.T) {
	h := newLogsHarness(t, cfg)
	h.app.env["HOME"] = h.dir
	h.claude(t, fakeClaude)
	codex := filepath.Join(h.dir, "claude-bin", "codex")
	os.WriteFile(codex, []byte(fakeCodex), 0o755)
	self := filepath.Join(h.dir, "bin", "ay")
	run := func(code int, wants ...string) string {
		t.Helper()
		h.out.Reset()
		h.errOut.Reset()
		os.Remove(h.dir + "/calls")
		what := wants[0]
		if got := h.app.main([]string{"mcp", what}); got != code {
			t.Errorf("%s: exit %d", what, got)
		}
		want(t, h.out.String()+h.errOut.String(), wants[1:]...)
		b, _ := os.ReadFile(h.dir + "/calls")
		return string(b)
	}
	calls := run(0, "install", "Claude Code: added ay's tools", "Codex: added ay's tools")
	want(t, calls, "claude mcp add --scope user ay -- "+self+" mcp\n", "codex mcp add ay -- "+self+" mcp\n")
	if calls = run(0, "install", "Claude Code: has ay's tools already", "Codex: has ay's tools already"); strings.Contains(calls, "add") {
		t.Error(calls)
	}
	// ay has moved
	for _, f := range []string{".claude.json", "codex"} {
		b, _ := os.ReadFile(filepath.Join(h.dir, f))
		os.WriteFile(filepath.Join(h.dir, f), []byte(strings.Replace(string(b), self, "/old/ay", 1)), 0o600)
	}
	want(t, run(0, "install", "Claude Code: added", "Codex: added"), "claude mcp remove --scope user ay\n", "codex mcp remove ay\n")
	run(0, "uninstall", "Claude Code: removed", "Codex: removed")
	run(0, "uninstall", "Claude Code: ay's tools are not there", "Codex: ay's tools are not there")

	// a server of the user's own keeps its place, and Codex still gets ours
	other := `{"mcpServers":{"ay":{"command":"npx","args":["something"]}}}`
	os.WriteFile(h.dir+"/.claude.json", []byte(other), 0o600)
	run(1, "install", "Claude Code: it already has another server called ay", "Codex: added")
	run(0, "uninstall", "Claude Code: its server called ay is not this one", "Codex: removed")
	if b, _ := os.ReadFile(h.dir + "/.claude.json"); string(b) != other {
		t.Errorf("%s", b)
	}
	os.WriteFile(h.dir+"/.claude.json", []byte("{nope"), 0o600)
	run(1, "install", "Claude Code: cannot read its settings")
	os.Remove(h.dir + "/.claude.json")

	os.Remove(codex)
	run(0, "install", "Claude Code: added", "Codex: not on this Mac, skipped")
	os.Remove(h.dir + "/claude-bin/claude")
	run(1, "install", "found neither claude nor codex")
	run(0, "uninstall")

	h = newLogsHarness(t, "mcp: false\n"+cfg)
	run(2, "install", "mcp: false in ")
}

func TestMCPAllClaudeAccounts(t *testing.T) {
	p := newToolBox(t)
	f := filepath.Join(p.dir, "config.yaml")
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	gw := p.config(t).Accounts["acme"].Gateway
	src := strings.Replace(string(b), "accounts:\n", "accounts:\n  home: {provider: claude, gateway: "+gw+", email: home@acme.example}\n", 1)
	if p.config(t).Profiles["claude"] == nil {
		src = strings.Replace(src, "profiles:\n", twoClaude, 1)
	}
	src = strings.Replace(src, "profiles:\n", "profiles:\n  claude-home: {account: home, account_models: true}\n", 1)
	os.WriteFile(f, []byte(src), 0o600)
	c := p.server(t, "AY_PROFILE=claude", "AY_LABEL=all Claude accounts")
	for _, x := range []struct{ tool, args, want string }{
		{"accounts_list", `{}`, `"session_profile":"claude-all"`},
		{"accounts_list", `{}`, `"all_claude_accounts":{"profile":"claude-all","command":"ay-claude-all","uses":[`},
		{"status", `{}`, `"profile":"claude-all","provider":"claude","account":"","label":"all Claude accounts"`},
		{"default_set", `{"name":"claude-all"}`, `{"after":"claude-all","before":"claude-acme"}`},
		{"accounts_list", `{}`, `"default_profile":"claude-all"`},
		{"doctor", `{}`, "accounts: ay-claude-all uses "},
	} {
		if got, bad := c.call(x.tool, x.args); bad || !strings.Contains(got, x.want) {
			t.Errorf("%s: no %s in\n%s", x.tool, x.want, got)
		}
	}
}
