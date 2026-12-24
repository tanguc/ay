// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package statusline

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"bytes"

	"github.com/tanguc/ay/internal/config"
)

// Places is where Claude Code reads its settings.
type Places struct {
	Home, Cwd string
	Config    string // CLAUDE_CONFIG_DIR, empty for ~/.claude
	Managed   []string
}

// ManagedDirs hold an organization's settings on macOS and Linux.
var ManagedDirs = []string{"/Library/Application Support/ClaudeCode", "/etc/claude-code", "/Library/Managed Preferences"}

// Theirs is a status line that is there already.
type Theirs struct {
	Scope string // managed, local, project or user; empty for none
	Tool  string // its name when ay knows it
	// command stays in here: it can hold a key
	command string
}

func (t Theirs) Is() bool { return t.Scope != "" }

// Managed lines win over everything, --settings included.
func (t Theirs) Managed() bool { return t.Scope == "managed" }

// tools are recognized by a word in the command.
var tools = []struct{ word, name string }{
	{"ccstatusline", "ccstatusline"},
	{"claude-powerline", "claude-powerline"},
	{"ccometixline", "CCometixLine"},
	{"ccline", "CCometixLine"},
	{"claude-hud", "claude-hud"},
	{"ccusage", "ccusage"},
	{"starship", "starship"},
	{"oh-my-posh", "oh-my-posh"},
}

// Find looks for a status line in every scope, the one Claude Code would
// use first. An error is a file that cannot be read or parsed: nobody can
// say then what the user has.
func Find(p Places) (Theirs, error) {
	for _, dir := range p.Managed {
		files, _ := filepath.Glob(filepath.Join(dir, "managed-settings.d", "*.json"))
		for _, f := range append(files, filepath.Join(dir, "managed-settings.json")) {
			if t, err := in(f, "managed"); err != nil || t.Is() {
				return t, err
			}
		}
		// an MDM profile, usually binary: the key's name in it is enough
		plists, _ := filepath.Glob(filepath.Join(dir, "*", "com.anthropic.claudecode.plist"))
		for _, f := range append(plists, filepath.Join(dir, "com.anthropic.claudecode.plist")) {
			b, err := readFile(f, 4<<20)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return Theirs{}, err
			}
			if bytes.Contains(b, []byte("statusLine")) {
				return Theirs{Scope: "managed"}, nil
			}
		}
	}
	roots := projectDirs(p.Cwd)
	user := p.Config
	if user == "" {
		user = filepath.Join(p.Home, ".claude")
	}
	for _, x := range []struct{ scope, file string }{{"local", "settings.local.json"}, {"project", "settings.json"}} {
		for _, r := range roots {
			dir := filepath.Join(r, ".claude")
			// in the home folder these are the user's own settings
			if x.scope == "project" && dir == filepath.Clean(user) {
				continue
			}
			if t, err := in(filepath.Join(dir, x.file), x.scope); err != nil || t.Is() {
				return t, err
			}
		}
	}
	return in(filepath.Join(user, "settings.json"), "user")
}

// projectDirs are the folders whose .claude counts: where Claude Code
// starts, the root of the repository, and for a worktree the main checkout.
func projectDirs(cwd string) []string {
	if !filepath.IsAbs(cwd) {
		return nil
	}
	cwd = filepath.Clean(cwd)
	out := []string{cwd}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		git := filepath.Join(dir, ".git")
		if to, ok := strings.CutPrefix(strings.TrimSpace(readSmall(git)), "gitdir: "); ok {
			out = append(out, dir)
			if main, _, ok := strings.Cut(to, "/.git/worktrees/"); ok && filepath.IsAbs(main) {
				out = append(out, main)
			}
			break
		}
		if readSmall(filepath.Join(git, "HEAD")) != "" {
			out = append(out, dir)
			break
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func in(file, scope string) (Theirs, error) {
	b, err := readFile(file, 8<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return Theirs{}, nil
	}
	if err != nil {
		return Theirs{}, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return Theirs{}, nil
	}
	has, cmd, err := lineIn(b)
	if err != nil {
		return Theirs{}, errors.New(file + " is not valid JSON")
	}
	if !has {
		return Theirs{}, nil
	}
	t := Theirs{Scope: scope, command: cmd}
	for _, x := range tools {
		if strings.Contains(strings.ToLower(cmd), x.word) {
			t.Tool = x.name
			break
		}
	}
	return t, nil
}

func lineIn(b []byte) (has bool, command string, err error) {
	var s map[string]json.RawMessage
	if err := json.Unmarshal(b, &s); err != nil {
		return false, "", err
	}
	raw, ok := s["statusLine"]
	if !ok || string(raw) == "null" {
		return false, "", nil
	}
	var line struct {
		Command string `json:"command"`
	}
	json.Unmarshal(raw, &line)
	return true, line.Command, nil
}

// Imported is what ay could take over from another tool.
type Imported struct {
	Items     []string
	Separator *string
	Left      []string // their items ay has none for
}

// what an item of ccstatusline is here
var ccItems = map[string]string{
	"model":                     "model",
	"context-length":            "context",
	"context-window":            "context",
	"context-percentage":        "context",
	"context-percentage-usable": "context",
	"session-cost":              "cost",
	"current-working-dir":       "directory",
	"git-branch":                "branch",
	"thinking-effort":           "effort",
	"claude-account-email":      "account",
}

// ImportCC reads the config of ccstatusline and changes nothing in it.
// Custom commands are named in Left, never run.
func ImportCC(home string) (*Imported, error) {
	b, err := readFile(filepath.Join(home, ".config", "ccstatusline", "settings.json"), 1<<20)
	if err != nil {
		return nil, err
	}
	var s struct {
		Lines     json.RawMessage `json:"lines"`
		Separator string          `json:"defaultSeparator"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, errors.New("the ccstatusline config is not valid JSON")
	}
	type widget struct {
		Type string `json:"type"`
		Char string `json:"character"`
	}
	var lines [][]widget
	if json.Unmarshal(s.Lines, &lines) != nil {
		// the first version had a single line
		var one []widget
		if json.Unmarshal(s.Lines, &one) != nil {
			return nil, errors.New("the ccstatusline config has no lines ay can read")
		}
		lines = [][]widget{one}
	}
	out := &Imported{}
	sep := s.Separator
	for _, l := range lines {
		for _, w := range l {
			switch it := ccItems[w.Type]; {
			case w.Type == "separator":
				if sep == "" {
					if sep = w.Char; sep == "" {
						sep = "|"
					}
				}
			case w.Type == "flex-separator" || w.Type == "":
			case it == "":
				if t := printable(w.Type); t != "" && len(t) <= 40 && !slices.Contains(out.Left, t) {
					out.Left = append(out.Left, t)
				}
			case !slices.Contains(out.Items, it):
				out.Items = append(out.Items, it)
			}
		}
	}
	// what they did not have, and the reason to have ay's line
	if !slices.Contains(out.Items, "account") {
		out.Items = append([]string{"account"}, out.Items...)
	}
	if t := strings.TrimSpace(sep); t != "" {
		t = " " + t + " "
		if config.CheckSeparator(t) == nil {
			out.Separator = &t
		}
	}
	return out, nil
}
