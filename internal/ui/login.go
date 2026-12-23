package ui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type Provider struct{ ID, Label string }

// Account is one finished sign-in.
type Account struct {
	Provider, Name string
	Identity       string // the email, or a GitHub user name; may be empty
	Command        string // what to type, empty when there is no command
}

// SignedIn is what a sign-in found out.
type SignedIn struct {
	Identity string
	// Known is set when this account has a name already: nothing to ask
	Known *Account
	// Name is the proposal for a new one
	Name string
}

// Backend does the work behind the login pages. SignIn and Save run
// outside the interface's own goroutine.
type Backend interface {
	// SignIn returns when the user finished in the browser. It calls url as
	// soon as it knows the address, and stops when ctx ends.
	SignIn(ctx context.Context, provider string, url func(string)) (SignedIn, error)
	// Check says why a name cannot be used, on every key press
	Check(provider, name string) error
	// Command is the command a name would get
	Command(provider, name string) string
	Save(provider, name, identity string) (Account, error)
	// Copy puts the sign-in address on the clipboard and says so
	Copy(url string) (string, error)
}

type loginPage int

const (
	pickPage loginPage = iota
	waitPage
	namePage
	savePage
	donePage
)

// Login walks through provider, browser, name and result, and back to the
// provider for another account.
type Login struct {
	Providers []Provider
	Backend   Backend
	Provider  string // preselected; the first when empty
	// OnWait runs on Enter while the browser is open, WaitKeys describes it.
	// Only the demo uses it.
	OnWait   func()
	WaitKeys string

	Accounts []Account
	Left     bool   // Esc or Ctrl-C before the last account was done
	Unnamed  string // who signed in without getting a name

	page   loginPage
	sel    int
	run    int // counts sign-ins: a cancelled one may still answer
	cancel context.CancelFunc
	send   func(tea.Msg)
	url    string
	copied string
	err    string
	who    SignedIn
	input  textinput.Model
	again  bool

	width, height int
}

type urlMsg struct {
	run int
	url string
}

type signedInMsg struct {
	run int
	who SignedIn
	err error
}

type savedMsg struct {
	acct Account
	err  error
}

type copiedMsg struct {
	run  int
	text string
}

func (l *Login) Init() tea.Cmd {
	for i, p := range l.Providers {
		if p.ID == l.Provider {
			l.sel = i
		}
	}
	if l.width == 0 {
		l.width, l.height = 80, 24
	}
	return nil
}

func (l *Login) provider() Provider { return l.Providers[l.sel] }

func (l *Login) stop() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

func (l *Login) signIn() tea.Cmd {
	l.stop()
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.run++
	run, id := l.run, l.provider().ID
	l.page, l.url, l.copied, l.err = waitPage, "", "", ""
	return func() tea.Msg {
		who, err := l.Backend.SignIn(ctx, id, func(u string) {
			if l.send != nil {
				l.send(urlMsg{run, u})
			}
		})
		return signedInMsg{run, who, err}
	}
}

func (l *Login) finish(a Account) {
	l.Accounts = append(l.Accounts, a)
	l.page, l.again = donePage, false
}

func (l *Login) quit() tea.Cmd {
	l.stop()
	switch l.page {
	case donePage:
	case namePage:
		l.Left, l.Unnamed = true, l.who.Identity
	default:
		l.Left = true
	}
	return tea.Quit
}

func (l *Login) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		if m.Width > 0 && m.Height > 0 {
			l.width, l.height = m.Width, m.Height
		}
	case urlMsg:
		if m.run == l.run {
			l.url = clean(m.url)
		}
	case copiedMsg:
		if m.run == l.run {
			l.copied = m.text
		}
	case signedInMsg:
		if m.run != l.run || l.page != waitPage {
			return l, nil
		}
		l.stop()
		if m.err != nil {
			l.page, l.err = pickPage, clean(m.err.Error())
			return l, nil
		}
		l.who = m.who
		l.who.Identity = clean(l.who.Identity)
		if m.who.Known != nil {
			l.finish(*m.who.Known)
			return l, nil
		}
		l.page = namePage
		l.input = newInput(m.who.Name, 60)
		l.input.Focus()
	case savedMsg:
		if m.err != nil {
			l.page, l.err = namePage, clean(m.err.Error())
			return l, nil
		}
		l.finish(m.acct)
	case tea.PasteMsg:
		if l.page == namePage {
			l.err = ""
			typeInto(&l.input, m)
		}
	case tea.KeyPressMsg:
		return l, l.key(m)
	}
	return l, nil
}

func (l *Login) key(m tea.KeyPressMsg) tea.Cmd {
	k := m.String()
	if k == "ctrl+c" {
		return l.quit()
	}
	switch l.page {
	case pickPage:
		switch k {
		case "up", "shift+tab":
			l.sel = max(l.sel-1, 0)
		case "down", "tab":
			l.sel = min(l.sel+1, len(l.Providers)-1)
		case "enter":
			return l.signIn()
		case "esc":
			return l.quit()
		}
	case waitPage:
		switch k {
		case "esc":
			l.stop()
			l.run++
			l.page = pickPage
		case "c":
			if l.url == "" {
				return nil
			}
			run, url := l.run, l.url
			return func() tea.Msg {
				text, err := l.Backend.Copy(url)
				if err != nil {
					text = "Could not copy: " + clean(err.Error())
				}
				return copiedMsg{run, text}
			}
		case "enter":
			if l.OnWait != nil {
				l.OnWait()
			}
		}
	case namePage:
		switch k {
		case "esc":
			return l.quit()
		case "enter":
			name := l.input.Value()
			if l.Backend.Check(l.provider().ID, name) != nil {
				return nil
			}
			id, who := l.provider().ID, l.who.Identity
			l.page, l.err = savePage, ""
			return func() tea.Msg {
				a, err := l.Backend.Save(id, name, who)
				return savedMsg{a, err}
			}
		default:
			l.err = ""
			typeInto(&l.input, m)
		}
	case donePage:
		switch k {
		case "left":
			l.again = true
		case "right":
			l.again = false
		case "space", "tab":
			l.again = !l.again
		case "esc":
			return l.quit()
		case "enter":
			if !l.again {
				return l.quit()
			}
			l.page, l.err = pickPage, ""
		}
	}
	return nil
}

func (l *Login) View() tea.View {
	var p page
	keys := ""
	const col = 11 // "  Command  "
	field := func(name, value string) {
		p.body = append(p.body, "  "+pad(name, col-2)+value)
	}
	problem := func(s string) {
		for _, line := range wrap(s, l.width-4) {
			p.body = append(p.body, "  "+paint(red, line))
		}
	}
	signedIn := "Signed in"
	if l.who.Identity != "" {
		signedIn = "Signed in as " + l.who.Identity
	}

	switch l.page {
	case pickPage:
		p.body = header("Sign in to an account", "Which provider is it with? Your browser opens next.", l.width)
		for i, x := range l.Providers {
			if i == l.sel {
				p.focus = len(p.body)
				p.body = append(p.body, paint(accent, "> ")+paint(bold, "(x) "+x.Label))
			} else {
				p.body = append(p.body, "  ( ) "+x.Label)
			}
		}
		if l.err != "" {
			p.body = append(p.body, "")
			problem("That did not work: " + l.err)
		}
		keys = "Up/Down move   Enter sign in   Esc leave"
	case waitPage:
		p.body = header("Sign in to "+l.provider().Label, "", l.width)
		p.body = append(p.body, "  Waiting for you to finish in the browser.", "")
		keys = "Esc cancel"
		if l.url == "" {
			break
		}
		p.body = append(p.body, "  No browser window? Press c to copy this address:", "")
		// each piece links to the whole address, which breaks when it is
		// selected over several lines
		for i, line := range strings.Split(ansi.Hardwrap(l.url, l.width, true), "\n") {
			if i > 0 && len(p.body) > max(l.height-6, 8) {
				p.body = append(p.body, "...")
				break
			}
			p.body = append(p.body, ansi.SetHyperlink(l.url, "id=ay-login")+line+ansi.ResetHyperlink())
		}
		if l.copied != "" {
			p.body = append(p.body, "", "  "+l.copied)
		}
		keys = "c copy the address   Esc cancel"
	case namePage, savePage:
		p.body = header(signedIn, "Give the account a short name. It becomes part of the command.", l.width)
		id, name := l.provider().ID, l.input.Value()
		l.input.SetWidth(l.width - col - 1)
		if l.page == namePage {
			p.focus = len(p.body)
			p.cursor = inputCursor(l.input, col, len(p.body))
			p.body = append(p.body, paint(accent, "> "+pad("Name", col-2))+l.input.View())
		} else {
			field("Name", name)
		}
		err := l.Backend.Check(id, name)
		switch {
		case l.page == savePage:
			field("Command:", l.Backend.Command(id, name))
			p.body = append(p.body, "", "  Setting it up.")
		case err != nil:
			field("Command:", paint(faint, "-"))
			p.body = append(p.body, "")
			problem(clean(err.Error()))
		default:
			field("Command:", paint(bold, l.Backend.Command(id, name)))
			if l.err != "" {
				p.body = append(p.body, "")
				problem("That did not work: " + l.err)
			}
		}
		if l.page == namePage {
			keys = "type to edit   Enter save   Esc leave"
		}
	case donePage:
		a := l.Accounts[len(l.Accounts)-1]
		sub := ""
		if l.who.Known != nil {
			sub = "This account was set up before, its name stays."
		}
		p.body = header(signedIn, sub, l.width)
		field("Name", a.Name)
		if a.Command != "" {
			field("Command", paint(bold, a.Command))
		}
		yes, no := "( ) Yes", paint(bold, "(x) No")
		if l.again {
			yes, no = paint(bold, "(x) Yes"), "( ) No"
		}
		p.focus = len(p.body) + 1
		p.body = append(p.body, "", paint(accent, "> Add another account?")+"  "+yes+"  "+no)
		keys = "Left/Right change   Enter confirm   Esc leave"
	}
	if l.page == waitPage && l.OnWait != nil {
		keys = l.WaitKeys + "   " + keys
	}
	p.footer = []string{"", paint(faint, keys)}
	return p.view(l.width, l.height)
}
