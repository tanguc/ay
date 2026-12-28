// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/sys/unix"

	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/launch"
	"github.com/tanguc/ay/internal/report"
	"github.com/tanguc/ay/internal/upgrade"
)

const (
	upgradeUsage   = "usage: ay upgrade [--check | --dry-run | --auto on|off|status]"
	installCommand = "curl -fsSL https://ay.sergentanguc.com/download | bash"
)

// exitNewer is what ay upgrade --check exits with when there is a newer
// version; 1 stays for a check that failed.
const exitNewer = 10

var errNewer = errors.New("a newer version is available")

// upgradeCmd downloads the installer and lets it take the place of this
// process, so that it can replace the ay binary.
func (a *app) upgradeCmd(args []string) error {
	if len(args) == 2 && args[0] == "--auto" {
		return a.autoCmd(args[1])
	}
	var check, dry bool
	for _, x := range args {
		switch x {
		case "--check":
			check = true
		case "--dry-run":
			dry = true
		default:
			return config.Usagef("%s", upgradeUsage)
		}
	}
	if check && dry {
		return config.Usagef("%s", upgradeUsage)
	}
	in := upgrade.Read(a.home)
	if check {
		return a.checkNewest(in)
	}
	if err := a.canUpgrade(in); err != nil {
		return err
	}

	opts, left := in.Args(a.home, needsSudo)
	if dry {
		opts = append(opts, "--dry-run")
	}
	// the environment is passed on, so only the file needs a word: an
	// installer before 0.9 does not look for it
	if _, err := os.Lstat(filepath.Join(report.Dir(a.home), "no-telemetry")); err == nil {
		opts = append(opts, "--no-telemetry")
	}
	a.upgradeNote()
	fmt.Fprintln(a.stdout, "Downloading the installer...")
	script, v, err := a.releases().Installer(context.Background(), report.Off(a.env, a.home) != "")
	if err != nil {
		return fmt.Errorf("ay upgrade: %w", err)
	}
	if older := upgrade.AyIn(script); upgrade.Newer(older, version) {
		fmt.Fprintf(a.stdout, "This ay is %s and the newest installer still brings %s, so nothing was changed. Try again later.\n", version, older)
		return nil
	}
	path, err := a.saveInstaller(script)
	if err != nil {
		return fmt.Errorf("save the installer: %w", err)
	}
	if len(left) > 0 {
		fmt.Fprintf(a.stdout, "Built from a checkout, left as it is: %s\n", strings.Join(left, ", "))
	}
	fmt.Fprintf(a.stdout, "Running the AyStack installer %s\n", v)
	return a.replace("/bin/bash", append([]string{"bash", path, "install"}, opts...), launch.EnvList(a.env))
}

func (a *app) releases() upgrade.Source {
	if a.source != nil {
		return *a.source
	}
	return upgrade.Public
}

// canUpgrade refuses when the installer would not replace this very binary.
func (a *app) canUpgrade(in *upgrade.Installed) error {
	switch {
	case !released(), in != nil && in.Built["ay"] && sameFile(a.exe, in.Ay):
		return errors.New("this ay was built from a checkout, so ay upgrade leaves it alone; update the checkout and build it again")
	case in == nil || in.Ay == "":
		return fmt.Errorf("the AyStack installer did not install this ay (%s), so ay upgrade cannot update it; remove that file, then install with: %s", a.exe, installCommand)
	case !sameFile(a.exe, in.Ay):
		return fmt.Errorf("this is %s, but the ay the installer keeps up to date is %s; remove the first one, or run: %s upgrade", a.exe, in.Ay, in.Ay)
	}
	return nil
}

func sameFile(a, b string) bool {
	x, errx := os.Stat(a)
	y, erry := os.Stat(b)
	return errx == nil && erry == nil && os.SameFile(x, y)
}

func needsSudo(dir string) bool { return unix.Access(dir, unix.W_OK) != nil }

// saveInstaller writes the script to a file: bash gets the terminal as its
// input. The next upgrade overwrites it.
func (a *app) saveInstaller(script []byte) (string, error) {
	if a.cache == "" {
		return "", errors.New("no cache folder")
	}
	if err := os.MkdirAll(a.cache, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(a.cache, "install.sh")
	return path, os.WriteFile(path, script, 0o600)
}

type partVersions struct {
	Name      string `json:"name"`
	Installed string `json:"installed"`
	Newest    string `json:"newest"`
}

// compareNewest lists the installed and the newest versions, and whether
// one is newer.
func (a *app) compareNewest(ctx context.Context, in *upgrade.Installed) (parts []partVersions, newer bool, err error) {
	newest, err := a.releases().Newest(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("ay upgrade --check: %w", err)
	}
	have := a.installedVersions(in)
	for _, c := range upgrade.Components {
		v, ok := have[c]
		switch {
		case !ok:
			v = "not installed"
		case report.Release(v) == "":
			v = "own build"
		}
		parts = append(parts, partVersions{upgrade.Shown(c), v, newest[c]})
	}
	return parts, len(updates(have, newest)) > 0, nil
}

// checkNewest prints the installed and the newest versions.
func (a *app) checkNewest(in *upgrade.Installed) error {
	parts, newer, err := a.compareNewest(context.Background(), in)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "COMPONENT\tINSTALLED\tNEWEST")
	for _, p := range parts {
		fmt.Fprintf(w, "%s\t%s\t%s\n", p.Name, p.Installed, p.Newest)
	}
	w.Flush()
	a.upgradeNote()
	if !newer {
		fmt.Fprintln(a.stdout, "\nNothing new.")
		return nil
	}
	fmt.Fprintln(a.stdout, "\nTo update, run: ay upgrade")
	return errNewer
}

// installedVersions has an empty version for what was built from a checkout.
func (a *app) installedVersions(in *upgrade.Installed) map[string]string {
	have := map[string]string{}
	if in != nil {
		for c, v := range in.Versions {
			if in.Built[c] {
				v = ""
			}
			have[c] = v
		}
	}
	if in == nil || in.Ay == "" || sameFile(a.exe, in.Ay) {
		have["ay"] = report.Release(version)
	}
	return have
}

func updates(have, newest map[string]string) []string {
	var out []string
	for _, c := range upgrade.Components {
		if upgrade.Newer(have[c], newest[c]) {
			out = append(out, fmt.Sprintf("%s %s (you have %s)", upgrade.Shown(c), newest[c], strings.TrimPrefix(have[c], "v")))
		}
	}
	return out
}

// news is the notice about new versions in ay doctor and ay logs, "" for
// none. It asks GitHub at most once a day, and not at all when the user
// turned reports off.
func (a *app) news() string {
	if !a.reportsOn() || a.cache == "" {
		return ""
	}
	type seen struct {
		At     time.Time         `json:"at"`
		Newest map[string]string `json:"newest"`
	}
	path := filepath.Join(a.cache, "newest.json")
	var s seen
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	if age := a.now().Sub(s.At); age < 0 || age >= 24*time.Hour {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		// a failed try counts too, or every ay doctor offline would wait
		s.At = a.now()
		if newest, err := a.releases().Newest(ctx); err == nil {
			s.Newest = newest
		}
		if b, err := json.Marshal(s); err == nil && os.MkdirAll(a.cache, 0o700) == nil {
			os.WriteFile(path, b, 0o600)
		}
	}
	up := updates(a.installedVersions(upgrade.Read(a.home)), s.Newest)
	if len(up) == 0 {
		return ""
	}
	return "new version of " + strings.Join(up, ", ") + "; run ay upgrade"
}

// secondAy says when the terminal finds another ay than the one the
// installer keeps up to date.
func (a *app) secondAy() string {
	mine := ""
	if in := upgrade.Read(a.home); in != nil {
		mine = in.Ay
	}
	if _, err := os.Stat(mine); err != nil {
		if !released() {
			return ""
		}
		mine = a.exe
	}
	first, err := launch.LookPath("ay", a.env)
	if err != nil || sameFile(first, mine) || homebrewLauncher(first) {
		return ""
	}
	return fmt.Sprintf("two ay on this Mac: the terminal starts %s, but updates go to %s; remove %s, then open a new terminal", first, mine, first)
}

// homebrewLauncher reports whether a file is the ay of the Homebrew formula in
// tanguc/homebrew-tap. It starts the ay the installer keeps up to date.
func homebrewLauncher(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	const start = "#!/bin/bash\n# ay-homebrew-launcher\n"
	b := make([]byte, len(start))
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == start
}
