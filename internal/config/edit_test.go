package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const editSrc = `# my ay config
version: 1
claude_models: {opus: claude-opus-5-5, sonnet: claude-sonnet-5-5, haiku: claude-haiku-5-5}

gateways:
  main:
    url: http://127.0.0.1:1
    config: /gw.yaml # local gateway
accounts:
  work: {provider: claude, gateway: main, email: me@example.com}
profiles:
  # keep me
  glm:
    model: zai/glm-5.2
`

func TestPutProfileKeepsComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(editSrc), 0o640)
	sum := strings.Repeat("ab", 32)
	if err := PutProfile(path, "/home/test", "claude-work", NewAccountProfile("work", sum, "")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"# my ay config", "# local gateway", "# keep me", "# written by ay login work", "key_sha256: " + sum} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
	c, err := Load(path, "/home/test")
	if err != nil {
		t.Fatal(err)
	}
	p := c.Profiles["claude-work"]
	if p == nil || p.Account != "work" || p.KeySHA256 != sum || p.Models.Main != "{opus}" || c.Profiles["glm"] == nil {
		t.Fatalf("profiles %+v", c.Profiles)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", st.Mode())
	}

	// replace in place, then delete
	other := strings.Repeat("cd", 32)
	if err := PutProfile(path, "/home/test", "claude-work", NewAccountProfile("work", other, "AY_KEY_WORK")); err != nil {
		t.Fatal(err)
	}
	c, _ = Load(path, "/home/test")
	if p := c.Profiles["claude-work"]; p.KeySHA256 != other || p.KeyEnv != "AY_KEY_WORK" {
		t.Errorf("not replaced: %+v", p)
	}
	if ok, err := RemoveProfile(path, "/home/test", "claude-work"); !ok || err != nil {
		t.Fatalf("delete %v %v", ok, err)
	}
	if ok, _ := RemoveProfile(path, "/home/test", "claude-work"); ok {
		t.Error("deleted twice")
	}
	c, _ = Load(path, "/home/test")
	if c.Profiles["claude-work"] != nil || c.Profiles["glm"] == nil {
		t.Errorf("profiles %v", c.Profiles)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".ay-config-*")); len(left) > 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestPutProfileNoProfilesKeyAndSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.yaml")
	link := filepath.Join(dir, "config.yaml")
	src := strings.Split(editSrc, "profiles:")[0]
	os.WriteFile(real, []byte(src), 0o600)
	os.Symlink(real, link)
	if err := PutProfile(link, "/home/test", "claude-work", NewAccountProfile("work", "", "")); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink replaced by a file")
	}
	c, err := Load(link, "/home/test")
	if err != nil || c.Profiles["claude-work"] == nil {
		t.Fatalf("%v %v", c, err)
	}
}

func TestPutProfileRefusesInvalidResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(path, []byte(editSrc), 0o600)
	err := PutProfile(path, "/home/test", "claude-nobody", NewAccountProfile("nobody", "", ""))
	if err == nil || !strings.Contains(err.Error(), "would not load") {
		t.Fatalf("err %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != editSrc {
		t.Error("file changed")
	}
}

func TestKeySHA256Validation(t *testing.T) {
	src := editSrc + "  pinned: {account: work, account_models: true, key_sha256: ABC}\n"
	if _, err := Parse([]byte(src), "/home/test"); err == nil || !strings.Contains(err.Error(), "key_sha256") {
		t.Errorf("err %v", err)
	}
}

func TestCustomProfileKeepsItsKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(path, []byte(editSrc+"  claude-work: {account: work, account_models: true, label: Work}\n"), 0o600)
	sum := strings.Repeat("ab", 32)
	if err := SetProfileKey(path, "/home/test", "claude-work", sum, ""); err != nil {
		t.Fatal(err)
	}
	c, _ := Load(path, "/home/test")
	if p := c.Profiles["claude-work"]; p.KeySHA256 != sum || p.Label != "Work" || !p.AccountModels {
		t.Fatalf("profile %+v", p)
	}
	deleted, err := RemoveProfile(path, "/home/test", "claude-work")
	if err != nil || deleted {
		t.Fatalf("deleted %v err %v", deleted, err)
	}
	c, _ = Load(path, "/home/test")
	if p := c.Profiles["claude-work"]; p == nil || p.KeySHA256 != "" || p.Label != "Work" {
		t.Errorf("profile %+v", p)
	}
}
