// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const linksCfg = `
version: 1
claude_models: {opus: claude-opus-5-5, sonnet: claude-sonnet-5-5, haiku: claude-haiku-5-5}
gateways:
  main: {url: "http://127.0.0.1:1", config: DIR/gw.yaml, auth_dirs: [DIR]}
accounts:
  gmail: {provider: claude, gateway: main, email: me@example.com}
profiles:
  claude-gmail: {account: gmail, account_models: true}
  codex: {model: gpt-6-luna}
  gateway: {model: zai/glm-5.2}
  list: {model: zai/glm-5.2}
`

func (h *harness) bin(name string) string { return filepath.Join(h.dir, "bin", name) }

func (h *harness) linkTarget(t *testing.T, name string) string {
	t.Helper()
	s, err := os.Readlink(h.bin(name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return s
}

func (h *harness) do(args ...string) int {
	h.out.Reset()
	h.errOut.Reset()
	return h.app.main(args)
}

func TestLinksCreateUpdateStaleConflict(t *testing.T) {
	h := newHarness(t, linksCfg)
	// a tool of the same name, an ay link of a gone profile, one to an old ay
	os.WriteFile(h.bin("ay-gateway"), []byte("gateway binary"), 0o755)
	os.Symlink("ay", h.bin("ay-old"))
	oldAy := filepath.Join(t.TempDir(), "ay")
	os.WriteFile(oldAy, nil, 0o755)
	os.Symlink(oldAy, h.bin("ay-codex"))
	os.WriteFile(h.bin("ay-foo"), []byte("mine"), 0o644)

	if code := h.do("links", "--dry-run"); code != 0 {
		t.Fatalf("dry-run exit %d: %s", code, h.errOut.String())
	}
	for _, s := range []string{"would create ay-claude-gmail -> ay (profile claude-gmail)", "would update ay-codex -> ay, was " + oldAy, "would remove ay-old", "note profile list has no command: ay-list is an ay command"} {
		if !strings.Contains(h.out.String(), s) {
			t.Errorf("dry-run: missing %q in\n%s", s, h.out.String())
		}
	}
	if _, err := os.Lstat(h.bin("ay-claude-gmail")); err == nil || h.linkTarget(t, "ay-codex") != oldAy {
		t.Fatal("dry-run changed the dir")
	}

	if code := h.do("links"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	if !strings.Contains(h.errOut.String(), "skipped ay-gateway: "+h.bin("ay-gateway")+" is a regular file") {
		t.Errorf("stderr %q", h.errOut.String())
	}
	if !strings.Contains(h.out.String(), ": 1 created, 1 updated, 1 removed, 0 unchanged, 1 skipped\n") {
		t.Errorf("out %q", h.out.String())
	}
	if h.linkTarget(t, "ay-claude-gmail") != "ay" || h.linkTarget(t, "ay-codex") != "ay" {
		t.Error("links not made")
	}
	if _, err := os.Lstat(h.bin("ay-old")); !os.IsNotExist(err) {
		t.Error("stale link kept")
	}
	if _, err := os.Lstat(h.bin("ay-list")); !os.IsNotExist(err) {
		t.Error("ay-list made")
	}
	for name, body := range map[string]string{"ay-gateway": "gateway binary", "ay-foo": "mine"} {
		if data, _ := os.ReadFile(h.bin(name)); string(data) != body {
			t.Errorf("%s changed", name)
		}
	}

	if code := h.do("links", "--strict"); code != 1 {
		t.Errorf("--strict with a conflict: exit %d", code)
	}

	if code := h.do("links", "--remove"); code != 0 {
		t.Fatalf("--remove exit %d: %s", code, h.errOut.String())
	}
	ents, _ := os.ReadDir(filepath.Join(h.dir, "bin"))
	var left []string
	for _, e := range ents {
		left = append(left, e.Name())
	}
	if strings.Join(left, " ") != "ay ay-foo ay-gateway" {
		t.Errorf("after --remove: %v", left)
	}
	if code := h.do("links", "--bogus"); code != 2 {
		t.Errorf("bad flag: exit %d", code)
	}
}

func TestLinksDirFromConfig(t *testing.T) {
	h := newHarness(t, strings.Replace(linksCfg, "version: 1\n", "version: 1\nlinks_dir: DIR/elsewhere\n", 1))
	os.Mkdir(filepath.Join(h.dir, "elsewhere"), 0o755)
	if code := h.do("links"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	s, err := os.Readlink(filepath.Join(h.dir, "elsewhere", "ay-claude-gmail"))
	if err != nil || s != h.bin("ay") {
		t.Errorf("link %q %v", s, err)
	}
	h = newHarness(t, strings.Replace(linksCfg, "version: 1\n", "version: 1\nlinks_dir: bin\n", 1))
	if code := h.do("links"); code != 2 {
		t.Errorf("relative links_dir: exit %d", code)
	}
}

func TestDispatchRunsTheProfile(t *testing.T) {
	h := newHarness(t, linksCfg)
	if code := h.app.dispatch(h.bin("ay-codex"), []string{"-c"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	if h.plan.Profile != "codex" || h.plan.Argv[len(h.plan.Argv)-1] != "-c" {
		t.Errorf("plan %s %v", h.plan.Profile, h.plan.Argv)
	}
	// ay-gmail, the name older versions made, runs until ay links replaces it
	if code := h.app.dispatch("ay-gmail", nil); code != 0 || h.plan.Profile != "claude-gmail" {
		t.Errorf("ay-gmail: exit %d plan %s", code, h.plan.Profile)
	}
	if code := h.app.dispatch("ay-claude-gmail", nil); code != 0 || h.plan.Profile != "claude-gmail" {
		t.Errorf("ay-gmail: exit %d plan %s", code, h.plan.Profile)
	}
	// a profile named like a command still runs as a profile
	if code := h.app.dispatch("ay-list", nil); code != 0 || h.plan.Profile != "list" {
		t.Errorf("ay-list: exit %d plan %s", code, h.plan.Profile)
	}
	h.plan = nil
	if code := h.app.dispatch("/x/ay-nope", nil); code != 2 || h.plan != nil {
		t.Errorf("unknown: exit %d", code)
	}
	if !strings.Contains(h.errOut.String(), "ay-nope: no profile nope (") {
		t.Errorf("stderr %q", h.errOut.String())
	}
	// plain ay is today's ay
	if code := h.app.dispatch("/usr/local/bin/ay", []string{"run", "codex"}); code != 0 || h.plan.Profile != "codex" {
		t.Errorf("ay run: exit %d", code)
	}
}

// builds ay and runs it through an ay-<name> symlink, with a fake claude
// that prints what it got
func TestDispatchThroughSymlink(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := t.TempDir()
	ay := filepath.Join(dir, "ay")
	build := exec.Command("go", "build", "-o", ay, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n[ \"$1\" = --version ] && echo 2.1.354 && exit\necho \"profile=$AY_PROFILE model=$ANTHROPIC_MODEL args=$*\"\n"), 0o755)
	cfgPath := filepath.Join(dir, "config.yaml")
	os.WriteFile(cfgPath, []byte(strings.ReplaceAll(linksCfg+"model_instructions: false\n", "DIR", dir)), 0o600)
	os.WriteFile(filepath.Join(dir, "gw.yaml"), []byte("api-keys: [sk-test]\n"), 0o600)
	env := append(os.Environ(), "HOME="+dir, "XDG_CACHE_HOME="+dir, "AY_CONFIG="+cfgPath, "PATH="+dir+":/usr/bin:/bin")

	links := exec.Command(ay, "links")
	links.Env = env
	if out, err := links.CombinedOutput(); err != nil {
		t.Fatalf("ay links: %v\n%s", err, out)
	}
	if s, _ := os.Readlink(filepath.Join(dir, "ay-codex")); s != "ay" {
		t.Fatalf("ay-codex -> %q", s)
	}
	run := exec.Command(filepath.Join(dir, "ay-codex"), "-p", "hi")
	run.Env = env
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("ay-codex: %v\n%s", err, out)
	}
	if got := string(out); !strings.Contains(got, "profile=codex model=gpt-6-luna args=-p hi") {
		t.Errorf("ay-codex ran %q", got)
	}
}

func TestLoginLinksAndLogoutUnlinks(t *testing.T) {
	p := newPinHarness(t, pinCfg)
	os.WriteFile(p.bin("ay-claude-home"), []byte("not ours"), 0o755)
	if code := p.login(t, "work", "me@example.com"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	if p.linkTarget(t, "ay-claude-work") != "ay" || !strings.Contains(p.out.String(), "work: command ay-claude-work linked in "+p.bin("")) {
		t.Errorf("out:\n%s", p.out.String())
	}
	// ay-claude-home is taken by a file of the user's: no link, run says ay claude-home
	if code := p.login(t, "home", "home@example.com"); code != 0 {
		t.Fatalf("exit %d: %s", code, p.errOut.String())
	}
	out := p.out.String()
	if !strings.Contains(out, "home: no ay-claude-home command: "+p.bin("ay-claude-home")+" is a regular file") || !strings.HasSuffix(out, "\nrun: ay claude-home\n") {
		t.Errorf("out:\n%s", out)
	}

	p.out.Reset()
	if code := p.app.main([]string{"logout", "work"}); code != 0 {
		t.Fatalf("logout exit %d: %s", code, p.errOut.String())
	}
	if _, err := os.Lstat(p.bin("ay-claude-work")); !os.IsNotExist(err) || !strings.Contains(p.out.String(), "work: command ay-claude-work removed") {
		t.Errorf("ay-claude-work kept:\n%s", p.out.String())
	}
	p.out.Reset()
	if code := p.app.main([]string{"logout", "home"}); code != 0 {
		t.Fatalf("logout exit %d: %s", code, p.errOut.String())
	}
	if data, _ := os.ReadFile(p.bin("ay-claude-home")); string(data) != "not ours" || !strings.Contains(p.out.String(), "left "+p.bin("ay-claude-home")+" alone") {
		t.Errorf("ay-claude-home touched:\n%s", p.out.String())
	}
}

func TestListShowsCommands(t *testing.T) {
	h := newHarness(t, linksCfg)
	if code := h.do("list"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	lines := strings.Split(h.out.String(), "\n")
	if f := strings.Fields(lines[0]); f[0] != "PROFILE" || f[1] != "COMMAND" {
		t.Errorf("header %q", lines[0])
	}
	want := map[string]string{"claude-gmail": "ay-claude-gmail", "codex": "ay-codex", "list": "-"}
	for _, l := range lines[1:] {
		f := strings.Fields(strings.Replace(l, " (default)", "", 1))
		if len(f) > 1 && want[f[0]] != "" && f[1] != want[f[0]] {
			t.Errorf("%s: %q", f[0], l)
		}
	}
}

func TestEnvResolvesShortNames(t *testing.T) {
	h := newHarness(t, linksCfg)
	if code := h.do("env", "gmail"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut.String())
	}
	if !strings.Contains(h.out.String(), "AY_PROFILE=claude-gmail") {
		t.Errorf("out:\n%s", h.out.String())
	}
	// run stays exact
	if code := h.do("run", "gmail"); code != 2 {
		t.Errorf("run gmail: exit %d", code)
	}
}

func TestDoctorNotesLinks(t *testing.T) {
	h := newHarness(t, linksCfg)
	os.Symlink("ay", h.bin("ay-old"))
	h.do("doctor")
	out := h.out.String()
	for _, s := range []string{"note links: ay-claude-gmail is missing in " + h.bin(""), "note links: ay-old is stale", "note links: run ay links to fix 4 command(s)", "note links: " + h.bin("") + " is not on PATH"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in\n%s", s, out)
		}
	}
	if strings.Contains(out, "FAIL links") {
		t.Error("links failed doctor")
	}
	h.do("links")
	h.do("doctor")
	if !strings.Contains(h.out.String(), "ok   commands in "+h.bin("")) {
		t.Errorf("after ay links:\n%s", h.out.String())
	}
}

// the real binary in a home laid out like an install: ay login work leaves a
// working ay-claude-work, with no ay links in between
func TestLoginCommandWorksRightAway(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	p := newPinHarness(t, starterCfg)
	p.claudeGateway(t, "jane@acme.example")
	bin := filepath.Join(p.dir, ".local", "bin")
	os.MkdirAll(bin, 0o755)
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "ay"), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n[ \"$1\" = --version ] && echo 2.1.354 && exit\necho \"profile=$AY_PROFILE args=$*\"\n"), 0o755)
	sh := func(line string) string {
		cmd := exec.Command("/bin/sh", "-c", line)
		cmd.Dir = p.dir
		cmd.Env = []string{"HOME=" + p.dir, "AY_CONFIG=" + filepath.Join(p.dir, "config.yaml"), "PATH=" + bin + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", line, err, out)
		}
		p.syncGateway(t)
		return string(out)
	}
	if out := sh("ay login work --provider claude"); !strings.HasSuffix(out, "\nrun: ay-claude-work, or ay (the default)\n") {
		t.Errorf("login:\n%s", out)
	}
	if out := sh("ay-claude-work -p hi"); !strings.Contains(out, "profile=claude-work args=") || !strings.Contains(out, "-p hi") {
		t.Errorf("ay-claude-work ran:\n%s", out)
	}
}
