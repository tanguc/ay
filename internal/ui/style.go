// Package ui is ay's terminal interface: a form with one row per question
// and the ay login pages. It only draws and reads keys; what the answers
// mean belongs to the caller.
package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// only the 16 theme colours, so light and dark themes both stay readable;
// NO_COLOR drops the colours and keeps bold, faint and reverse
const (
	bold    = "\x1b[1m"
	faint   = "\x1b[2m"
	reverse = "\x1b[7m"
	accent  = "\x1b[1;36m"
	red     = "\x1b[31m"
	reset   = "\x1b[m"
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

// page is one screen: a list that scrolls when the window is too small
// for it, and a footer that always stays in view.
type page struct {
	body   []string
	footer []string
	focus  int // body line to keep in view
	cursor *tea.Cursor
}

func (p page) view(width, height int) tea.View {
	body, footer := p.body, p.footer
	if len(footer) > 1 && len(footer) > height/2 {
		footer = footer[len(footer)-1:]
	}
	top := 0
	if room := max(height-len(footer), 1); len(body) > room {
		top = min(max(p.focus-room/2, 0), len(body)-room)
		body = body[top : top+room]
	}
	lines := append(append([]string{}, body...), footer...)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "")
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	if p.cursor != nil {
		c := *p.cursor
		c.Y -= top
		if c.Y >= 0 && c.Y < len(body) && c.X < width {
			v.Cursor = &c
		}
	}
	return v
}

func header(title, sub string, width int) []string {
	out := []string{paint(bold, title)}
	for _, l := range wrap(sub, width) {
		out = append(out, paint(faint, l))
	}
	return append(out, "")
}
