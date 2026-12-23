package ui

import (
	"errors"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"
)

const minWidth, minHeight = 50, 16

// ErrTerminated is a kill -TERM while a screen was open. The terminal is
// back to normal by the time Run returns it.
var ErrTerminated = errors.New("terminated")

// Unusable says why this terminal cannot show the interface, so the caller
// asks its plain questions instead.
type Unusable struct{ Why string }

func (e *Unusable) Error() string { return e.Why }

// Open returns the terminal ay runs on, or an *Unusable. It opens /dev/tty
// by name: stdin is the piped script under curl | bash, and macOS cannot
// wait for keys on a /dev/tty that comes in as stdin.
func Open() (*os.File, error) {
	if t := os.Getenv("TERM"); t == "" || t == "dumb" {
		return nil, &Unusable{"the terminal cannot move the cursor (TERM is " + fmt.Sprintf("%q", t) + ")"}
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, &Unusable{"there is no terminal"}
	}
	w, h, err := term.GetSize(int(tty.Fd()))
	if err != nil {
		tty.Close()
		return nil, &Unusable{"there is no terminal"}
	}
	// 0x0 is a terminal that does not know its size
	if w > 0 && h > 0 && (w < minWidth || h < minHeight) {
		tty.Close()
		return nil, &Unusable{fmt.Sprintf("the window is too small (%dx%d, needs %dx%d)", w, h, minWidth, minHeight)}
	}
	return tty, nil
}

// Run shows a Form or Login until it is done.
func Run(tty *os.File, m tea.Model) error {
	// Enter pressed while something was downloading must not answer a
	// question nobody has seen
	flushInput(int(tty.Fd()))
	p := tea.NewProgram(m, tea.WithInput(tty), tea.WithOutput(tty))
	l, isLogin := m.(*Login)
	if isLogin {
		l.send = p.Send
		// also after a panic or kill, so no sign-in outlives the screen
		defer func() { l.stop() }()
	}
	_, err := p.Run()
	switch {
	case errors.Is(err, tea.ErrInterrupted):
		// kill -INT; the Ctrl-C key arrives as a key
		if f, ok := m.(*Form); ok {
			f.Left = true
		} else if isLogin {
			l.quit()
		}
		return nil
	case err != nil:
		return err
	}
	if f, ok := m.(*Form); ok && !f.Done && !f.Left {
		return ErrTerminated
	}
	if isLogin && !l.Left && l.page != donePage {
		return ErrTerminated
	}
	return nil
}
