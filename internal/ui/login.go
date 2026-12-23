package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type Provider struct{ ID, Label, Hint string }

// Account is one finished sign-in.
type Account struct {
	Provider, Name string
	Identity       string // the email, or a GitHub user name; may be empty
	Command        string // what to type, empty when there is no command
}

// Address is where to sign in, and for a device login the code to type
// there.
type Address struct{ URL, Code string }

// SignedIn is what a sign-in found out.
type SignedIn struct {
	Identity string
	// Known is set when this account has a name already: nothing to ask
	Known *Account
	// Name is the proposal for a new one. It must pass Check: leaving
	// saves the account under it
	Name string
}

// Backend does the work behind the questions. SignIn and Save run outside
// the interface's own goroutine.
type Backend interface {
	// SignIn listens at once and opens the browser, unless there is none.
	// It calls at as soon as it knows the address, returns when the user
	// finished in the browser, and stops when ctx ends.
	SignIn(ctx context.Context, provider string, at func(Address)) (SignedIn, error)
	// Check says why a name cannot be used, on every key press
	Check(provider, name string) error
	// Command is the command a name would get
	Command(provider, name string) string
	Save(provider, name, identity string) (Account, error)
}

// Question is a yes or no asked after the provider, Yes preselected.
type Question struct {
	Label, Title  string
	Yes, No       string // what each answer leads to
	DidYes, DidNo string // the answers as they read afterwards
}

type loginPage int

const (
	pickPage loginPage = iota
	askPage
	waitPage
	namePage
	savePage
	donePage
)

// Login walks through provider, browser, name and result, and back to the
// provider for another account.
type Login struct {
	Providers []Provider
	Provider  string // preselected, the first when empty; then the choice
	NoBrowser bool   // the user opens the address, maybe on another machine
	Backend   Backend

	// PickOnly stops once the provider is chosen and Ask answered, with
	// Picked set: the installer has work to do before the browser opens
	PickOnly bool
	Ask      *Question
	Yes      bool // the answer
	Picked   bool

	// SignInNow starts with the browser for Provider, which an earlier run
	// asked for and shows above
	SignInNow bool

	// OnWait runs on Enter while the browser is open, WaitKeys describes it.
	// Only the demo uses it.
	OnWait   func()
	WaitKeys string

	Accounts []Account
	Unnamed  string // who signed in but could not be saved
	Err      string // why

	page   loginPage
	sel    int
	run    int // counts sign-ins: a cancelled one may still answer
	cancel context.CancelFunc
	send   func(tea.Msg)
	at     bool // the address is printed
	told   bool // the provider is on a printed line already
	err    string
	who    SignedIn
	from   int  // provider who signed in with
	naming bool // who has no saved account yet
	after  func() tea.Cmd
	input  textinput.Model
	again  bool
	over   bool // leaving, or done

	width, height int
}

type addressMsg struct {
	run int
	at  Address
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

func (l *Login) Init() tea.Cmd {
	for i, p := range l.Providers {
		if p.ID == l.Provider {
			l.sel = i
		}
	}
	if l.width == 0 {
		l.width, l.height = 80, 24
	}
	l.Yes = true
	if l.SignInNow {
		l.told = true
		return l.signIn()
	}
	return nil
}

func (l *Login) stop() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

func (l *Login) quit() tea.Cmd {
	l.stop()
	l.over = true
	return tea.Quit
}

func (l *Login) signIn() tea.Cmd {
	l.stop()
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.run++
	run, id := l.run, l.Providers[l.sel].ID
	l.page, l.at, l.err = waitPage, false, ""
	return func() tea.Msg {
		who, err := l.Backend.SignIn(ctx, id, func(at Address) {
			if l.send != nil {
				l.send(addressMsg{run, at})
			}
		})
		return signedInMsg{run, who, err}
	}
}

// save names the account that signed in, then goes on with after.
func (l *Login) save(name string, after func() tea.Cmd) tea.Cmd {
	id, who := l.Providers[l.from].ID, l.who.Identity
	l.page, l.err, l.after = savePage, "", after
	l.input.SetValue(name)
	return func() tea.Msg {
		a, err := l.Backend.Save(id, name, who)
		return savedMsg{a, err}
	}
}

func (l *Login) showDone() tea.Cmd {
	l.page, l.again = donePage, false
	return nil
}

// leave keeps an account that signed in but has no name yet, under the
// proposed one: the gateway holds its login already.
func (l *Login) leave() tea.Cmd {
	switch {
	case l.page == savePage && l.over:
		// asked twice, do not wait for the save
		l.Unnamed, l.Err = l.identity(), "it was interrupted"
		return l.quit()
	case l.page == savePage:
		l.over, l.after = true, l.finish
		return nil
	case l.naming:
		l.over = true
		return l.save(l.who.Name, l.finish)
	}
	return l.quit()
}

// finish leaves with the account that was just saved in the transcript.
func (l *Login) finish() tea.Cmd {
	l.page = donePage
	return l.quit()
}

func (l *Login) identity() string {
	if l.who.Identity != "" {
		return l.who.Identity
	}
	return "The " + l.Providers[l.from].Label + " account"
}

func (l *Login) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		if m.Width > 0 && m.Height > 0 {
			l.width, l.height = m.Width, m.Height
		}
	case addressMsg:
		if m.run != l.run || l.page != waitPage {
			return l, nil
		}
		l.at = true
		return l, l.print(m.at)
	case signedInMsg:
		if m.run != l.run || l.page != waitPage {
			return l, nil
		}
		l.stop()
		if m.err != nil {
			l.page, l.err = pickPage, clean(m.err.Error())
			return l, nil
		}
		l.who, l.from = m.who, l.sel
		l.who.Identity = clean(l.who.Identity)
		if m.who.Known != nil {
			l.Accounts = append(l.Accounts, *m.who.Known)
			return l, l.showDone()
		}
		l.page, l.naming = namePage, true
		l.input = newInput(m.who.Name, 60)
		l.input.Focus()
	case savedMsg:
		if m.err != nil {
			l.err = clean(m.err.Error())
			if l.over {
				l.Unnamed, l.Err = l.identity(), l.err
				return l, l.quit()
			}
			l.page = namePage
			return l, nil
		}
		l.naming = false
		l.Accounts = append(l.Accounts, m.acct)
		return l, l.after()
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

// print puts the address above the question, where it stays in the
// scrollback. It is one long line for the terminal to wrap, so selecting
// it copies it in one piece.
func (l *Login) print(at Address) tea.Cmd {
	var lines []string
	label := l.Providers[l.sel].Label
	if !l.told {
		lines = append(lines, answered("Account", label), "")
	}
	l.told = false // another choice later gets its own line
	if l.NoBrowser {
		lines = append(lines, wrap("To sign in to "+label+", open this in a browser:", l.width)...)
	} else {
		lines = append(lines, wrap("Opening your browser for "+label+". If it doesn't open, go to:", l.width)...)
	}
	lines = append(lines, clean(at.URL))
	if at.Code != "" {
		lines = append(lines, "", "Enter this code there: "+paint(bold, clean(at.Code)))
	}
	return tea.Println(strings.Join(append(lines, ""), "\n"))
}

// pickKey handles a list of n: the arrows and j/k go round, a number
// chooses at once.
func pickKey(k string, sel, n int) (int, bool) {
	switch k {
	case "up", "k":
		return (sel + n - 1) % n, false
	case "down", "j":
		return (sel + 1) % n, false
	case "enter":
		return sel, true
	}
	if i := int(k[0] - '1'); len(k) == 1 && i >= 0 && i < n {
		return i, true
	}
	return sel, false
}

// yesNo is pickKey for Yes above No.
func yesNo(k string, yes bool) (bool, bool) {
	switch k {
	case "y":
		return true, true
	case "n":
		return false, true
	}
	sel := 1
	if yes {
		sel = 0
	}
	sel, ok := pickKey(k, sel, 2)
	return sel == 0, ok
}

func (l *Login) key(m tea.KeyPressMsg) tea.Cmd {
	k := m.String()
	if k == "ctrl+c" {
		return l.leave()
	}
	back := k == "left" || k == "shift+tab" || k == "esc"
	ok := false
	switch l.page {
	case pickPage:
		if k == "esc" {
			return l.leave()
		}
		if l.sel, ok = pickKey(k, l.sel, len(l.Providers)); ok {
			return l.picked()
		}
	case askPage:
		if back {
			l.page = pickPage
			return nil
		}
		if l.Yes, ok = yesNo(k, l.Yes); ok {
			l.Picked = true
			return l.quit()
		}
	case waitPage:
		switch {
		case back:
			l.stop()
			l.run++
			l.page = pickPage
		case k == "enter" && l.OnWait != nil:
			l.OnWait()
		}
	case namePage:
		switch k {
		case "up", "shift+tab":
			l.page, l.err = pickPage, ""
		case "esc":
			return l.save(l.who.Name, l.showDone)
		case "enter":
			name := l.input.Value()
			if l.Backend.Check(l.Providers[l.from].ID, name) != nil {
				return nil
			}
			return l.save(name, l.showDone)
		default:
			l.err = ""
			typeInto(&l.input, m)
		}
	case donePage:
		if k == "esc" {
			return l.quit()
		}
		if l.again, ok = yesNo(k, l.again); ok {
			if !l.again {
				return l.quit()
			}
			done := strings.Join(append(l.result(), ""), "\n")
			l.page, l.err = pickPage, ""
			return tea.Println(done)
		}
	}
	return nil
}

// picked is Enter on a provider.
func (l *Login) picked() tea.Cmd {
	l.Provider = l.Providers[l.sel].ID
	switch {
	case l.PickOnly && l.Ask != nil:
		l.page, l.err = askPage, ""
	case l.PickOnly:
		l.Picked = true
		return l.quit()
	case l.naming && l.sel == l.from:
		l.page, l.err = namePage, ""
	case l.naming:
		return l.save(l.who.Name, l.signIn)
	default:
		return l.signIn()
	}
	return nil
}

// result is how a finished sign-in reads in the transcript.
func (l *Login) result() []string {
	a := l.Accounts[len(l.Accounts)-1]
	name := a.Name
	if l.who.Known != nil {
		name += " (set up before)"
	}
	return []string{answered("Signed in", l.identity()), answered("Name", name)}
}

func (l *Login) View() tea.View {
	var lines []string
	var cursor *tea.Cursor
	add := func(s ...string) { lines = append(lines, s...) }
	para := func(style, s string) {
		for _, line := range wrap(s, l.width) {
			add(paint(style, line))
		}
	}
	item := func(on bool, label, hint string) {
		if on {
			add(paint(accent, "> "+label) + paint(faint, hint))
		} else {
			add("  " + label + paint(faint, hint))
		}
	}
	yesOrNo := func(yes bool, hintYes, hintNo string) {
		item(yes, "Yes  ", hintYes)
		item(!yes, "No   ", hintNo)
	}
	label := l.Providers[l.sel].Label

	switch {
	case l.over && l.PickOnly:
		// what stays: the answers, or nothing when the user left
		if l.Picked {
			add(answered("Account", label))
			if l.Ask != nil {
				did := l.Ask.DidYes
				if !l.Yes {
					did = l.Ask.DidNo
				}
				add(answered(l.Ask.Label, did))
			}
		}
	case l.page == pickPage && !l.over:
		if l.naming {
			para(faint, l.identity()+" is signed in to "+l.Providers[l.from].Label+". Choose that again to name it, or another to keep it as "+l.who.Name+".")
			add("")
		}
		if l.err != "" {
			para(red, "That did not work: "+l.err)
			add("")
		}
		add(paint(bold, "Which account do you want to use?"))
		wide := 0
		for _, x := range l.Providers {
			wide = max(wide, len(x.Label))
		}
		for i, x := range l.Providers {
			item(i == l.sel, fmt.Sprintf("%d. %s  ", i+1, pad(x.Label, wide)), x.Hint)
		}
		add(paint(faint, fmt.Sprintf("Up/Down or 1-%d, Enter to choose, Ctrl-C to leave", len(l.Providers))))
	case l.page == askPage:
		add(answered("Account", label), "", paint(bold, l.Ask.Title))
		yesOrNo(l.Yes, l.Ask.Yes, l.Ask.No)
		add(paint(faint, "Up/Down or y/n, Enter to choose, Left to go back"))
	case l.page == waitPage && !l.over:
		if !l.at {
			add("Starting the sign-in to " + label + "...")
			break
		}
		add("Waiting for the browser...", paint(faint, "Left to go back, Ctrl-C to leave"))
		if l.OnWait != nil {
			add(paint(faint, l.WaitKeys))
		}
	case l.page == namePage && !l.over:
		id, name := l.Providers[l.from].ID, l.input.Value()
		add(answered("Signed in", l.identity()), "", paint(bold, "Name this account. The name becomes part of its command."))
		l.input.SetWidth(l.width - 3)
		cursor = inputCursor(l.input, 2, len(lines))
		add(paint(accent, "> ") + l.input.View())
		if err := l.Backend.Check(id, name); err != nil {
			para(red, clean(err.Error()))
		} else {
			add("Command: " + paint(bold, l.Backend.Command(id, name)))
			if l.err != "" {
				para(red, "That did not work: "+l.err)
			}
		}
		add(paint(faint, "Enter to save, Up to go back, Esc to keep "+l.who.Name))
	case l.page == savePage:
		add(answered("Signed in", l.identity()), answered("Name", l.input.Value()))
		if l.over {
			para("", "Finishing "+l.Backend.Command(l.Providers[l.from].ID, l.input.Value())+", then leaving. Ctrl-C again leaves now.")
		} else {
			add("Setting up " + l.Backend.Command(l.Providers[l.from].ID, l.input.Value()) + "...")
		}
	case l.page == donePage:
		add(l.result()...)
		if !l.over {
			add("", paint(bold, "Add another account?"))
			yesOrNo(l.again, "", "")
			add(paint(faint, "Up/Down or y/n, Enter to choose"))
		}
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], l.width, "")
	}
	if l.over && len(lines) > 0 {
		// Bubble Tea clears the last line when it stops
		lines = append(lines, "")
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.Cursor = cursor
	return v
}
