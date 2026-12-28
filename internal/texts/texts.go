// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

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
	OpenLink      = "To sign in to %s, open this link in your browser:"
	EnterCode     = "Enter this code there: %s"
	PasteCallback = "If the last page doesn't load there, copy its address and paste it here."
	Pasted        = "Got the address, finishing. This can take 15 seconds."
	Waiting       = "Waiting for you to sign in..."
	OpenKey       = "Enter to open it here, "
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

// the models. Claude Code calls the slots opus, sonnet, haiku and fable
const (
	WhichModels   = "Which models should %s use?"
	AskingModels  = "Asking the gateway which models this account has..."
	UseThese      = "Use these"
	StartsOn      = "Starts on"
	WhichStart    = "Which one does it start on? /model changes it in a session."
	NoModel       = "none"
	ModelNow      = "now"
	ModelWas      = "was %s"
	ModelsKeys    = "Enter to accept, Up/Down and Enter to change one, "
	ModelKeys     = "Up/Down, Enter to choose, Left to go back"
	KeysBack      = "Left to go back"
	KeysLeave     = "Esc to leave it as it is"
	MoreAbove     = "... %d more above"
	MoreBelow     = "... %d more below"
	OneModel      = "This account has one model for Claude Code, so every row uses it."
	FewModels     = "This account has two models for Claude Code, so some rows share one."
	ModelsGone    = "No longer in this account: %s. Those rows have a new proposal."
	ClaudeList    = "Claude does not say which models your plan includes. This is the gateway's general list."
	ChatGPTPlan   = "The gateway's list for the ChatGPT %s plan."
	ChatGPTList   = "The gateway's general ChatGPT list. Your plan may not have all of them."
	DefaultModel  = "Default (%s)"
	DefaultMoves  = "moves to new versions"
	ShortModel    = "shorter conversations"
	ShortHaiku    = "background work, shorter conversations"
	ModelsSaved   = "Models saved. A session that is running keeps the ones it started with."
	ModelsAsWere  = "The models stay as they were."
	ModelsChange  = "To change them, type: ay models %s"
	ModelsMissing = "the account does not list %s; choose others with ay models %s"
)

// the commands per family of models
const (
	Families       = "Families"
	WhichCommand   = "Which command do you want to change?"
	WhatToDo       = "What do you want to do with %s?"
	MenuKeys       = "Up/Down, Enter to choose, Esc to leave it as it is"
	FieldKeys      = "Enter to save, Esc to leave it as it is"
	FamilyModels   = "Choose its models"
	FamilyRename   = "Rename it"
	FamilyNewName  = "What should %s be called?"
	FamiliesHere   = "A command per family of its models:"
	FamiliesOffer  = "It has models of several makers: %s. For a command per family, sign in again: ay login %s"
	FamiliesChange = "To change or rename one, type: ay models %s"
	SameAsStrong   = "the same as Strong"
	HardestUse     = "the hardest problems"
	FamiliesNew    = "%s has models of several makers, so each family has a command too. To change or rename one: ay models %s"
	FamilyMore     = "More %s models: %s"
	FamilyStart    = "To start one: %s --model %s"
	FamilyExtra    = "To have one in /model too: ay models %s --extra %s"
	CopilotRefuses = "Copilot lists models that it can refuse. ay leaves one out once somebody tried it and it was refused."
	FamilyRefused  = "Refused by the provider when somebody used them: %s"
	FamilySaved    = "Saved. A session that is running keeps what it started with."
	FamilyAsWere   = "Nothing was changed."
	FamilyLogin    = "ay login %s makes it"
	FamilySmall    = "ay makes one from %d models on; for fewer, add a family of your own to config.yaml"
	FamilyAlone    = "the account has no other family of %d or more models"
	FamilyNone     = "%s: no command for its %s models: %s. To give it another name, type: ay models %s --name <name>"
	FamilyOld      = "The gateway did not say what this account has now (%s). This is the list from %s."
)

// SlotLabel, SlotUse and SlotWord name a slot of Claude Code: its row, what
// it is for, and one word for it.
var (
	SlotLabel = map[string]string{"fable": "Hardest (fable)", "opus": "Strong (opus)", "sonnet": "Everyday (sonnet)", "haiku": "Fast (haiku)", "extra": "Extra"}
	SlotUse   = map[string]string{"fable": "optional", "opus": "hard problems", "sonnet": "most work", "haiku": "small tasks, background work", "extra": "one more row in /model"}
	SlotWord  = map[string]string{"fable": "hardest", "opus": "strong", "sonnet": "everyday", "haiku": "fast"}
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

// one command for several accounts
const (
	Hybrid       = "At the limit"
	HybridAsk    = "When %s is at its limit, go on with %s?"
	HybridYes    = "with one more command, %s"
	HybridNo     = "to do it later: ay hybrid %s"
	HybridNone   = "No command goes on with another account at a limit yet. To make one: ay hybrid <first account> <second account>"
	HybridIs     = "%s uses %s"
	HybridOther  = "%s uses %s. Their order was changed on the gateway (%s)."
	HybridFailed = "%s could not be made: %s"
	HybridRemove = "Remove %s? Sessions that run on it stop working. The accounts and their own commands stay."
	HybridShrank = "%s goes on without %s"
	HybridGone   = "%s removed, it needs two accounts"
)

// client keys
const (
	RemoveKey   = "Remove key %s from gateway %s? It reaches %s, and whoever uses it is refused from then on."
	SignOut     = "Sign account %s out of gateway %s? Its key belongs to scope %s: every other program that uses this key loses the account too."
	KeyStays    = "Nothing was removed."
	PauseKey    = "Pause key %s on gateway %s? Whoever uses it is refused until you run ay key resume %s."
	RenewKey    = "Give key %s on gateway %s a new key? The old one stops working at once; ay key renew %s --overlap 7d lets it work a week longer."
	LimitKey    = "Change the rules of key %s on gateway %s? With them %s."
	KeySame     = "Nothing was changed."
	KeyOnce     = "This is the only time ay shows the key:"
	KeyInactive = "warning: account-scope is not active on gateway %s, so nothing limits these keys to their accounts"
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
