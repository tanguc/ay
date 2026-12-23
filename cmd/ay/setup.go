package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/ui"
)

// exit codes of ay setup, for install.sh
const (
	exitNoScreen   = 3 // ask nothing, or the plain questions
	exitLeft       = 130
	exitTerminated = 143
)

var errLeft = errors.New("left")

// claudeQuestion is asked before the install when Claude Code is missing or
// old; nil when it is recent enough.
func claudeQuestion(state string) *ui.Question {
	switch state {
	case "missing":
		return &ui.Question{Label: "Claude Code", Title: "Claude Code is not on this Mac. Install it?",
			Yes: "with Anthropic's own installer", No: "ay cannot start without it",
			DidYes: "install it", DidNo: "don't install it"}
	case "old":
		return &ui.Question{Label: "Claude Code", Title: "Claude Code is too old. Update it?",
			Yes: "with claude update", No: "ay cannot start without a newer one",
			DidYes: "update it", DidNo: "don't update it"}
	}
	return nil
}

// setupQuestions is what the installer asks before it installs: the provider,
// and Claude Code when there is something to do about it.
func setupQuestions(c *config.Config, env map[string]string, claude string) *ui.Login {
	return &ui.Login{
		Providers: menu(c, env),
		PickOnly:  true,
		Ask:       claudeQuestion(claude),
	}
}

var providerHints = map[string]string{
	"claude":  "Pro, Max or Team plan",
	"codex":   "ChatGPT plan, free or paid",
	"copilot": "GitHub account with Copilot",
}

// noBrowser reports a session whose browser, if any, is on another screen.
func noBrowser(env map[string]string) bool {
	return env["SSH_CONNECTION"] != "" || env["SSH_TTY"] != ""
}

func menu(c *config.Config, env map[string]string) []ui.Provider {
	var out []ui.Provider
	for _, p := range accounts.LoginProviders(c, env) {
		out = append(out, ui.Provider{ID: p.ID, Label: p.Label, Hint: providerHints[p.ID]})
	}
	return out
}

const setupUsage = "usage: ay setup --demo [--claude missing|old|current]"

// setup is hidden from ay help: install.sh runs it.
func (a *app) setup(args []string) int {
	demo, claude := false, "missing"
	for i := 0; i < len(args); i++ {
		key, val, ok := strings.Cut(args[i], "=")
		switch {
		case args[i] == "--demo":
			demo = true
			continue
		case key == "--claude" && ok:
			claude = val
		case key == "--claude" && i+1 < len(args):
			i++
			claude = args[i]
		default:
			return a.finish(config.Usagef("%s", setupUsage))
		}
		if claude != "missing" && claude != "old" && claude != "current" {
			return a.finish(config.Usagef("%s", setupUsage))
		}
	}
	if !demo {
		return a.finish(config.Usagef("%s", setupUsage))
	}
	err := a.setupDemo(claude)
	var no *ui.Unusable
	switch {
	case errors.As(err, &no):
		fmt.Fprintf(a.stderr, "ay: cannot ask here, %v\n", no)
		return exitNoScreen
	case errors.Is(err, ui.ErrTerminated):
		return exitTerminated
	case errors.Is(err, errLeft):
		return exitLeft
	}
	return a.finish(err)
}
