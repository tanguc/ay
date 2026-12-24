// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeClaude(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestVersionLess(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"2.1.353", "2.1.354", true},
		{"2.1.354", "2.1.354", false},
		{"2.1.1000", "2.1.354", false},
		{"2.1.99", "2.1.354", true},
		{"1.9.999", "2.0.0", true},
		{"3.0.0", "2.1.354", false},
	} {
		if got := versionLess(tc.a, tc.b); got != tc.want {
			t.Errorf("versionLess(%s, %s) = %v", tc.a, tc.b, got)
		}
	}
}

func TestCheckClaudeCacheFollowsTheBinary(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "bin", "claude")
	os.MkdirAll(filepath.Dir(link), 0o755)
	env := map[string]string{"PATH": filepath.Dir(link)}
	cache := filepath.Join(dir, "cache", "v.json")
	check := func(want string) {
		t.Helper()
		c, err := CheckClaude(env, dir, "2.1.354", cache)
		if err != nil || c.Version != want {
			t.Fatalf("got %q %v, want %s", c.Version, err, want)
		}
	}
	// the native install: a symlink into a directory of versions
	one, two := filepath.Join(dir, "versions", "one"), filepath.Join(dir, "versions", "two")
	fakeClaude(t, one, "echo 2.1.354")
	fakeClaude(t, two, "echo 2.1.355")
	os.Symlink(one, link)
	check("2.1.354")
	os.Remove(link)
	os.Symlink(two, link)
	check("2.1.355")

	// replaced in place, same size, new mtime
	fakeClaude(t, two, "echo 2.1.356")
	os.Chtimes(two, time.Now(), time.Now().Add(time.Minute))
	check("2.1.356")
}

func TestCheckClaudeRereadsACachedOldVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	ver := filepath.Join(dir, "ver")
	// a launcher script: updating what it starts leaves the script unchanged
	fakeClaude(t, path, "read v <"+ver+"; echo $v")
	env := map[string]string{"PATH": dir}
	cache := filepath.Join(dir, "cache.json")
	os.WriteFile(ver, []byte("2.1.300\n"), 0o600)
	if _, err := CheckClaude(env, dir, "2.1.354", cache); err == nil || !strings.Contains(err.Error(), "2.1.300 is too old") {
		t.Fatalf("err %v", err)
	}
	os.WriteFile(ver, []byte("2.1.356\n"), 0o600)
	if c, err := CheckClaude(env, dir, "2.1.354", cache); err != nil || c.Version != "2.1.356" {
		t.Errorf("after the update: %q %v", c.Version, err)
	}
}

func TestCheckClaudeSurvivesABadCache(t *testing.T) {
	dir := t.TempDir()
	fakeClaude(t, filepath.Join(dir, "claude"), "echo 2.1.354")
	env := map[string]string{"PATH": dir}
	garbage := filepath.Join(dir, "garbage.json")
	os.WriteFile(garbage, []byte("{"), 0o600)
	// the last one cannot be created: its parent is a file
	for _, cache := range []string{"", garbage, filepath.Join(dir, "claude", "x.json")} {
		if c, err := CheckClaude(env, dir, "2.1.354", cache); err != nil || c.Version != "2.1.354" {
			t.Errorf("cache %q: %q %v", cache, c.Version, err)
		}
	}
}

func TestCheckClaudeInLocalBinButNotOnPath(t *testing.T) {
	home := t.TempDir()
	fakeClaude(t, filepath.Join(home, ".local", "bin", "claude"), "echo 2.1.354")
	_, err := CheckClaude(map[string]string{"PATH": "/nonexistent"}, home, "2.1.354", "")
	if err == nil || !strings.Contains(err.Error(), "add that directory to PATH") || strings.Contains(err.Error(), "install") {
		t.Errorf("err %v", err)
	}
}
