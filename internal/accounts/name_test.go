package accounts

import "testing"

func TestBaseName(t *testing.T) {
	for _, tc := range []struct{ ident, provider, want string }{
		{"jane@acme.example", "claude", "acme"},
		{"jane@eu.acme.example", "claude", "acme"},
		{"jane@acme.co.uk", "claude", "acme"},
		{"me@example.com", "claude", "example"},
		{"x@Big_Corp.example", "claude", "big-corp"},
		{"jane.doe@gmail.com", "claude", "jane"},
		{"Jane.Doe+ai@googlemail.com", "codex", "jane"},
		{"j.doe@outlook.com", "claude", "j-doe"},
		{"john_smith@icloud.com", "claude", "john"},
		{"sam@proton.me", "claude", "sam"},
		{"ana@yahoo.co.uk", "claude", "ana"},
		{"x@mail.acme.example", "claude", "acme"},
		{"octo-cat", "copilot", "octo-cat"},
		{"Octo_Cat", "copilot", "octo-cat"},
		{"", "codex", "codex"},
		{"___@gmail.com", "claude", "claude"},
		{"a-very-long-name-that-goes-on-and-on-and-on-and-on@gmail.com", "claude", "a-very-long-name-that-goes-on-and-on-and"},
	} {
		if got := BaseName(tc.ident, tc.provider); got != tc.want {
			t.Errorf("BaseName(%q, %s) = %q, want %q", tc.ident, tc.provider, got, tc.want)
		}
	}
}

func TestProposeNameSuffix(t *testing.T) {
	used := map[string]bool{"acme": true, "acme-2": true}
	if got := ProposeName("jane@acme.example", "claude", func(n string) bool { return used[n] }); got != "acme-3" {
		t.Errorf("got %q", got)
	}
	if got := ProposeName("jane@acme.example", "claude", func(string) bool { return false }); got != "acme" {
		t.Errorf("got %q", got)
	}
}
