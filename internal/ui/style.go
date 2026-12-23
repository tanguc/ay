// Package ui is ay's terminal interface: one question at a time in the normal
// terminal, answered ones stay above as a transcript. It only draws and reads keys;
// the work is the caller's Backend.
package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// only the 16 theme colours, so light and dark themes both stay readable;
// NO_COLOR drops the colours and keeps bold and faint
const (
	bold   = "\x1b[1m"
	faint  = "\x1b[2m"
	accent = "\x1b[1;36m"
	red    = "\x1b[31m"
	reset  = "\x1b[m"
)

func paint(style, s string) string {
	if s == "" {
		return ""
	}
	return style + s + reset
}

// clean drops control characters: emails and errors come from files and
// other programs, and must not move the cursor
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, ansi.Strip(s))
}

func wrap(s string, width int) []string {
	if s == "" {
		return nil
	}
	return strings.Split(ansi.Wrap(s, max(width, 10), ""), "\n")
}

func pad(s string, width int) string {
	if n := width - ansi.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// answered is a question that is done: one dim line that stays.
func answered(label, value string) string {
	return paint(faint, pad(label, labelWidth)+value)
}

const labelWidth = 14
