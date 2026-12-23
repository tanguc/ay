// Package texts holds every sentence of the sign-in and setup questions,
// so the wording can change in one place. %s are filled in by the caller.
package texts

// the provider list
const (
	WhichAccount = "Which account do you want to use?"
	ListKeys     = "Up/Down or 1-%d, Enter to choose, Ctrl-C to leave"
	ListBackKeys = "Up/Down or 1-%d, Enter to choose, Left to go back"
	SignedInFrom = "%s is signed in to %s. Choose that again to name it, or another to keep it as %s."
	Failed       = "That did not work: %s"
)

// Hints says what each provider needs, next to its name.
var Hints = map[string]string{
	"claude":  "Pro, Max or Team plan",
	"codex":   "ChatGPT plan, free or paid",
	"copilot": "GitHub account with Copilot",
}

// the GitHub of a Copilot account
const (
	WhichGitHub   = "Where is your GitHub account?"
	GitHubCom     = "github.com"
	Company       = "Company GitHub"
	CompanyHint   = "an address ending in .ghe.com"
	CompanyIs     = "Company address"
	CompanyHelp   = "Such as acme.ghe.com. Pasting any page of it works too."
	CompanyKeys   = "Enter to go on, Up to go back"
	CompanyResult = "GitHub: %s"
	CompanyLogin  = "Your company's own sign-in page may come first."
)

// labels of the answered lines
const (
	Account  = "Account"
	GitHub   = "GitHub"
	SignedIn = "Signed in"
	Name     = "Name"
	Models   = "Models"
	Renewed  = "This is already %s; its sign-in was renewed."
	SomeUser = "The %s account"
)

// yes and no questions
const (
	Yes         = "Yes"
	No          = "No"
	YesNoKeys   = "Up/Down or y/n, Enter to choose"
	BackKeys    = ", Left to go back"
	AddAnother  = "Add another account?"
	ClaudeCode  = "Claude Code"
	ClaudeGet   = "Claude Code is not on this Mac. Install it?"
	ClaudeGetY  = "with Anthropic's own installer"
	ClaudeGetN  = "ay cannot start without it"
	DidGet      = "install it"
	DidNotGet   = "don't install it"
	ClaudeNew   = "Claude Code is too old. Update it?"
	ClaudeNewY  = "with claude update"
	ClaudeNewN  = "ay cannot start without a newer one"
	DidUpdate   = "update it"
	DidntUpdate = "don't update it"
)

// the browser
const (
	Starting      = "Starting the sign-in to %s..."
	BrowserOpens  = "Opening your browser for %s. If it doesn't open, go to:"
	OpenYourself  = "To sign in to %s, open this in a browser:"
	EnterCode     = "Enter this code there: %s"
	PasteCallback = "If the last page doesn't load there, copy its address and paste it here."
	Pasted        = "Got the address, finishing. This can take 15 seconds."
	Waiting       = "Waiting for the browser..."
	WaitKeys      = "Left to go back, Ctrl-C to leave"
	WaitKeysOnly  = "Ctrl-C to leave"
)

// the name
const (
	NameIt    = "Name this account. The name becomes part of its command."
	Command   = "Command: %s"
	NameKeys  = "Enter to save, Up to go back, Esc to keep %s"
	SettingUp = "Setting up %s..."
	Finishing = "Finishing %s, then leaving. Ctrl-C again leaves now."
	Stopped   = "it was interrupted"
)

// the end. The commands to type stand on lines of their own below these
const (
	Type          = "To start, type:"
	TypeNew       = "Open a new terminal and type:"
	TypeOne       = "To start, type one of:"
	TypeNewOne    = "Open a new terminal and type one of:"
	NoAccount     = "No account was added. To add one later, type:"
	NoAccountYet  = "No account was added."
	Login         = "ay login"
	NotSaved      = "%s is signed in but could not be set up: %s"
	NotReady      = "%s is signed in, but not ready yet. To finish it, run: ay login %s"
	StepOne       = "1. "
	StepTwo       = "2. "
	Install       = "Install Claude Code:"
	Update        = "Update Claude Code:"
	GetClaude     = "curl -fsSL https://claude.ai/install.sh | bash"
	UpdateClaude  = "claude update"
	AddPath       = "ay is not on your PATH. To type its commands without their folder, add this line to the startup file of your shell:"
	NoPrompts     = "Claude Code will run commands and edit files without asking you. To let it use its own permission mode, set skip_permissions: false in %s. The first time, Claude Code asks you to confirm this: choose \"Yes, I accept\"."
	NothingDone   = "Nothing was installed or changed. To install without signing in, add --no-login; ay login then does it when you are ready."
	CannotAskHere = "cannot ask here, %s"
)

// the status line
const (
	StatusLine     = "Status line"
	HaveLine       = "You already have a status line (%s). Use AyStack's in ay sessions?"
	YourOwn        = "your own"
	LineYes        = "account, model and context; plain claude keeps yours"
	LineNo         = "keep mine"
	DidLineYes     = "AyStack's in ay sessions"
	DidLineNo      = "yours"
	LineUndo       = "To go back to yours: ay statusline keep-mine"
	LineLeft       = "Not in AyStack's line, from %s: %s"
	LineNotSaved   = "The answer could not be saved: %s"
	LineManaged    = "Your organization sets the status line of Claude Code, so ay sessions show that one."
	LineKept       = "You have a status line (%s, %s settings) and ay sessions keep it. To use AyStack's: ay statusline replace"
	LineUnreadable = "ay sessions get no status line from AyStack, because ay cannot tell whether you have one: %s"
	LineRestart    = "Sessions that are running keep the line they started with."
)
