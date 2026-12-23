package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/ui"
)

// exit codes of ay setup, for install.sh
const (
	exitNoScreen   = 3 // ask the plain questions instead
	exitLeft       = 130
	exitTerminated = 143
)

// setupFacts is what the questions depend on.
type setupFacts struct {
	Claude string // missing, old or current
	RCFile string // as shown, ~/.zshrc
}

func choice(id, label string, opts ...ui.Option) *ui.Row {
	return &ui.Row{ID: id, Label: label, Kind: ui.Choice, Options: opts}
}

func setupForm(facts setupFacts) *ui.Form {
	needs := func(why string, comps ...string) func(*ui.Form) string {
		return func(f *ui.Form) string {
			for _, c := range comps {
				if !f.On("components", c) {
					return why
				}
			}
			return ""
		}
	}
	components := &ui.Row{ID: "components", Label: "Components", Kind: ui.Checks, Options: []ui.Option{
		{ID: "ay", Label: "ay", On: true, Note: "starts Claude Code",
			Help: "The command you type. It starts Claude Code on the account you name."},
		{ID: "gateway", Label: "gateway", On: true, Note: "holds your accounts",
			Help: "Keeps your sign-ins and passes requests to them. Runs in the background, on this Mac only."},
		{ID: "bulkhead", Label: "bulkhead", On: true, Note: "keeps accounts apart",
			Needs: needs("needs gateway", "gateway"),
			Help:  "Gateway plugin that makes sure a session only ever uses the account you picked."},
		{ID: "ay-bar", Label: "ay-bar", On: true, Note: "usage in the menu bar",
			Help: "Menu bar app that shows how much of each limit is left."},
		{ID: "logbook", Label: "logbook", Note: "archives every request",
			Needs: needs("needs gateway", "gateway"),
			Help:  "Gateway plugin that sends a copy of every request and response to a server of yours."},
	}}
	receiver := &ui.Row{ID: "logbook_receiver", Label: "Logbook server", Kind: ui.Text,
		Hidden: func(f *ui.Form) bool { return !f.On("components", "logbook") },
		Empty:  "none, logbook stays off",
		Help:   "Where logbook sends its copies, like user@192.0.2.10. Left empty, logbook is installed but stays off.",
		Check:  checkReceiver,
	}

	verb, state, how := "Install", "not on this Mac yet", "This runs Anthropic's own installer."
	if facts.Claude == "old" {
		verb, state, how = "Update", "yours is too old", "This runs claude update."
	}
	claude := choice("claude_code", "Claude Code",
		ui.Option{ID: "yes", Label: verb, Note: state, Help: "ay needs Claude Code. " + how},
		ui.Option{ID: "no", Label: "Skip", Note: state, Help: "ay does not work without it. You can do this yourself later."})
	claude.Hidden = func(*ui.Form) bool { return facts.Claude == "current" }
	claude.Needs = needs("needs ay", "ay")

	path := choice("path", "Commands by name",
		ui.Option{ID: "yes", Label: "Yes", Note: "adds a line to " + facts.RCFile,
			Help: "Adds ~/.local/bin to PATH in " + facts.RCFile + ", so you can type ay in a new terminal."},
		ui.Option{ID: "no", Label: "No", Note: "leaves " + facts.RCFile + " alone",
			Help: "You add ~/.local/bin to PATH yourself, or type ~/.local/bin/ay each time."})

	perms := choice("skip_permissions", "Permission prompts",
		ui.Option{ID: "no", Label: "Ask me", Note: "for commands and edits",
			Help: "Claude Code asks you before it runs a command or edits a file."},
		ui.Option{ID: "yes", Label: "Don't ask", Note: "for commands and edits",
			Help: "Claude Code runs commands and edits files without asking you. Faster, but nothing stops a bad command."})
	perms.Needs = needs("needs ay", "ay")

	stats := choice("telemetry", "Install statistics",
		ui.Option{ID: "yes", Label: "On", Note: "stored with your IP address",
			Help: "Sends versions, Mac model, CPU, RAM, free disk, locale, time zone, a random install ID and these choices. Stored with your IP address and its location, with no end date."},
		ui.Option{ID: "no", Label: "Off", Note: "nothing is sent", Help: "The installer sends no statistics."})
	stats.KeepNote = true

	login := choice("login", "Sign in now",
		ui.Option{ID: "yes", Label: "Yes", Note: "opens your browser", Help: "Right after the install, you pick a provider and sign in to your first account."},
		ui.Option{ID: "no", Label: "No", Help: "Run ay login when you are ready."})
	login.Needs = needs("needs ay and gateway", "ay", "gateway")

	return &ui.Form{
		Title:  "AyStack setup",
		Sub:    "Change what you like, or press Enter all the way down.",
		Button: "Install",
		Rows:   []*ui.Row{components, receiver, claude, path, perms, stats, login},
	}
}

// checkReceiver is install.sh's own rule for --logbook-receiver.
func checkReceiver(s string) error {
	if strings.HasPrefix(s, "-") || strings.ContainsAny(s, " \t\"'") {
		return errors.New("It must look like user@192.0.2.10")
	}
	return nil
}

// setupAnswers are the key=value lines install.sh reads. A question that
// was not asked has no line.
func setupAnswers(f *ui.Form) []string {
	var comps []string
	for _, c := range []string{"gateway", "bulkhead", "logbook", "ay", "ay-bar"} {
		if f.On("components", c) {
			comps = append(comps, c)
		}
	}
	out := []string{"components=" + strings.Join(comps, ",")}
	if v := f.Text("logbook_receiver"); v != "" {
		out = append(out, "logbook_receiver="+v)
	}
	for _, id := range []string{"claude_code", "path", "skip_permissions", "telemetry", "login"} {
		if v := f.Chosen(id); v != "" {
			out = append(out, id+"="+v)
		}
	}
	return out
}

// setup is hidden from ay help: install.sh runs it.
func (a *app) setup(args []string) int {
	if len(args) != 1 || args[0] != "--demo" {
		return a.finish(config.Usagef("usage: ay setup --demo"))
	}
	err := a.setupDemo()
	var no *ui.Unusable
	switch {
	case errors.As(err, &no):
		fmt.Fprintf(a.stderr, "ay: no setup screen here, %v\n", no)
		return exitNoScreen
	case errors.Is(err, ui.ErrTerminated):
		return exitTerminated
	case errors.Is(err, errLeft):
		return exitLeft
	}
	return a.finish(err)
}

var errLeft = errors.New("left")
