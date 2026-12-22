package links

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tanguc/ay/internal/config"
)

func parse(t *testing.T, profiles string) *config.Config {
	t.Helper()
	src := `version: 1
claude_models: {opus: o, sonnet: s, haiku: h}
gateways:
  main: {url: "http://127.0.0.1:1", config: /x/gw.yaml}
accounts:
  gmail: {provider: claude, gateway: main, email: a@example.com}
  westep-fable: {provider: claude, gateway: main, email: b@example.com}
  x: {provider: claude, gateway: main, email: c@example.com}
profiles:
` + profiles
	c, err := config.Parse([]byte(src), "/home/test")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var reserved = []string{"run", "list", "links"}

func TestCommandsShortensAccountProfiles(t *testing.T) {
	c := parse(t, `
  claude: {model: m}
  claude-gmail: {account: gmail, account_models: true}
  claude-westep-fable: {account: westep-fable, account_models: true}
  claude-plain: {model: m}
  codex: {model: m}
  home: {model: m}
  old: {alias_of: codex}
  chooser: {pick: "echo codex"}
`)
	m := Commands(c, reserved)
	want := map[string]string{
		"claude":              "ay-claude",
		"claude-gmail":        "ay-gmail",
		"claude-westep-fable": "ay-westep-fable",
		"claude-plain":        "ay-claude-plain",
		"codex":               "ay-codex",
		"home":                "ay-home",
		"old":                 "ay-old",
		"chooser":             "ay-chooser",
	}
	if !reflect.DeepEqual(m.Cmd, want) {
		t.Errorf("got %v", m.Cmd)
	}
	if len(m.Notes) != 0 {
		t.Errorf("notes %v", m.Notes)
	}
}

func TestCommandsFullNameWins(t *testing.T) {
	c := parse(t, `
  gmail: {model: m}
  claude-gmail: {account: gmail, account_models: true}
`)
	m := Commands(c, reserved)
	if m.Cmd["gmail"] != "ay-gmail" || m.Cmd["claude-gmail"] != "ay-claude-gmail" {
		t.Errorf("got %v", m.Cmd)
	}
	if len(m.Notes) != 1 || m.Notes[0] != "profile claude-gmail is ay-claude-gmail: ay-gmail, profile gmail has it" {
		t.Errorf("notes %q", m.Notes)
	}
}

func TestCommandsFallbackClashesAgain(t *testing.T) {
	// claude-claude-x shortens to ay-claude-x, the full name of claude-x
	// once profile x takes ay-x
	c := parse(t, `
  x: {model: m}
  claude-x: {account: x, account_models: true}
  claude-claude-x: {account: x, account_models: true}
`)
	m := Commands(c, reserved)
	want := map[string]string{"x": "ay-x", "claude-x": "ay-claude-x", "claude-claude-x": "ay-claude-claude-x"}
	if !reflect.DeepEqual(m.Cmd, want) {
		t.Errorf("got %v, notes %v", m.Cmd, m.Notes)
	}
}

func TestCommandsSkipsSubcommandsAndCase(t *testing.T) {
	c := parse(t, `
  list: {model: m}
  claude-links: {account: x, account_models: true}
  Home: {model: m}
  home: {model: m}
`)
	m := Commands(c, reserved)
	want := map[string]string{"claude-links": "ay-claude-links", "Home": "ay-Home"}
	if !reflect.DeepEqual(m.Cmd, want) {
		t.Errorf("got %v", m.Cmd)
	}
	notes := strings.Join(m.Notes, "\n")
	for _, s := range []string{
		"profile list has no command: ay-list is an ay command",
		"profile claude-links is ay-claude-links: ay-links, ay links is an ay command",
		"profile home has no command: ay-home is profile Home's",
	} {
		if !strings.Contains(notes, s) {
			t.Errorf("missing %q in\n%s", s, notes)
		}
	}
}

// bin makes a dir holding a fake ay binary
func bin(t *testing.T) (Dir, string) {
	t.Helper()
	dir := t.TempDir()
	self := filepath.Join(dir, "ay")
	os.WriteFile(self, []byte("#!/bin/sh\n"), 0o755)
	return Dir{Path: dir, Self: self}, dir
}

func kinds(acts []Action) map[string]Kind {
	out := map[string]Kind{}
	for _, a := range acts {
		out[a.Name] = a.Kind
	}
	return out
}

func readlink(t *testing.T, p string) string {
	t.Helper()
	s, err := os.Readlink(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPlanCreateKeepUpdateStale(t *testing.T) {
	d, dir := bin(t)
	other := filepath.Join(t.TempDir(), "ay")
	os.WriteFile(other, []byte("old ay"), 0o755)
	os.Symlink("ay", filepath.Join(dir, "ay-keep"))
	os.Symlink(other, filepath.Join(dir, "ay-moved"))
	os.Symlink("ay", filepath.Join(dir, "ay-gone"))
	// a dangling link to a binary named ay is still ours
	os.Symlink("/nowhere/ay", filepath.Join(dir, "ay-dangling"))

	acts, err := d.Plan([]string{"ay-new", "ay-keep", "ay-moved"}, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Kind{"ay-new": Create, "ay-keep": Keep, "ay-moved": Update, "ay-gone": Remove, "ay-dangling": Remove}
	if got := kinds(acts); !reflect.DeepEqual(got, want) {
		t.Fatalf("plan %v", got)
	}
	if err := d.Apply(acts); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"ay-new", "ay-keep", "ay-moved"} {
		if got := readlink(t, filepath.Join(dir, n)); got != "ay" {
			t.Errorf("%s -> %s", n, got)
		}
	}
	for _, n := range []string{"ay-gone", "ay-dangling"} {
		if _, err := os.Lstat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Errorf("%s still there", n)
		}
	}
	if data, _ := os.ReadFile(other); string(data) != "old ay" {
		t.Error("the other ay binary changed")
	}
	again, _ := d.Plan([]string{"ay-new", "ay-keep", "ay-moved"}, true)
	for _, a := range again {
		if a.Kind != Keep {
			t.Errorf("second plan: %+v", a)
		}
	}
}

func TestPlanLeavesOtherFilesAlone(t *testing.T) {
	d, dir := bin(t)
	os.WriteFile(filepath.Join(dir, "ay-gateway"), []byte("tool"), 0o755)
	tool := filepath.Join(t.TempDir(), "watch")
	os.WriteFile(tool, []byte("tool"), 0o755)
	os.Symlink(tool, filepath.Join(dir, "ay-watch"))
	os.Mkdir(filepath.Join(dir, "ay-dir"), 0o755)

	acts, err := d.Plan([]string{"ay-gateway", "ay-watch", "ay-dir"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(acts) != 3 {
		t.Fatalf("plan %+v", acts)
	}
	for _, a := range acts {
		if a.Kind != Conflict || a.Why == "" {
			t.Errorf("%+v", a)
		}
	}
	if err := d.Apply(acts); err != nil {
		t.Fatal(err)
	}
	// --remove (nothing wanted) never touches them either
	acts, _ = d.Plan(nil, true)
	if len(acts) != 0 {
		t.Errorf("remove plan %+v", acts)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "ay-gateway")); string(data) != "tool" {
		t.Error("ay-gateway changed")
	}
	if readlink(t, filepath.Join(dir, "ay-watch")) != tool {
		t.Error("ay-watch changed")
	}
	removed, skipped, err := d.Remove([]string{"ay-gateway", "ay-watch", "ay-missing"})
	if err != nil || len(removed) != 0 || len(skipped) != 2 {
		t.Errorf("Remove: %v %v %v", removed, skipped, err)
	}
}

func TestPlanConflictWithToolOnPath(t *testing.T) {
	d, _ := bin(t)
	elsewhere := t.TempDir()
	os.WriteFile(filepath.Join(elsewhere, "ay-gateway"), []byte("tool"), 0o755)
	d.Search = "/nonexistent:" + elsewhere + ":" + d.Path
	acts, _ := d.Plan([]string{"ay-gateway", "ay-home"}, false)
	if got := kinds(acts); got["ay-gateway"] != Conflict || got["ay-home"] != Create {
		t.Errorf("plan %v", got)
	}
	if !strings.Contains(acts[0].Why, "on PATH at "+filepath.Join(elsewhere, "ay-gateway")) {
		t.Errorf("why %q", acts[0].Why)
	}
}

func TestTargetIsAbsoluteWhenTheDirHasNoAy(t *testing.T) {
	d, _ := bin(t)
	d.Path = t.TempDir()
	acts, err := d.Plan([]string{"ay-home"}, false)
	if err != nil || acts[0].Target != d.Self {
		t.Fatalf("%+v %v", acts, err)
	}
	if err := d.Apply(acts); err != nil {
		t.Fatal(err)
	}
	if !d.Ours(filepath.Join(d.Path, "ay-home")) {
		t.Error("the link is not ours")
	}
	if _, err := (Dir{Path: filepath.Join(d.Path, "missing"), Self: d.Self}).Plan(nil, true); err == nil {
		t.Error("missing dir planned")
	}
}

func TestOursNeedsAySymlink(t *testing.T) {
	d, dir := bin(t)
	renamed := filepath.Join(dir, "ay-renamed")
	os.Symlink(d.Self, renamed)
	viaOther := filepath.Join(dir, "ay-via")
	// a link to a link to this ay, through a name that is not ay
	os.Symlink("ay-renamed", viaOther)
	if !d.Ours(renamed) || !d.Ours(viaOther) {
		t.Error("links to the running ay are ours")
	}
	if d.Ours(d.Self) {
		t.Error("the binary itself is not a link")
	}
}
