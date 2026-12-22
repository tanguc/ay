package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/links"
)

const linksUsage = "usage: ay links [--dry-run] [--remove] [--strict]"

// dispatch runs a link named ay-<name> as ay <name>. The name is always a
// profile, never a subcommand: ay links makes no link for those.
func (a *app) dispatch(argv0 string, args []string) int {
	name, ok := strings.CutPrefix(filepath.Base(argv0), links.Prefix)
	if !ok || name == "" {
		return a.main(args)
	}
	c, err := a.load()
	if err != nil {
		return a.finish(err)
	}
	if _, ok := c.ResolveProfile(name); !ok {
		return a.finish(config.Usagef("%s: no profile %s or claude-%s (profiles: %s); ay links removes commands whose profile is gone",
			filepath.Base(argv0), name, name, profileList(c)))
	}
	return a.finish(a.runNamed(name, args))
}

func (a *app) linkDir(c *config.Config) (links.Dir, error) {
	if a.exe == "" {
		return links.Dir{}, errors.New("cannot tell where the ay binary is; set links_dir in the config")
	}
	self, err := filepath.Abs(a.exe)
	if err != nil {
		return links.Dir{}, err
	}
	dir := c.LinksDir
	if dir == "" {
		dir = filepath.Dir(self)
	}
	return links.Dir{Path: dir, Self: self, Search: a.env["PATH"]}, nil
}

func onPath(dir, search string) bool {
	for _, d := range filepath.SplitList(search) {
		if d != "" && filepath.Clean(d) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

func (a *app) linksCmd(args []string) error {
	var dry, remove, strict bool
	for _, arg := range args {
		switch arg {
		case "--dry-run", "-n":
			dry = true
		case "--remove":
			remove = true
		case "--strict":
			strict = true
		default:
			return config.Usagef("%s", linksUsage)
		}
	}
	c, err := a.load()
	if err != nil {
		return err
	}
	d, err := a.linkDir(c)
	if err != nil {
		return err
	}
	m := links.Commands(c, reserved)
	want := m.Names()
	if remove {
		want = nil
	} else {
		for _, n := range m.Notes {
			fmt.Fprintf(a.stdout, "note %s\n", n)
		}
	}
	acts, err := d.Plan(want, true)
	if err != nil {
		return err
	}
	profiles := m.Profiles()
	verb := map[links.Kind]string{links.Create: "created", links.Update: "updated", links.Remove: "removed"}
	if dry {
		verb = map[links.Kind]string{links.Create: "would create", links.Update: "would update", links.Remove: "would remove"}
	}
	n := map[links.Kind]int{}
	for _, act := range acts {
		n[act.Kind]++
		switch act.Kind {
		case links.Create:
			fmt.Fprintf(a.stdout, "%s %s -> %s (profile %s)\n", verb[act.Kind], act.Name, act.Target, profiles[act.Name])
		case links.Update:
			fmt.Fprintf(a.stdout, "%s %s -> %s, was %s\n", verb[act.Kind], act.Name, act.Target, act.Old)
		case links.Remove:
			why := "no profile has this command"
			if remove {
				why = "--remove"
			}
			fmt.Fprintf(a.stdout, "%s %s (%s)\n", verb[act.Kind], act.Name, why)
		case links.Conflict:
			fmt.Fprintf(a.stderr, "ay: skipped %s: %s\n", act.Name, act.Why)
		}
	}
	if !dry {
		if err := d.Apply(acts); err != nil {
			return err
		}
	}
	fmt.Fprintf(a.stdout, "%s: %d created, %d updated, %d removed, %d unchanged, %d skipped\n",
		d.Path, n[links.Create], n[links.Update], n[links.Remove], n[links.Keep], n[links.Conflict])
	if !remove && !onPath(d.Path, a.env["PATH"]) {
		fmt.Fprintf(a.stdout, "note %s is not on PATH; the ay-* commands work once it is\n", d.Path)
	}
	if strict && n[links.Conflict] > 0 {
		return fmt.Errorf("%d command(s) skipped, see above", n[links.Conflict])
	}
	return nil
}

// linkProfile makes the command of one profile, for ay login. It returns
// the command, or "" after saying why there is none.
func (a *app) linkProfile(c *config.Config, account, profile string) string {
	m := links.Commands(c, reserved)
	name := m.Cmd[profile]
	if name == "" {
		for _, n := range m.Notes {
			if strings.HasPrefix(n, "profile "+profile+" ") {
				fmt.Fprintf(a.stdout, "%s: %s\n", account, n)
			}
		}
		return ""
	}
	d, err := a.linkDir(c)
	if err == nil {
		var acts []links.Action
		if acts, err = d.Plan([]string{name}, false); err == nil {
			act := acts[0]
			switch act.Kind {
			case links.Keep:
				return name
			case links.Conflict:
				fmt.Fprintf(a.stdout, "%s: no %s command: %s\n", account, name, act.Why)
				return ""
			}
			if err = d.Apply(acts); err == nil {
				fmt.Fprintf(a.stdout, "%s: command %s linked in %s\n", account, name, d.Path)
				if !onPath(d.Path, a.env["PATH"]) {
					fmt.Fprintf(a.stdout, "%s: %s is not on PATH yet\n", account, d.Path)
				}
				return name
			}
		}
	}
	fmt.Fprintf(a.stdout, "%s: no %s command: %v\n", account, name, err)
	return ""
}

// unlinkProfile removes the command of a profile ay logout removed; c is
// the config from before.
func (a *app) unlinkProfile(c *config.Config, account, profile string) {
	name := links.Commands(c, reserved).Cmd[profile]
	if name == "" {
		return
	}
	d, err := a.linkDir(c)
	if err != nil {
		return
	}
	removed, skipped, err := d.Remove([]string{name})
	for _, r := range removed {
		if err == nil {
			fmt.Fprintf(a.stdout, "%s: command %s removed\n", account, r)
		}
	}
	for _, s := range skipped {
		fmt.Fprintf(a.stdout, "%s: left %s alone, it is not an ay link\n", account, s.Path)
	}
	if err != nil {
		fmt.Fprintf(a.stdout, "%s: %v\n", account, err)
	}
}

// doctorLinks notes missing, stale and blocked commands; none of it fails.
func (a *app) doctorLinks(c *config.Config) {
	d, err := a.linkDir(c)
	if err != nil {
		fmt.Fprintf(a.stdout, "note links: %v\n", err)
		return
	}
	m := links.Commands(c, reserved)
	acts, err := d.Plan(m.Names(), true)
	if err != nil {
		fmt.Fprintf(a.stdout, "note links: %v\n", err)
		return
	}
	todo := 0
	for _, act := range acts {
		switch act.Kind {
		case links.Create:
			fmt.Fprintf(a.stdout, "note links: %s is missing in %s\n", act.Name, d.Path)
		case links.Update:
			fmt.Fprintf(a.stdout, "note links: %s points to %s, not %s\n", act.Name, act.Old, act.Target)
		case links.Remove:
			fmt.Fprintf(a.stdout, "note links: %s is stale, no profile has this command\n", act.Name)
		case links.Conflict:
			fmt.Fprintf(a.stdout, "note links: no %s command: %s\n", act.Name, act.Why)
			continue
		default:
			continue
		}
		todo++
	}
	switch {
	case todo > 0:
		fmt.Fprintf(a.stdout, "note links: run ay links to fix %d command(s)\n", todo)
	case len(acts) > 0:
		fmt.Fprintf(a.stdout, "ok   commands in %s\n", d.Path)
	}
	if len(acts) > 0 && !onPath(d.Path, a.env["PATH"]) {
		fmt.Fprintf(a.stdout, "note links: %s is not on PATH\n", d.Path)
	}
}
