package accounts

import (
	"testing"

	"github.com/tanguc/ay/internal/config"
)

func TestBaseName(t *testing.T) {
	for _, tc := range []struct{ ident, want string }{
		{"jane@acme.example", "acme"},
		{"jane@eu.acme.example", "acme"},
		{"jane@acme.co.uk", "acme"},
		{"me@example.com", "example"},
		{"x@Big_Corp.example", "big-corp"},
		{"jane.doe@gmail.com", "jane"},
		{"Jane.Doe+ai@googlemail.com", "jane"},
		{"j.doe@outlook.com", "j-doe"},
		{"john_smith@icloud.com", "john"},
		{"sam@proton.me", "sam"},
		{"ana@yahoo.co.uk", "ana"},
		{"x@mail.acme.example", "acme"},
		{"octo-cat", "octo-cat"},
		{"Octo_Cat", "octo-cat"},
		{"", "main"},
		{"___@gmail.com", "main"},
		{"a-very-long-name-that-goes-on-and-on-and-on-and-on@gmail.com", "a-very-long-name-that-goes-on-and-on-and"},
	} {
		if got := BaseName(tc.ident); got != tc.want {
			t.Errorf("BaseName(%q) = %q, want %q", tc.ident, got, tc.want)
		}
	}
}

func namesConfig(t *testing.T) *config.Config {
	t.Helper()
	c, err := config.Parse([]byte(`version: 1
claude_models: {opus: o, sonnet: s, haiku: h}
gateways: {main: {url: "http://127.0.0.1:1", config: /x/gw.yaml}}
accounts:
  acme: {provider: claude, gateway: main, email: a@acme.example}
  claude-lab: {provider: claude, gateway: main, email: b@lab.example}
  old: {provider: codex, gateway: main, email: c@old.example}
  codex-acme: {provider: codex, gateway: main, email: a@acme.example}
profiles:
  claude-own: {model: m}
  gemini-own: {model: m}
`), "/home/test")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProposeNameOfACompany(t *testing.T) {
	c := &config.Config{Accounts: map[string]*config.Account{}}
	if got := ProposeName(c, "copilot", "acme.ghe.com", "jane"); got != "acme" {
		t.Errorf("got %q", got)
	}
	c.Accounts["copilot-acme"] = &config.Account{Provider: "copilot"}
	if got := ProposeName(c, "copilot", "acme.ghe.com", ""); got != "acme-2" {
		t.Errorf("got %q", got)
	}
}

func TestProposeName(t *testing.T) {
	c := namesConfig(t)
	for _, tc := range []struct{ provider, ident, want string }{
		{"claude", "z@acme.example", "acme-2"},
		{"codex", "z@acme.example", "acme-2"},
		{"antigravity", "z@acme.example", "acme"},
		{"copilot", "codex", "codex-2"},
		{"codex", "", "main"},
		{"claude", "z@own.example", "own-2"},
	} {
		if got := ProposeName(c, tc.provider, "", tc.ident); got != tc.want {
			t.Errorf("%s %s: %q, want %q", tc.provider, tc.ident, got, tc.want)
		}
	}
}

func TestNameTakenAndNewKey(t *testing.T) {
	c := namesConfig(t)
	for _, tc := range []struct{ provider, name, key, taken string }{
		{"claude", "new", "new", ""},
		{"claude", "lab", "", "claude account lab already exists"},
		{"claude", "old", "claude-old", ""}, // codex has the plain key
		{"claude", "personal", "claude-personal", ""},
		{"claude", "codex-x", "claude-codex-x", ""},
		{"claude", "own", "", "profile claude-own already exists"},
		{"codex", "new", "codex-new", ""},
		{"codex", "old", "", "codex account old already exists"},
		{"codex", "acme", "", "codex account acme already exists"},
		{"copilot", "acme", "copilot-acme", ""},
		{"antigravity", "acme", "gemini-acme", ""},
		{"antigravity", "own", "", "profile gemini-own already exists"},
	} {
		err := NameTaken(c, tc.provider, tc.name)
		if tc.taken != "" {
			if err == nil || err.Error() != tc.taken {
				t.Errorf("%s %s: %v, want %s", tc.provider, tc.name, err, tc.taken)
			}
			continue
		}
		if key := NewKey(c, tc.provider, tc.name); err != nil || key != tc.key {
			t.Errorf("%s %s: key %q, %v", tc.provider, tc.name, key, err)
		}
	}
	for name, ok := range map[string]bool{"a": true, "a-1": true, "": false, "A": false, "a b": false, "codex": false, "gemini": false, "list": true} {
		if err := ValidName(name); (err == nil) != ok {
			t.Errorf("ValidName(%q) = %v", name, err)
		}
	}
}

func TestCleanName(t *testing.T) {
	for _, tc := range []struct{ provider, in, want string }{
		{"codex", " codex-foo ", "foo"}, {"codex", "foo", "foo"}, {"claude", "codex-foo", "codex-foo"},
		{"antigravity", "gemini-foo", "foo"}, {"antigravity", "antigravity-foo", "foo"},
	} {
		if got := CleanName(tc.provider, tc.in); got != tc.want {
			t.Errorf("%s %q: %q", tc.provider, tc.in, got)
		}
	}
}

func TestPickModels(t *testing.T) {
	if _, ok := PickModels("codex", []string{"gpt-9", "gemini-4-hydrogen-xhigh"}); ok {
		t.Error("picked a model of another provider")
	}
	// one model fills every slot; haiku takes half the prompt on copilot
	p, ok := PickModels("copilot", []string{"copilot/claude-haiku-4.5"})
	if m := p.Models; !ok || m.Opus != m.Haiku || m.Sonnet != m.Haiku || m.Main != "copilot/claude-haiku-4.5" || p.Window != 95000 {
		t.Errorf("%+v %v", p, ok)
	}
	p.Limit(0)
	p.Limit(1000000)
	if p.Window != 95000 {
		t.Errorf("window %d", p.Window)
	}
}
