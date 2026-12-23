package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/ui"
)

const demoURL = "https://example.com/oauth/authorize?client_id=x&state=0123456789abcdef&padding=0123456789012345678901234567890123456789"

// slowGateway is a login as the real one prints it. It writes the
// credential once the file "go" is there, or a line came on stdin.
func (p *pinHarness) slowGateway(t *testing.T, fail string) {
	t.Helper()
	script := fmt.Sprintf(`#!/bin/bash
echo "$@" >>"%[1]s/args"
echo $$ >"%[1]s/pid"
case "$*" in
*-copilot-login*) echo "Open https://example.com/login/device and enter Copilot device code: ABCD-1234"
	file=copilot-1.json body='{"type":"copilot","username":"foobar"}' ;;
*-codex-login*) file=codex-foobar@gmail.com.json body='{"type":"codex","email":"foobar@gmail.com"}' ;;
*) file=claude-foobar@gmail.com.json body='{"type":"claude","email":"foobar@gmail.com","access_token":"fake-a","refresh_token":"fake-r"}' ;;
esac
case "$*" in *-copilot-login*) ;; *)
	echo "To authenticate from a remote machine, an SSH tunnel may be required."
	echo "  ssh -L 1:127.0.0.1:1 root@192.0.2.1 -p 22"
	echo "Visit the following URL to continue authentication:"
	echo "%[2]s"
	echo "Waiting for authentication callback..." ;;
esac
if [ -n "%[3]s" ]; then
	echo "[2026-12-23 10:00:00] [--------] [error] [login.go:1] %[3]s"
	exit 0
fi
while [ ! -e "%[1]s/go" ]; do
	if read -r -t 1 line; then echo "$line" >"%[1]s/pasted"; break; fi
done
rm -f "%[1]s/go"
echo "$body" >"%[1]s/auth/$file"
`, p.dir, demoURL, fail)
	if err := os.WriteFile(filepath.Join(p.dir, "fake-gateway"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(p.dir, "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "open"), []byte("#!/bin/sh\necho \"$1\" >>\""+p.dir+"/opened\"\n"), 0o755)
}

func (p *pinHarness) signedIn(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.dir, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (p *pinHarness) terminal(t *testing.T, env []string, args ...string) *session {
	t.Helper()
	return startAy(t, 80, 40, append([]string{"AY_CONFIG=" + p.dir + "/config.yaml", "PATH=" + p.dir + "/bin:/usr/bin:/bin"}, env...), args...)
}

func (p *pinHarness) gatewayGone(t *testing.T) {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(p.read(t, "pid")))
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("the gateway login %d is still running", pid)
}

func TestLoginOnATerminal(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	s := p.terminal(t, nil, "login")
	s.see("> 1. Claude")
	if strings.Contains(s.screen(), "Gemini") {
		t.Error("Gemini is offered")
	}
	s.keys(kEnter)
	s.see("Waiting for the browser...")
	p.signedIn(t)
	s.see("Command: ay-claude-foobar")
	s.keys("2", kEnter)
	s.see("Add another account?")
	s.keys("n")
	out := s.end(0)
	if !strings.HasSuffix(out, "\nOpen a new terminal and type:\n\n  ay-claude-foobar2") {
		t.Errorf("the end:\n%s", out)
	}
	for _, bad := range []string{"pin ", "written to", "SSH", "Visit"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q leaked into:\n%s", bad, out)
		}
	}
	if got := p.read(t, "opened"); got != demoURL+"\n" {
		t.Errorf("opened %q", got)
	}
	if got := p.read(t, "args"); !strings.HasSuffix(got, "-claude-login -no-browser\n") {
		t.Errorf("gateway args %q", got)
	}
	c := p.config(t)
	if a := c.Accounts["foobar2"]; a == nil || a.Email != "foobar@gmail.com" || c.Profiles["claude-foobar2"] == nil || c.Default != "claude-foobar2" {
		t.Errorf("config:\n%s", p.configText(t))
	}

	// the same account again keeps its name, with nothing to ask
	s = p.terminal(t, nil, "login", "foobar2")
	s.see("Waiting for the browser...")
	p.signedIn(t)
	wantLines(t, s.end(0), "Name          foobar2 (set up before)", "type:\n\n  ay-claude-foobar2")
	if n := len(p.config(t).Accounts); n != 1 {
		t.Errorf("%d accounts", n)
	}
}

func TestLoginTerminalFlags(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	s := p.terminal(t, nil, "login", "--provider", "claude", "--name", "mine", "--no-browser")
	s.see("To sign in to Claude, open this in a browser:")
	s.see("Waiting for the browser...")
	p.signedIn(t)
	wantLines(t, s.end(0), "Name          mine", "type:\n\n  ay-claude-mine")
	if p.read(t, "opened") != "" {
		t.Error("--no-browser opened one")
	}
	// taken: refused before any login
	s = p.terminal(t, nil, "login", "--provider", "claude", "--name", "claude-mine")
	s.see("Waiting for the browser...") // it is that account, so signed in again
	s.keys("\x03")
	wantLines(t, s.end(130), "No account was added")
	p.gatewayGone(t)
}

func TestLoginOverSSHTakesThePastedAddress(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	s := p.terminal(t, []string{"SSH_CONNECTION=192.0.2.1 1 192.0.2.2 22"}, "login", "claude")
	s.see("paste it here")
	s.see("Waiting for the browser...")
	s.keys("\x1b[200~http://localhost:54545/callback?code=a&state=b\x1b[201~")
	s.see("Command: ay-claude-foobar")
	if got := p.read(t, "pasted"); got != "http://localhost:54545/callback?code=a&state=b\n" || p.read(t, "opened") != "" {
		t.Errorf("pasted %q, opened %q", got, p.read(t, "opened"))
	}
	s.keys("\x03") // keeps the account under the proposed name
	wantLines(t, s.end(0), "Name          foobar", "type:\n\n  ay-claude-foobar")
}

func TestLoginGoingBackStopsTheGateway(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	s := p.terminal(t, nil, "login")
	s.see("Which account")
	s.keys("1")
	s.see("Waiting for the browser...")
	s.keys(kLeft)
	s.see("Which account")
	p.gatewayGone(t)
	s.keys("3")
	s.see("Enter this code there: ABCD-1234")
	s.see("Waiting for the browser...")
	syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM)
	s.end(143)
	p.gatewayGone(t)
}

func TestLoginSaysWhyTheGatewayFailed(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "Claude authentication failed: access denied")
	s := p.terminal(t, nil, "login")
	s.see("Which account")
	s.keys("1")
	s.see("That did not work: Claude authentication failed: access denied")
	s.keys(kEsc)
	s.end(130)
	s = p.terminal(t, nil, "login", "--provider", "claude", "--name", "x")
	wantLines(t, s.end(1), "ay: Claude authentication failed: access denied")
}

func TestLoginWithNoModelsSaysWhatToWrite(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	os.Remove(filepath.Join(p.dir, "main.management-key"))
	s := p.terminal(t, nil, "login", "--provider", "copilot")
	s.see("ABCD-1234")
	p.signedIn(t)
	s.see("Command: ay-copilot-foobar")
	s.keys(kEnter)
	s.see("Add another account?")
	s.keys("n")
	wantLines(t, s.end(1), "management key", "not ready yet", "not finished")
}

func TestLoginPlainQuestionsWithoutAScreen(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	p.signedIn(t)
	s := p.terminal(t, []string{"TERM=dumb"}, "login")
	s.see("Provider [1]:")
	s.keys("\n")
	s.see("Account name [foobar]:")
	s.keys("\n")
	wantLines(t, s.end(0), "run: ay-claude-foobar")
	// --yes asks nothing, screen or not
	p = newPinHarness(t, starterCfg)
	p.slowGateway(t, "")
	p.signedIn(t)
	wantLines(t, p.terminal(t, nil, "login", "--provider", "claude", "--yes").end(0), "Account name: foobar", "run: ay-claude-foobar")
}

func TestSetupForTheInstaller(t *testing.T) {
	h := newHarness(t, "version: 1\n")
	if code := h.app.main([]string{"setup", "probe"}); code != 0 || h.out.String() != "ay-setup 1\n" {
		t.Errorf("probe: exit %d %q", code, h.out.String())
	}
	answers := filepath.Join(h.dir, "answers")
	if code := h.app.main([]string{"setup", "ask", "--answers", answers}); code != exitNoTerminal {
		t.Errorf("without a terminal: exit %d", code)
	}
	for _, tc := range []struct {
		args []string
		keys []string
		want string
		code int
	}{
		{[]string{"--claude", "missing"}, []string{"2", "n"}, "provider=codex\nclaude_code=no\n", 0},
		{[]string{"--claude=current"}, []string{kEnter}, "provider=claude\n", 0},
		{[]string{"--claude", "old", "--no-provider"}, []string{kEnter}, "claude_code=yes\n", 0},
		{[]string{"--claude", "current", "--no-provider"}, nil, "", 0},
		{[]string{"--claude", "missing"}, []string{"1", "\x03"}, "", 130},
	} {
		os.Remove(answers)
		// no config there: nothing is installed yet
		s := startAy(t, 80, 24, []string{"AY_CONFIG=/nonexistent"}, append([]string{"setup", "ask", "--answers", answers}, tc.args...)...)
		for _, k := range tc.keys {
			s.see("Enter to choose")
			time.Sleep(100 * time.Millisecond)
			s.keys(k)
			time.Sleep(100 * time.Millisecond)
		}
		out := s.end(tc.code)
		got, _ := os.ReadFile(answers)
		if string(got) != tc.want {
			t.Errorf("%v: answers %q, want %q", tc.args, got, tc.want)
		}
		if tc.code != 0 {
			wantLines(t, out, "Nothing was installed or changed.")
		}
	}
	for _, bad := range [][]string{{"setup"}, {"setup", "ask"}, {"setup", "login"}, {"setup", "probe", "ask"}, {"setup", "--demo", "--claude", "x"}, {"setup", "what"}} {
		if code := h.app.main(bad); code != 2 {
			t.Errorf("%v: exit %d", bad, code)
		}
	}
}

func TestSetupLogin(t *testing.T) {
	p := newPinHarness(t, starterCfg+"skip_permissions: true\n")
	p.slowGateway(t, "")
	s := p.terminal(t, nil, "setup", "login", "--provider", "claude", "--path", "missing", "--claude", "missing", "--verbose")
	s.see("Waiting for the browser...")
	p.signedIn(t)
	s.see("Command:")
	s.keys(kEnter)
	s.see("Add another account?")
	s.keys(kEnter)
	out := s.end(0)
	flat := strings.ReplaceAll(out, "\n", " ")
	wantLines(t, flat, "Claude Code will run commands and edit files without asking you.", "skip_permissions: false in", "1. Install Claude Code:", "2. Open a new terminal and type:", "key sha256")
	if !strings.HasSuffix(strings.ReplaceAll(out, "\n", ""), "/ay-claude-foobar") {
		t.Errorf("the end:\n%s", out)
	}
}

func TestSetupEnd(t *testing.T) {
	p := newPinHarness(t, starterCfg)
	bin := filepath.Dir(ayBin)
	out := p.terminal(t, nil, "setup", "end", "--path", "missing", "--path-note", "export PATH=x").end(0)
	wantLines(t, out, "! ay is not on your PATH.", "\n  export PATH=x\n", "No account was added. To add one later, type:")
	if flat := strings.ReplaceAll(out, "\n", ""); !strings.HasSuffix(flat, bin+"/ay login") {
		t.Errorf("the end:\n%s", out)
	}
	out = p.terminal(t, nil, "setup", "end", "--path", "new", "--claude", "old").end(0)
	if !strings.HasSuffix(out, "1. Update Claude Code:\n\n   claude update\n\n2. Open a new terminal and type:\n\n   ay login") {
		t.Errorf("the end:\n%s", out)
	}
}

func TestLoginOutput(t *testing.T) {
	var got []ui.Address
	o := &loginOutput{found: func(a ui.Address) { got = append(got, a) }}
	fmt.Fprint(o, "Visit the following URL to continue:\nhttps://exam")
	if len(got) != 0 {
		t.Fatal("half an address was used")
	}
	fmt.Fprint(o, "ple.com/a?b=c\nhttps://example.com/second\n[x] [error] [a.go:1] Token exchange failed: nope\nbye\n")
	if len(got) != 1 || got[0].URL != "https://example.com/a?b=c" || got[0].Code != "" {
		t.Errorf("addresses %+v", got)
	}
	if o.why() != "Token exchange failed: nope" {
		t.Errorf("why %q", o.why())
	}
}
