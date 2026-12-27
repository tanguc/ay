// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"io"

	"github.com/tanguc/ay/internal/catalog"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/talk"
)

// hook answers Claude Code in a session that ay started with a reminder. It
// is no command for people, so the help leaves it out. Whatever goes wrong,
// the session goes on without the reminder.
func (a *app) hook(args []string) error {
	if len(args) != 1 {
		return config.Usagef("usage: ay hook <reminder>, run by Claude Code")
	}
	r, ok := catalog.Load().Reminders[args[0]]
	if !ok {
		return nil // written by another version of ay
	}
	in, err := io.ReadAll(a.stdin)
	if err == nil {
		a.stdout.Write(talk.Answer(in, r))
	}
	return nil
}
