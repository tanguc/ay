// Package links maps profiles to ay-<name> commands and keeps the
// symlinks for them in a bin dir. A link is only ever a symlink to an ay
// binary: ay never writes over a regular file or a link to something else.
package links

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tanguc/ay/internal/config"
)

// Prefix starts every command name.
const Prefix = "ay-"

// Map is the command each profile gets. Profiles missing from Cmd have
// none; Notes says why, and which profiles kept their full name.
type Map struct {
	Cmd   map[string]string // profile -> ay-<name>
	Notes []string
}

// Profiles returns the profile each command runs.
func (m Map) Profiles() map[string]string {
	out := make(map[string]string, len(m.Cmd))
	for p, c := range m.Cmd {
		out[c] = p
	}
	return out
}

// Names returns the command names, sorted.
func (m Map) Names() []string {
	out := make([]string, 0, len(m.Cmd))
	for _, c := range m.Cmd {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// short is the name a claude-<x> account profile is shortened to.
func short(c *config.Config, name string) string {
	p := c.Profiles[name]
	x, ok := strings.CutPrefix(name, "claude-")
	if !ok || x == "" || p == nil || p.Account == "" {
		return ""
	}
	return x
}

// Commands names the command of every profile: claude-<x> with an account
// is ay-<x>, any other profile ay-<profile>. When two would share a name
// (macOS file names ignore case, so names are compared that way), the one
// that is not shortened wins and the other keeps its full name. A name
// that is an ay subcommand is never used.
func Commands(c *config.Config, reserved []string) Map {
	type claim struct {
		profile string
		full    bool // ay-<profile>, not shortened
	}
	cmd := map[string]string{}
	shortened := map[string]bool{}
	for _, n := range c.ProfileNames() {
		if x := short(c, n); x != "" {
			cmd[n], shortened[n] = Prefix+x, true
		} else {
			cmd[n] = Prefix + n
		}
	}
	held := map[string]bool{}
	for _, r := range reserved {
		held[strings.ToLower(Prefix+r)] = true
	}
	var notes []string
	// a shortened profile that loses goes back to its full name, which can
	// clash again (claude-claude-x is ay-claude-x), so repeat until settled
	for {
		groups := map[string][]claim{}
		for _, n := range c.ProfileNames() {
			if name, ok := cmd[n]; ok {
				k := strings.ToLower(name)
				groups[k] = append(groups[k], claim{n, !shortened[n]})
			}
		}
		changed := false
		for _, k := range sortedKeys(groups) {
			g := groups[k]
			winner := ""
			if !held[k] {
				winner = g[0].profile
				for _, cl := range g {
					if cl.full {
						winner = cl.profile
						break
					}
				}
			}
			for _, cl := range g {
				if cl.profile == winner {
					continue
				}
				changed = true
				taken := cmd[cl.profile]
				if shortened[cl.profile] {
					shortened[cl.profile] = false
					cmd[cl.profile] = Prefix + cl.profile
					why := "profile " + winner + " has it"
					if winner == "" {
						why = "ay " + strings.TrimPrefix(taken, Prefix) + " is an ay command"
					}
					notes = append(notes, fmt.Sprintf("profile %s is %s: %s, %s", cl.profile, cmd[cl.profile], taken, why))
					continue
				}
				delete(cmd, cl.profile)
				if winner == "" {
					notes = append(notes, fmt.Sprintf("profile %s has no command: %s is an ay command", cl.profile, taken))
				} else {
					notes = append(notes, fmt.Sprintf("profile %s has no command: %s is profile %s's", cl.profile, taken, winner))
				}
			}
		}
		if !changed {
			break
		}
	}
	sort.Strings(notes)
	return Map{Cmd: cmd, Notes: notes}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Kind is what a plan does to one link.
type Kind int

const (
	Keep     Kind = iota // already a link to the right ay
	Create               // no file of that name yet
	Update               // an ay link with another target
	Remove               // an ay link no profile maps to, or --remove
	Conflict             // a file that is not ours: left alone
)

type Action struct {
	Kind   Kind
	Name   string // ay-<name>
	Path   string
	Target string // what the link points to after Apply
	Old    string // the current target, for Update and Remove
	Why    string // for Conflict
}

// Dir is a links dir and the ay binary its links point to.
type Dir struct {
	Path string // the dir, absolute
	Self string // the running ay binary, absolute
	// Search is $PATH: an ay-<name> found there that is not ours is a
	// conflict too, a link would hide it or be hidden by it
	Search string
}

// Target is what new links point to: ay, relative, when the dir holds
// this binary under that name (it survives an upgrade that replaces the
// file), else the binary's path.
func (d Dir) Target() string {
	if same(filepath.Join(d.Path, "ay"), d.Self) {
		return "ay"
	}
	return d.Self
}

func same(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// Ours says whether path is a symlink to an ay binary: one named ay, or
// the running one.
func (d Dir) Ours(path string) bool {
	st, err := os.Lstat(path)
	if err != nil || st.Mode()&fs.ModeSymlink == 0 {
		return false
	}
	t, err := os.Readlink(path)
	if err != nil {
		return false
	}
	if filepath.Base(t) == "ay" || same(path, d.Self) {
		return true
	}
	r, err := filepath.EvalSymlinks(path)
	return err == nil && filepath.Base(r) == "ay"
}

// ErrNoDir is returned by Plan when the links dir does not exist.
var ErrNoDir = errors.New("links dir does not exist")

// Plan says what to do so that want (command names) are links to ay.
// With prune, ay links in the dir that are not in want are removed.
func (d Dir) Plan(want []string, prune bool) ([]Action, error) {
	st, err := os.Stat(d.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: %w", d.Path, ErrNoDir)
		}
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", d.Path)
	}
	target := d.Target()
	var acts []Action
	for _, name := range want {
		if !strings.HasPrefix(name, Prefix) || strings.ContainsRune(name, '/') {
			return nil, fmt.Errorf("bad command name %q", name)
		}
		p := filepath.Join(d.Path, name)
		a := Action{Name: name, Path: p, Target: target}
		fi, err := os.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			a.Kind = Create
			if other := d.onPath(name); other != "" {
				a.Kind, a.Why = Conflict, "another "+name+" is on PATH at "+other
			}
		case err != nil:
			a.Kind, a.Why = Conflict, err.Error()
		case d.Ours(p):
			a.Old, _ = os.Readlink(p)
			a.Kind = Keep
			if a.Old != target {
				a.Kind = Update
			}
		case fi.Mode()&fs.ModeSymlink != 0:
			t, _ := os.Readlink(p)
			a.Kind, a.Why = Conflict, p+" links to "+t+", not to ay"
		case fi.IsDir():
			a.Kind, a.Why = Conflict, p+" is a directory"
		default:
			a.Kind, a.Why = Conflict, p+" is a regular file, not an ay link"
		}
		acts = append(acts, a)
	}
	if !prune {
		return acts, nil
	}
	ents, err := os.ReadDir(d.Path)
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(name, Prefix) || wanted(want, name) {
			continue
		}
		p := filepath.Join(d.Path, name)
		if !d.Ours(p) {
			continue
		}
		old, _ := os.Readlink(p)
		acts = append(acts, Action{Kind: Remove, Name: name, Path: p, Old: old})
	}
	return acts, nil
}

// wanted compares without case: on macOS ay-Foo and ay-foo are one file.
func wanted(want []string, name string) bool {
	for _, w := range want {
		if strings.EqualFold(w, name) {
			return true
		}
	}
	return false
}

// onPath is an ay-<name> outside the links dir that is not ours.
func (d Dir) onPath(name string) string {
	for _, dir := range filepath.SplitList(d.Search) {
		if dir == "" || !filepath.IsAbs(dir) || sameDir(dir, d.Path) {
			continue
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); err == nil && !d.Ours(p) {
			return p
		}
	}
	return ""
}

func sameDir(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b) || same(a, b)
}

// Apply carries out a plan. It checks each link again right before
// changing it, so a file that appeared meanwhile is left alone.
func (d Dir) Apply(acts []Action) error {
	var errs []error
	for _, a := range acts {
		var err error
		switch a.Kind {
		case Create:
			err = os.Symlink(a.Target, a.Path)
		case Update:
			err = d.replace(a)
		case Remove:
			if !d.Ours(a.Path) {
				err = errors.New("no longer an ay link, left alone")
				break
			}
			err = os.Remove(a.Path)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.Name, err))
		}
	}
	return errors.Join(errs...)
}

// replace swaps the link through a temporary one and a rename, so the
// command never goes missing.
func (d Dir) replace(a Action) error {
	if !d.Ours(a.Path) {
		return errors.New("no longer an ay link, left alone")
	}
	tmp := filepath.Join(d.Path, fmt.Sprintf(".%s.ay-tmp-%d", a.Name, os.Getpid()))
	os.Remove(tmp)
	if err := os.Symlink(a.Target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, a.Path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Remove removes the named links when they are ours; others are skipped
// and returned as conflicts.
func (d Dir) Remove(names []string) (removed []string, skipped []Action, err error) {
	var acts []Action
	for _, n := range names {
		p := filepath.Join(d.Path, n)
		if _, e := os.Lstat(p); e != nil {
			continue
		}
		if !d.Ours(p) {
			skipped = append(skipped, Action{Kind: Conflict, Name: n, Path: p, Why: p + " is not an ay link"})
			continue
		}
		acts = append(acts, Action{Kind: Remove, Name: n, Path: p})
		removed = append(removed, n)
	}
	return removed, skipped, d.Apply(acts)
}
