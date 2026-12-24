// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/launch"
	"github.com/tanguc/ay/internal/report"
	"github.com/tanguc/ay/internal/upgrade"
)

const logsUsage = "usage: ay logs [--copy] [--all] | ay logs --sent-preview"

// the most groups of errors ay logs prints
const (
	logsRecent = 20
	logsAll    = 60
)

// logs prints what somebody helping the user needs to know. It works
// without a gateway and without a config.
func (a *app) logs(args []string) error {
	if len(args) == 1 && args[0] == "--sent-preview" {
		a.previewReport()
		return nil
	}
	var toClipboard, all bool
	for _, x := range args {
		switch x {
		case "--copy":
			toClipboard = true
		case "--all":
			all = true
		default:
			return config.Usagef("%s", logsUsage)
		}
	}
	text := a.reportText(all)
	fmt.Fprint(a.stdout, text)
	if !toClipboard {
		fmt.Fprintln(a.stdout, "\nCopy everything above this line and paste it where you ask for help.")
		return nil
	}
	if err := a.copy(text); err != nil {
		return fmt.Errorf("copy to the clipboard: %w", err)
	}
	fmt.Fprintln(a.stdout, "\nThe report is on the clipboard. Paste it where you ask for help.")
	return nil
}

func (a *app) copy(text string) error {
	path, err := launch.LookPath("pbcopy", a.env)
	if err != nil {
		return err
	}
	cmd := exec.Command(path)
	// pbcopy reads the text as UTF-8 only when the locale says so
	cmd.Env = append(launch.EnvList(a.env), "LC_CTYPE=UTF-8")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (a *app) reportText(all bool) string {
	var b strings.Builder
	now := a.now()
	fmt.Fprintf(&b, "ay logs, %s\n", now.Format("2006-01-02 15:04 -0700"))
	v := a.versions(true)
	c, _ := a.load()
	if allRemote(c) { // the installer may remember the one that was here
		v["gateway"], v["bulkhead"] = "on another machine", "on another machine"
	}
	for _, n := range []string{"ay", "gateway", "bulkhead", "ay-bar", "claude"} {
		label := n
		if n == "claude" {
			label = "Claude Code"
		}
		if v[n] == "" {
			v[n] = "unknown"
		}
		fmt.Fprintf(&b, "%-12s %s\n", label, v[n])
	}
	mac := macOS()
	if mac == "" {
		mac = "unknown"
	}
	fmt.Fprintf(&b, "%-12s %s, %s, %s\n", "macOS", mac, runtime.GOARCH, a.shellName())

	clean := a.cleaner(c)
	ok, problems := a.check()
	fmt.Fprintf(&b, "\nay doctor: %d ok, %d failed\n", ok, len(problems))
	for _, p := range problems {
		fmt.Fprintf(&b, "  FAIL %s\n", clean.Text(p))
	}
	if n := a.news(); n != "" {
		fmt.Fprintf(&b, "  note %s\n", n)
	}
	fmt.Fprintf(&b, "  note %s\n", clean.Text(a.updateStatus().String()))
	if skip := upgrade.Skipped(a.home); len(skip) > 0 {
		fmt.Fprintf(&b, "  note not tried again by itself: %s\n", join(skip))
	}

	since, title, limit := now.Add(-24*time.Hour), "errors in the last 24 hours", logsRecent
	if all {
		since, title, limit = time.Time{}, "all errors in the logs", logsAll
	}
	src := a.sources(clean)
	var notes []string
	src.Logs, notes = a.remoteLogs(c)
	for _, n := range notes {
		fmt.Fprintf(&b, "  note %s\n", clean.Text(n))
	}
	events := report.Group(src.Events(since), func(string) time.Time { return time.Time{} })
	if len(events) == 0 {
		fmt.Fprintf(&b, "\n%s: none\n", title)
		return b.String()
	}
	fmt.Fprintf(&b, "\n%s, newest first:\n", title)
	for i, e := range events {
		if i == limit {
			fmt.Fprintf(&b, "  and %d more kinds\n", len(events)-limit)
			break
		}
		when := e.Last.Local().Format("01-02 15:04")
		if e.Count > 1 {
			when = e.First.Local().Format("01-02 15:04") + " to " + when
		}
		fmt.Fprintf(&b, "  %dx %s %s (%s)\n     %s\n", e.Count, e.Component, e.Code, when, e.Message)
	}
	return b.String()
}

// check runs ay doctor and returns how many checks passed and what failed.
func (a *app) check() (int, []string) {
	ok, problems := a.checks()
	return len(ok), problems
}

// checks also returns the text of the checks that passed.
func (a *app) checks() (ok, problems []string) {
	var out strings.Builder
	d := *a
	d.stdout, d.stderr, d.problems, d.quiet = &out, io.Discard, nil, true
	if err := d.doctor(nil); err != nil && len(d.problems) == 0 {
		d.problems = []string{err.Error()}
	}
	for l := range strings.Lines(out.String()) {
		if l, yes := strings.CutPrefix(l, "ok "); yes {
			ok = append(ok, strings.TrimSpace(l))
		}
	}
	return ok, d.problems
}

func (a *app) sources(clean report.Cleaner) report.Sources {
	c, _ := a.load()
	return report.Sources{Home: a.home, Failures: a.failureFile(), Clean: clean, NoGateway: allRemote(c)}
}

// failureFile holds the failures of ay itself, cleaned.
func (a *app) failureFile() string {
	if a.cache == "" {
		return ""
	}
	return filepath.Join(a.cache, "errors.jsonl")
}

// cleaner knows the names of the user's accounts, profiles and gateways, so
// that they come out as account-1 and so on. c may be nil.
func (a *app) cleaner(c *config.Config) report.Cleaner {
	names := map[string]string{}
	add := func(name, as string) {
		name = strings.ToLower(name)
		// these say which provider, not whose
		if name != "" && names[name] == "" && !slices.Contains([]string{"claude", "codex", "copilot", "gemini", "main"}, name) {
			names[name] = as
		}
	}
	if c != nil {
		for i, key := range c.AccountNames() {
			as := fmt.Sprintf("account-%d", i+1)
			provider := config.CommandProvider(c.Accounts[key].Provider)
			_, short := config.SplitName(key)
			add(c.AccountProfile(key), provider+"-"+as)
			add(key, as)
			add(short, as)
			add(config.AccountName(key, c.Accounts[key].Provider), as)
			add(c.Accounts[key].User, as)
		}
		for i, n := range c.ProfileNames() {
			add(n, fmt.Sprintf("profile-%d", i+1))
		}
		for i, n := range c.GatewayNames() {
			add(n, fmt.Sprintf("gateway-%d", i+1))
		}
	}
	return report.Cleaner{Names: names, Home: a.home}
}

// noteFailure writes down, cleaned, why ay is about to exit with an error,
// and has it reported.
func (a *app) noteFailure(err error) {
	path := a.failureFile()
	switch a.cmd {
	case "statusline", "mcp", "logs", "demo": // Claude Code runs the first two all the time
		return
	}
	if path == "" {
		return
	}
	c, _ := a.load()
	clean, now := a.cleaner(c), a.now().UTC().Truncate(time.Second)
	event := func(raw, fallback string) report.Event {
		return report.Event{Component: report.ComponentOf(raw), Code: report.Code(raw, fallback),
			Message: clean.Text(raw), Count: 1, First: now, Last: now}
	}
	var events []report.Event
	for _, p := range a.problems {
		events = append(events, event(p, "doctor_failed"))
	}
	var pre *launch.PreError
	switch {
	case len(events) > 0:
	case errors.As(err, &pre): // the command is the user's own
		e := event(fmt.Sprintf("pre or pick command failed with exit code %d, claude not started", pre.Code), "")
		e.Code = "pre_failed"
		events = append(events, e)
	default:
		code := "ay_failed"
		switch {
		case a.cmd == "login" || a.cmd == "setup":
			code = "login_failed"
		case a.cmd == "upgrade" || a.cmd == "update":
			code = "upgrade_failed"
		case config.IsUsage(err):
			code = "usage_error"
		}
		events = append(events, event(err.Error(), code))
	}
	report.Record(path, events) // best effort
	a.startReport()
}

// versions lists the stack's versions. ask runs claude --version when the
// version of the last launch is not known.
func (a *app) versions(ask bool) map[string]string {
	v := report.Installed(a.home)
	if v == nil {
		v = map[string]string{}
	}
	for k, x := range v {
		if v[k] = report.Release(x); v[k] == "" {
			v[k] = "own build"
		}
	}
	v["ay"] = strings.TrimPrefix(ownVersion(), "v")
	if ask {
		cl, _ := launch.CheckClaude(a.env, a.home, "0", a.versionCache())
		v["claude"] = cl.Version
	}
	return v
}

func (a *app) shellName() string {
	s := filepath.Base(a.env["SHELL"])
	if slices.Contains([]string{"zsh", "bash", "fish", "sh", "nu", "tcsh", "ksh"}, s) {
		return s
	}
	return "other shell"
}

// a variable for the tests on Linux
var macOS = func() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
