// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package config

import "testing"

func TestDefaultNamesAnAccount(t *testing.T) {
	head := `version: 1
default: claude
gateways: {main: {url: "http://127.0.0.1:1", config: /x/gw.yaml}}
claude_models: {opus: claude-opus-5-6, sonnet: claude-sonnet-5-6, haiku: claude-haiku-5-5}
`
	starter := "profiles:\n  claude: {gateway: main, models: {opus: \"{opus}\", sonnet: \"{sonnet}\", haiku: \"{haiku}\", main: \"{opus}\"}}\n"
	accounts := "accounts:\n  work: {provider: claude, gateway: main, email: a@example.com}\n  home: {provider: claude, gateway: main, email: b@example.com}\n"
	own := "  claude-work: {account: work, account_models: true}\n  claude-home: {account: home, account_models: true}\n"
	for name, tc := range map[string]struct{ src, want string }{
		"no account":        {starter, "claude"},
		"the first account": {accounts + starter + own, "claude-work"},
		"your own profile":  {accounts + "profiles:\n  claude: {model: mine}\n" + own, "claude"},
	} {
		c, err := Parse([]byte(head+tc.src), "/home/test")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, ok := c.DefaultProfile(); !ok || got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
