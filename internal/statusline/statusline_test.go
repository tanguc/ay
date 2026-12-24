package statusline

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/config"
)

const cfg = `version: 1
claude_models: {opus: claude-opus-5-5, sonnet: claude-sonnet-5-5, haiku: claude-haiku-5-5}
gateways: {main: {url: "http://127.0.0.1:1", config: /x}}
accounts:
  acme: {provider: claude, gateway: main, email: jane@acme.example}
  codex-foobar: {provider: codex, gateway: main, email: jane@acme.example}
profiles:
  claude: {gateway: main, models: {opus: "{opus}", sonnet: "{sonnet}", haiku: "{haiku}"}}
  claude-acme: {account: acme, models: {opus: "{opus}", sonnet: "{sonnet}", haiku: "{haiku}"}, key_sha256: "` + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + `"}
  codex-foobar: {account: codex-foobar, model: gpt-6-luna, window: 250000, key_sha256: "` + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + `"}
  loose: {account: acme, models: {opus: "{opus}", sonnet: "{sonnet}", haiku: "{haiku}"}}
  glm: {gateway: main, model: zai/glm-5.2, label: GLM}
`

func load(t *testing.T) *config.Config {
	t.Helper()
	c, err := config.Parse([]byte(cfg), "/home/x")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEveryItemHasAFunction(t *testing.T) {
	var names []string
	for _, it := range Items {
		names = append(names, it.Name)
	}
	if !slices.Equal(names, config.StatusItems) {
		t.Errorf("%v, the config takes %v", names, config.StatusItems)
	}
}

func TestSegment(t *testing.T) {
	c := load(t)
	for profile, want := range map[string]string{
		"":             "",
		"claude":       "Claude",      // the shared key, any account
		"loose":        "Claude",      // an account without a key of its own
		"claude-acme":  "Claude acme", // pinned
		"codex-foobar": "Codex foobar",
		"glm":          "GLM",
		"gone":         "gone",
	} {
		env := map[string]string{"AY_PROFILE": profile}
		if profile == "glm" {
			env["AY_LABEL"] = "GLM"
		}
		if got := Segment(&Data{Env: env, Config: c}); got != want {
			t.Errorf("%s: %q, want %q", profile, got, want)
		}
	}
	two, err := config.Parse([]byte(strings.NewReplacer(
		`haiku: "{haiku}"}}
  claude-acme`, `haiku: "{haiku}", main: "{opus}"}}
  claude-home: {account: home, account_models: true}
  claude-acme`,
		"accounts:\n", "accounts:\n  home: {provider: claude, gateway: main, email: joe@acme.example}\n").Replace(cfg)), "/home/x")
	if err != nil {
		t.Fatal(err)
	}
	if got := Segment(&Data{Env: map[string]string{"AY_PROFILE": "claude"}, Config: two}); got != "all Claude accounts" {
		t.Errorf("two accounts: %q", got)
	}
	if got := Segment(&Data{Env: map[string]string{"AY_PROFILE": "codex-foobar"}}); got != "codex-foobar" {
		t.Errorf("without a config: %q", got)
	}
}

func TestRender(t *testing.T) {
	c := load(t)
	codex := map[string]string{"AY_PROFILE": "codex-foobar", "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "250000"}
	const in = `{"model":{"id":"gpt-6-luna[1m]","display_name":"GPT-6 Luna (foobar)"},"context_window":{"context_window_size":1000000,"used_percentage":5,"current_usage":{"input_tokens":1000,"cache_read_input_tokens":49000}},"cost":{"total_cost_usd":0.126},"effort":{"level":"high"},"cwd":"/work/shop"}`
	all := config.Statusline{Items: config.StatusItems}
	for _, tc := range []struct {
		name string
		s    config.Statusline
		env  map[string]string
		in   string
		want string
	}{
		{"default, against the real window", config.Statusline{}, codex, in, "Codex foobar | GPT-6 Luna | 20% context"},
		{"after /model", config.Statusline{}, codex, strings.ReplaceAll(in, "gpt-6-luna[1m]", "gpt-5.6-terra"), "Codex foobar | GPT-5.6 Terra | 20% context"},
		{"everything", all, codex, in, "Codex foobar | GPT-6 Luna | 20% context | shop | effort high | ~$0.13"},
		{"Claude's own window", config.Statusline{}, map[string]string{"AY_PROFILE": "claude"}, `{"model":{"id":"claude-opus-5-5"},"context_window":{"context_window_size":200000,"used_percentage":8}}`, "Claude | Opus 5.5 | 8% context"},
		{"outside ay", config.Statusline{}, nil, `{"model":{"id":"x","display_name":"X (beta)"}}`, "X (beta)"},
		{"before the first answer", config.Statusline{}, codex, `{"model":{"id":"gpt-6-luna"},"context_window":{"context_window_size":200000,"used_percentage":null,"current_usage":null,"total_input_tokens":0}}`, "Codex foobar | GPT-6 Luna"},
		{"wrong types", all, codex, `{"model":7,"context_window":{"used_percentage":"x","current_usage":[]},"cost":{"total_cost_usd":"1"},"effort":null,"cwd":{}}`, "Codex foobar"},
		{"not JSON", config.Statusline{}, codex, `{"model":`, "Codex foobar"},
		{"no input", config.Statusline{}, codex, ``, "Codex foobar"},
		{"control characters", config.Statusline{Items: []string{"model"}}, nil, `{"model":{"id":"","display_name":"a\u001b[2J\u001b]0;t\u0007b\nc"}}`, "abc"},
		{"narrow", config.Statusline{}, map[string]string{"AY_PROFILE": "codex-foobar", "COLUMNS": "30"}, in, "Codex foobar | GPT-6 Luna"},
		{"very narrow", config.Statusline{}, map[string]string{"AY_PROFILE": "codex-foobar", "COLUMNS": "12"}, in, "Codex..."},
	} {
		if got := Render(tc.s, &Data{In: Parse([]byte(tc.in)), Env: tc.env, Config: c}, false); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := Render(config.Statusline{}, &Data{In: Parse([]byte(in)), Env: codex, Config: c}, true); got != "\x1b[1;35mCodex foobar\x1b[0m\x1b[2m | \x1b[0mGPT-6 Luna\x1b[2m | \x1b[0m20% context" {
		t.Errorf("colours: %q", got)
	}
	if Colours(map[string]string{"NO_COLOR": "1"}) || !Colours(nil) {
		t.Error("NO_COLOR")
	}
}

// Claude Code may keep its end of the pipe open
func TestReadDoesNotWaitForTheEnd(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	go w.Write([]byte(`{"cwd":"/a"}`))
	start := time.Now()
	if got := Read(r); string(got) != `{"cwd":"/a"}` {
		t.Errorf("got %q", got)
	}
	silent, w2 := io.Pipe()
	defer w2.Close()
	if Read(silent) != nil || time.Since(start) > 3*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	if Read(bytes.NewReader(bytes.Repeat([]byte("["), 2<<20))) != nil {
		t.Error("endless input")
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBranch(t *testing.T) {
	d := t.TempDir()
	write(t, d+"/repo/.git/HEAD", "ref: refs/heads/feat/x\n")
	write(t, d+"/repo/sub/f", "")
	write(t, d+"/tree/.git", "gitdir: "+d+"/repo/.git/worktrees/tree\n")
	write(t, d+"/repo/.git/worktrees/tree/HEAD", strings.Repeat("ab", 20)+"\n")
	for dir, want := range map[string]string{"/repo/sub": "feat/x", "/tree": "abababa", "": ""} {
		if got := branch(d + dir); got != want {
			t.Errorf("%s: %q", dir, got)
		}
	}
}

func TestFindEveryScope(t *testing.T) {
	const line = `{"statusLine":{"type":"command","command":"npx -y ccstatusline@latest"}}`
	for _, tc := range []struct{ name, file, body, scope, tool string }{
		{"none", "home/.claude/settings.json", `{"model":"opus"}`, "", ""},
		{"null", "home/.claude/settings.json", `{"statusLine":null}`, "", ""},
		{"user", "home/.claude/settings.json", line, "user", "ccstatusline"},
		{"config dir", "alt/settings.json", `{"statusLine":{"command":"~/mine.sh"}}`, "user", ""},
		{"project", "repo/.claude/settings.json", line, "project", "ccstatusline"},
		{"start folder", "repo/sub/.claude/settings.json", line, "project", "ccstatusline"},
		{"local", "repo/.claude/settings.local.json", line, "local", "ccstatusline"},
		{"managed", "managed/managed-settings.json", line, "managed", "ccstatusline"},
		{"managed drop-in", "managed/managed-settings.d/10-x.json", line, "managed", "ccstatusline"},
		{"managed profile", "managed/jane/com.anthropic.claudecode.plist", "bplist00\x00statusLine\x01", "managed", ""},
	} {
		d := t.TempDir()
		write(t, d+"/repo/.git/HEAD", "ref: refs/heads/main\n")
		write(t, d+"/repo/sub/f", "")
		write(t, filepath.Join(d, tc.file), tc.body)
		p := Places{Home: d + "/home", Cwd: d + "/repo/sub", Managed: []string{d + "/managed"}}
		if tc.name == "config dir" {
			p.Config = d + "/alt"
		}
		got, err := Find(p)
		if err != nil || got.Scope != tc.scope || got.Tool != tc.tool {
			t.Errorf("%s: %+v %v", tc.name, got, err)
		}
	}
	// a worktree uses the local file of the main checkout
	d := t.TempDir()
	write(t, d+"/repo/.claude/settings.local.json", line)
	write(t, d+"/tree/.git", "gitdir: "+d+"/repo/.git/worktrees/tree\n")
	if got, _ := Find(Places{Home: d, Cwd: d + "/tree"}); got.Scope != "local" {
		t.Errorf("worktree: %+v", got)
	}
	// unknown is not none
	for _, f := range []string{"/home/.claude/settings.json", "/repo/.claude/settings.local.json", "/m/managed-settings.json"} {
		d := t.TempDir()
		write(t, d+"/repo/.git/HEAD", "ref: refs/heads/main\n")
		write(t, d+f, `{"statusLine":`)
		if _, err := Find(Places{Home: d + "/home", Cwd: d + "/repo", Managed: []string{d + "/m"}}); err == nil {
			t.Errorf("%s: no error", f)
		}
	}
}

func TestImportCC(t *testing.T) {
	d := t.TempDir()
	write(t, d+"/.config/ccstatusline/settings.json", `{"version":3,"lines":[[{"id":"1","type":"git-branch"},{"id":"2","type":"separator","character":"·"},{"id":"3","type":"model"},{"id":"4","type":"flex-separator"},{"id":"5","type":"custom-command","commandPath":"touch /tmp/ran"}],[{"id":"6","type":"context-percentage"},{"id":"7","type":"context-length"},{"id":"8","type":"session-cost"},{"id":"9","type":"git-changes"}],[]]}`)
	im, err := ImportCC(d)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(im.Items, ","); got != "account,branch,model,context,cost" {
		t.Errorf("items %s", got)
	}
	if im.Separator == nil || *im.Separator != " · " || strings.Join(im.Left, ",") != "custom-command,git-changes" {
		t.Errorf("%+v", im)
	}
}
