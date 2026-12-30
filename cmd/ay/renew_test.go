// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/testmgmt"
)

// snapshot is every file ay or the gateway keeps, with the gateway's config
func (p *pinHarness) snapshot(t *testing.T) map[string]string {
	t.Helper()
	m := map[string]string{"gateway": fmt.Sprint(p.gw.Config())}
	filepath.WalkDir(p.dir, func(f string, d os.DirEntry, err error) error {
		rel := strings.TrimPrefix(f, p.dir+"/")
		if err != nil || d.IsDir() || d.Name() == "args" || d.Name() == "pid" || d.Name() == "opened" || d.Name() == "fake-gateway" {
			return nil
		}
		if to, err := os.Readlink(f); err == nil {
			m[rel] = "-> " + to
			return nil
		}
		data, _ := os.ReadFile(f)
		m[rel] = string(data)
		return nil
	})
	return m
}

func same(t *testing.T, what string, a, b map[string]string) {
	t.Helper()
	for k := range a {
		if _, ok := b[k]; !ok {
			t.Errorf("%s: %s is gone", what, k)
		}
	}
	for k, v := range b {
		if a[k] != v {
			t.Errorf("%s: %s changed\n--- before\n%s\n--- after\n%s", what, k, a[k], v)
		}
	}
}

// one checks that a single account came out of it, whole. The starter
// config has a profile of its own
func (p *pinHarness) one(t *testing.T, what string) {
	t.Helper()
	c := p.config(t)
	links, _ := filepath.Glob(filepath.Join(p.binDir(t), "ay-claude-*"))
	if len(c.Accounts) != 1 || len(p.pins(t)) != 1 || len(clientKeys(p)) != 2 || len(links) != 1 || len(c.Profiles) != 2 {
		t.Errorf("%s: %d accounts, %d pins, %d keys, commands %v\n%s", what, len(c.Accounts), len(p.pins(t)), len(clientKeys(p)), links, p.configText(t))
	}
	p.out.Reset()
	if p.app.main([]string{"doctor"}); strings.Contains(p.out.String(), "FAIL profile") {
		t.Errorf("%s: doctor says\n%s", what, p.out.String())
	}
}

func (p *pinHarness) binDir(t *testing.T) string {
	t.Helper()
	c := p.config(t)
	d, err := p.app.linkDir(c)
	if err != nil {
		t.Fatal(err)
	}
	return d.Path
}

const (
	orgOne = `{"type":"claude","email":"jane@acme.example","organization_uuid":"org-one","access_token":"fake-a","refresh_token":"fake-r"}`
	orgTwo = `{"type":"claude","email":"jane@acme.example","organization_uuid":"org-two","access_token":"fake-a","refresh_token":"fake-r"}`
	// the hashes the gateway puts in the names
	fileOne = "claude-101e96cf-jane@acme.example.json"
	fileTwo = "claude-09f3770c-jane@acme.example.json"
)

func TestRenewChangesNothing(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, fileOne, orgOne)
	p.ok(t, false, "", "login", "--provider", "claude", "--name", "foo")
	// edits of the user's own stay
	edited := strings.Replace(p.configText(t), "    account: claude-foo\n", "    account: claude-foo\n    window: 123456 # my note\n    label: mine\n", 1)
	edited = strings.Replace(edited, "default: claude-foo", "default: glm", 1) + "\n"
	if !strings.Contains(edited, "123456") || !strings.Contains(edited, "default: glm") {
		t.Fatalf("config:\n%s", edited)
	}
	edited = strings.Replace(edited, "profiles:\n", "profiles:\n  glm: {model: zai/glm-5.2}\n", 1)
	os.WriteFile(filepath.Join(p.dir, "config.yaml"), []byte(strings.TrimRight(edited, "\n")+"\n"), 0o600)
	before := p.snapshot(t)
	const line = "This is already ay-claude-foo; its sign-in was renewed.\n"
	for _, args := range []string{"--provider claude --yes", "--provider claude", "claude-foo", "foo", "--provider claude --name foo", "--provider claude --name bar"} {
		out := p.ok(t, false, "", append([]string{"login"}, strings.Fields(args)...)...)
		if strings.Contains(args, "bar") || args == "--provider claude" {
			want(t, out, line)
		}
		same(t, args, before, p.snapshot(t))
	}
}

func TestRenewOnATerminal(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, fileOne, orgOne)
	p.ok(t, false, "", "login", "--provider", "claude", "--name", "foo")
	p.fakeGatewayWithURL(t, fileOne, orgOne)
	before := p.snapshot(t)
	for _, args := range [][]string{{"login", "--provider", "claude", "--name", "bar"}, {"login", "claude-foo"}} {
		s := p.terminal(t, nil, args...)
		wantLines(t, s.end(0), "✓ This is already ay-claude-foo; its sign-in was renewed.", "ay-claude-foo")
		same(t, strings.Join(args, " "), before, p.snapshot(t))
	}
}

// fakeGatewayWithURL also prints an address, as the pages wait for one
func (p *pinHarness) fakeGatewayWithURL(t *testing.T, file, body string) {
	t.Helper()
	p.fakeGateway(t, file, body)
	script := p.read(t, "fake-gateway")
	os.WriteFile(filepath.Join(p.dir, "fake-gateway"), []byte(strings.Replace(script, "#!/bin/sh\n", "#!/bin/sh\necho "+demoURL[:30]+"\n", 1)), 0o755)
}

func TestTwoClaudeOrganizations(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, fileOne, orgOne)
	p.ok(t, false, "", "login", "--provider", "claude", "--name", "acme")
	if got := p.config(t).Accounts["claude-acme"].Org; got != "101e96cf" {
		t.Errorf("org %q", got)
	}
	// a config from before ay knew organizations
	old := strings.Replace(p.configText(t), "    org: 101e96cf\n", "", 1)
	os.WriteFile(filepath.Join(p.dir, "config.yaml"), []byte(old), 0o600)
	pin := fmt.Sprint(p.pins(t)["claude-acme"])
	p.fakeGateway(t, fileTwo, orgTwo)

	// signing in to acme itself with the other organization is refused
	if code := p.run(t, false, "", "login", "acme"); code != 1 || !strings.Contains(p.errOut.String(), "another organization than account claude-acme") {
		t.Errorf("exit %d %s", code, p.errOut.String())
	}
	if fmt.Sprint(p.pins(t)["claude-acme"]) != pin {
		t.Error("the pin moved")
	}
	want(t, p.ok(t, true, "\n", "login", "--provider", "claude"), "Account name [acme-2]:")
	c := p.config(t)
	if c.Accounts["claude-acme"].Org != "101e96cf" || c.Accounts["claude-acme-2"] == nil || c.Accounts["claude-acme-2"].Org != "09f3770c" {
		t.Errorf("config:\n%s", p.configText(t))
	}
	if fmt.Sprint(p.pins(t)["claude-acme"]) != pin || !strings.Contains(fmt.Sprint(p.pins(t)["claude-acme-2"]), fileTwo) {
		t.Errorf("pins %v", p.pins(t))
	}
	// each repeats as itself
	before := p.snapshot(t)
	p.ok(t, false, "", "login", "--provider", "claude", "--yes")
	p.fakeGateway(t, fileOne, orgOne)
	p.ok(t, false, "", "login", "--provider", "claude", "--yes")
	same(t, "both again", before, p.snapshot(t))
}

// the newest file is not the pinned one: the pin decides
func TestOldConfigTakesThePinnedOrganization(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, fileOne, orgOne)
	p.ok(t, false, "", "login", "--provider", "claude", "--name", "acme")
	os.WriteFile(filepath.Join(p.dir, "config.yaml"), []byte(strings.Replace(p.configText(t), "    org: 101e96cf\n", "", 1)), 0o600)
	os.WriteFile(filepath.Join(p.dir, "auth", fileTwo), []byte(orgTwo), 0o600)
	later := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(p.dir, "auth", fileTwo), later, later)
	p.fakeGateway(t, fileTwo, orgTwo)
	p.ok(t, false, "", "login", "--provider", "claude", "--name", "two")
	c := p.config(t)
	if c.Accounts["claude-acme"].Org != "101e96cf" || c.Accounts["claude-two"].Org != "09f3770c" || !strings.Contains(fmt.Sprint(p.pins(t)["claude-acme"]), fileOne) {
		t.Errorf("pins %v\n%s", p.pins(t), p.configText(t))
	}
}

func TestCodexPlanChangeAndWorkspaces(t *testing.T) {
	const (
		free  = "codex-aaaaaaaa-jane@acme.example-free.json"
		plus  = "codex-aaaaaaaa-jane@acme.example-plus.json"
		team  = "codex-bbbbbbbb-jane@acme.example-team.json"
		peer  = "codex-aaaaaaaa-joe@acme.example-team.json"
		one   = `{"type":"codex","email":"jane@acme.example","account_id":"ws-one"}`
		two   = `{"type":"codex","email":"jane@acme.example","account_id":"ws-two"}`
		other = `{"type":"codex","email":"joe@acme.example","account_id":"ws-one"}`
	)
	p := newPinHarness(t, starterCfg)
	p.gw.Models = map[string][]string{free: codexFree}
	file := func(f string) string { return filepath.Join(p.dir, "auth", f) }
	p.fakeGateway(t, free, one)
	p.ok(t, false, "", "login", "--provider", "codex", "--name", "foo")
	os.WriteFile(file(peer), []byte(other), 0o600)

	// the gateway has no models for the new file yet: both stay
	p.fakeGateway(t, plus, one)
	want(t, p.ok(t, false, "", "login", "--provider", "codex", "--yes"), "an older sign-in of this account stays")
	if _, err := os.Stat(file(free)); err != nil {
		t.Error("removed before the new one worked")
	}
	p.gw.Models[plus] = codexPlus
	want(t, p.ok(t, false, "", "login", "--provider", "codex", "--yes"), "older sign-in codex-aaaaaaaa-jane@acme.example-free of the same account removed")
	if _, err := os.Stat(file(free)); err == nil {
		t.Error("the free sign-in is still in the pool")
	}
	if _, err := os.Stat(file(peer)); err != nil {
		t.Error("a colleague's sign-in in the same workspace is gone")
	}
	if len(p.config(t).Accounts) != 1 || !strings.Contains(fmt.Sprint(p.pins(t)["codex-foo"]), plus) {
		t.Errorf("pins %v\n%s", p.pins(t), p.configText(t))
	}
	before := p.snapshot(t)
	p.ok(t, false, "", "login", "--provider", "codex", "--yes")
	same(t, "again", before, p.snapshot(t))

	// another workspace is another account
	p.gw.Models[team] = codexPlus
	p.fakeGateway(t, team, two)
	p.ok(t, false, "", "login", "--provider", "codex", "--name", "team")
	if len(p.config(t).Accounts) != 2 || !strings.Contains(fmt.Sprint(p.pins(t)["codex-foo"]), plus) || !strings.Contains(fmt.Sprint(p.pins(t)["codex-team"]), team) {
		t.Errorf("pins %v\n%s", p.pins(t), p.configText(t))
	}
}

func (p *pinHarness) start(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	startAy(t, 80, 24, nil, "version").end(0) // builds the binary
	cmd := exec.Command(ayBin, args...)
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin", "AY_CONFIG=" + p.dir + "/config.yaml"}
	return cmd
}

func TestSignInTwiceAtOnce(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, fileOne, orgOne)
	for _, l := range func() []string { l, _ := filepath.Glob(filepath.Join(filepath.Dir(ayBin), "ay-*")); return l }() {
		os.Remove(l)
	}
	var wg sync.WaitGroup
	for range 2 {
		cmd := p.start(t, "login", "--provider", "claude", "--yes")
		wg.Add(1)
		go func() {
			defer wg.Done()
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v: %s", err, out)
			}
		}()
	}
	wg.Wait()
	p.syncGateway(t)
	p.one1(t, filepath.Dir(ayBin), "twice at once")
}

// one1 is one for a run of the real binary, whose commands are next to it
func (p *pinHarness) one1(t *testing.T, bin, what string) {
	t.Helper()
	links, _ := filepath.Glob(filepath.Join(bin, "ay-claude-*"))
	c := p.config(t)
	if len(c.Accounts) != 1 || len(p.pins(t)) != 1 || len(clientKeys(p)) != 2 || len(c.Profiles) != 2 || len(links) != 1 {
		t.Errorf("%s: %d accounts, %d pins, %d keys, commands %v\n%s", what, len(c.Accounts), len(p.pins(t)), len(clientKeys(p)), links, p.configText(t))
	}
	for _, l := range links {
		os.Remove(l)
	}
}

func TestInterruptedSignInThenAgain(t *testing.T) {
	again := func(t *testing.T, p *pinHarness) {
		t.Helper()
		p.gw.SetBeforeWrite(nil)
		p.syncGateway(t)
		p.fakeGateway(t, fileOne, orgOne)
		p.ok(t, false, "", "login", "--provider", "claude", "--yes")
		p.one(t, "again")
		before := p.snapshot(t)
		p.ok(t, false, "", "login", "--provider", "claude", "--yes")
		same(t, "a third time", before, p.snapshot(t))
	}
	t.Run("in the browser", func(t *testing.T) {
		p := newPinHarness(t, starterCfg)
		p.slowGateway(t, "")
		before := p.snapshot(t)
		s := p.terminal(t, nil, "login", "--provider", "claude")
		s.see("Waiting for you to sign in...")
		s.keys("\x03")
		s.end(130)
		same(t, "after Ctrl-C", before, p.snapshot(t))
		again(t, p)
	})
	t.Run("at the name", func(t *testing.T) {
		p := newPinHarness(t, starterCfg)
		p.fakeGatewayWithURL(t, fileOne, orgOne)
		s := p.terminal(t, nil, "login", "--provider", "claude")
		s.see("Command: ay-claude-acme")
		syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		s.cmd.Wait()
		if n := len(p.config(t).Accounts); n != 0 {
			t.Fatalf("%d accounts", n)
		}
		again(t, p)
	})
	t.Run("before the pin", func(t *testing.T) {
		p := newPinHarness(t, starterCfg)
		p.fakeGateway(t, fileOne, orgOne)
		key := filepath.Join(p.dir, "main.management-key")
		os.WriteFile(key, []byte("wrong\n"), 0o600)
		if code := p.run(t, false, "", "login", "--provider", "claude", "--yes"); code != 1 || len(p.config(t).Accounts) != 1 || len(p.pins(t)) != 0 {
			t.Fatalf("exit %d", code)
		}
		os.WriteFile(key, []byte("mgmt-secret\n"), 0o600)
		again(t, p)
	})
	t.Run("before the profile", func(t *testing.T) {
		p := newPinHarness(t, starterCfg)
		p.fakeGateway(t, fileOne, orgOne)
		cmd := p.start(t, "login", "--provider", "claude", "--yes")
		// the write goes through, ay does not live to see it
		started := make(chan struct{})
		p.gw.SetBeforeWrite(func(*testmgmt.Server) { <-started; cmd.Process.Kill() })
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		close(started)
		cmd.Wait()
		for end := time.Now().Add(2 * time.Second); len(p.pins(t)) == 0 && time.Now().Before(end); {
			time.Sleep(5 * time.Millisecond)
		}
		if len(p.pins(t)) != 1 || len(p.config(t).Profiles) != 1 {
			t.Fatalf("pins %v\n%s", p.pins(t), p.configText(t))
		}
		again(t, p)
	})
}

func TestSignInAgainAfterLogout(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.fakeGateway(t, fileOne, orgOne)
	p.ok(t, false, "", "login", "--provider", "claude", "--yes")
	p.ok(t, false, "", "logout", "claude-acme")
	if len(p.pins(t)) != 0 {
		t.Errorf("pins %v", p.pins(t))
	}
	p.ok(t, false, "", "login", "--provider", "claude", "--yes")
	p.one(t, "after logout")
}
