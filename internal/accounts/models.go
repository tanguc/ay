package accounts

import (
	"slices"
	"strings"

	"github.com/tanguc/ay/internal/config"
)

// choice is what a provider's profile runs: model ids per tier, best
// first, and the largest window that is safe on them. The order is ours;
// which ids an account has comes from the gateway.
type choice struct {
	opus, sonnet, haiku []string
	main                string // the tier claude code starts on
	window, pct         int
	windows             map[string]int // ids that take less than window
}

var choices = map[string]choice{
	// 272K context on every plan
	"codex": {
		opus:   []string{"gpt-6.2-sol", "gpt-6.1-sol", "gpt-6-sol", "gpt-6-luna", "gpt-5.6-luna"},
		sonnet: []string{"gpt-6.1-terra", "gpt-6-luna", "gpt-5.6-luna"},
		haiku:  []string{"gpt-5.6-luna", "gpt-6-luna"},
		main:   "opus",
		window: 250000,
		pct:    90,
	},
	// copilot caps prompts at 200K, 100K for haiku, whatever the model takes
	"copilot": {
		opus:    []string{"copilot/claude-opus-5.5", "copilot/claude-opus-5", "copilot/gpt-6.2-sol", "copilot/gpt-6.1-sol"},
		sonnet:  []string{"copilot/claude-sonnet-5.5", "copilot/claude-sonnet-5", "copilot/gpt-6.1-terra", "copilot/gpt-6-luna"},
		haiku:   []string{"copilot/claude-haiku-5.5", "copilot/claude-haiku-4.5", "copilot/gpt-6-luna", "copilot/gpt-5.6-luna"},
		main:    "sonnet",
		window:  190000,
		windows: map[string]int{"copilot/claude-haiku-5.5": 95000, "copilot/claude-haiku-4.5": 95000},
	},
	// 1M context
	"antigravity": {
		opus:   []string{"gemini-4-hydrogen-xhigh", "gemini-4-argon-high", "gemini-4-carbon-high", "gemini-4-neon-xhigh"},
		sonnet: []string{"gemini-3.8-flash-tiered", "gemini-3.8-flash-high", "gemini-3-flash"},
		haiku:  []string{"gemini-3.5-flash-lite", "gemini-3.1-flash-lite", "gemini-3-flash"},
		main:   "opus",
		window: 950000,
	},
}

// Pick is the models and window of a new profile.
type Pick struct {
	Models      config.Models
	Window, Pct int
}

// PickModels chooses a provider's opus, sonnet and haiku among the ids an
// account lists. A tier with none of its own takes another tier's. ok is
// false when the account lists none of the ids ay knows.
func PickModels(provider string, listed []string) (Pick, bool) {
	ch := choices[provider]
	first := func(ids []string) string {
		for _, id := range ids {
			if slices.Contains(listed, id) {
				return id
			}
		}
		return ""
	}
	or := func(ids ...string) string {
		for _, id := range ids {
			if id != "" {
				return id
			}
		}
		return ""
	}
	o, s, h := first(ch.opus), first(ch.sonnet), first(ch.haiku)
	m := config.Models{Opus: or(o, s, h), Sonnet: or(s, h, o), Haiku: or(h, s, o)}
	if m.Opus == "" {
		return Pick{}, false
	}
	m.Main = m.Get(ch.main)
	p := Pick{Models: m, Window: ch.window, Pct: ch.pct}
	if w := ch.windows[m.Main]; w > 0 {
		p.Window = w
	}
	return p, true
}

// Limit lowers the window to fit a prompt limit the gateway reports, with
// a margin for the reply. 0 is no known limit.
func (p *Pick) Limit(tokens int) {
	if w := tokens / 100 * 95; w > 0 && w < p.Window {
		p.Window = w
	}
}

// Example is a pick to show when the account lists nothing ay knows.
func Example(provider string) Pick {
	ch := choices[provider]
	return Pick{Models: config.Models{Opus: ch.opus[0], Sonnet: ch.sonnet[0], Haiku: ch.haiku[0]}, Window: ch.window}
}

// Unlisted returns the models of m the account does not list, without
// claude code's [1m] suffix.
func Unlisted(m config.Models, listed []string) []string {
	var out []string
	for _, t := range append(slices.Clone(config.Tiers), "main") {
		id := strings.TrimSuffix(m.Get(t), "[1m]")
		if id != "" && !slices.Contains(listed, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
