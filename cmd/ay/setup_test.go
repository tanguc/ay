package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

// session is ay in a pseudo-terminal, with a terminal emulator on the
// other end that also answers what the program asks the terminal.
type session struct {
	t     *testing.T
	cmd   *exec.Cmd
	pty   *os.File
	tty   *os.File
	emu   *cvt.SafeEmulator
	mu    sync.Mutex
	raw   bytes.Buffer
	home  string
	modes string // where the shell notes stty -g before and after
}

var (
	buildOnce sync.Once
	ayBin     string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if ayBin != "" {
		os.RemoveAll(filepath.Dir(ayBin))
	}
	os.Exit(code)
}

func startAy(t *testing.T, cols, rows uint16, env []string, args ...string) *session {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "ay-ui")
		if err != nil {
			buildErr = err
			return
		}
		ayBin = filepath.Join(dir, "ay")
		if out, err := exec.Command("go", "build", "-o", ayBin, ".").CombinedOutput(); err != nil {
			buildErr = errors.New(string(out))
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	p, tty, err := pty.Open()
	if err != nil {
		t.Skip("no pseudo-terminal:", err)
	}
	if err := pty.Setsize(p, &pty.Winsize{Cols: cols, Rows: rows}); err != nil {
		t.Fatal(err)
	}
	s := &session{t: t, pty: p, tty: tty, home: t.TempDir(), emu: cvt.NewSafeEmulator(int(cols), int(rows))}
	s.modes = filepath.Join(t.TempDir(), "stty")
	// ay under a shell: the terminal is gone once its first process ends
	s.cmd = exec.Command("/bin/sh", append([]string{"-c",
		`trap : TERM; stty -g >"$MODES"; [ -z "$DELAY" ] || sleep "$DELAY"; "$0" "$@"; code=$?; stty -g >>"$MODES"; exit $code`, ayBin}, args...)...)
	s.cmd.Env = append([]string{"HOME=" + s.home, "PATH=/usr/bin:/bin", "TERM=xterm-256color", "MODES=" + s.modes}, env...)
	s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = tty, tty, tty
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				s.mu.Lock()
				s.raw.Write(buf[:n])
				s.mu.Unlock()
				s.emu.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := s.emu.Read(buf)
			if err != nil {
				return
			}
			p.Write(buf[:n])
		}
	}()
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		s.tty.Close()
		s.pty.Close()
	})
	return s
}

func (s *session) screen() string {
	lines := strings.Split(ansi.Strip(s.emu.Render()), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \r")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (s *session) output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.raw.String()
}

func (s *session) see(want string) {
	s.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if strings.Contains(s.screen(), want) {
			return
		}
	}
	s.t.Fatalf("never saw %q, the screen is:\n%s", want, s.screen())
}

const (
	kEnter = "\r"
	kUp    = "\x1b[A"
	kDown  = "\x1b[B"
	kRight = "\x1b[C"
	kLeft  = "\x1b[D"
	kEsc   = "\x1b"
	kBack  = "\x7f"
)

func (s *session) keys(k ...string) { s.pty.WriteString(strings.Join(k, "")) }

// end waits for ay to exit and checks it left the terminal as it was and
// HOME empty.
func (s *session) end(code int) string {
	s.t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		s.t.Fatalf("still running:\n%s", s.screen())
	}
	if got := s.cmd.ProcessState.ExitCode(); got != code {
		s.t.Errorf("exit %d, want %d:\n%s", got, code, s.screen())
	}
	time.Sleep(50 * time.Millisecond) // the last output
	if s.emu.IsAltScreen() {
		s.t.Error("still on the alternate screen")
	}
	modes, _ := os.ReadFile(s.modes)
	if m := strings.Fields(string(modes)); len(m) != 2 || m[0] != m[1] {
		s.t.Errorf("the terminal mode was not restored: %q", m)
	}
	raw := s.output()
	if strings.LastIndex(raw, "\x1b[?25l") > strings.LastIndex(raw, "\x1b[?25h") {
		s.t.Error("the cursor is still hidden")
	}
	if left, _ := os.ReadDir(s.home); len(left) > 0 {
		s.t.Errorf("HOME is not empty: %v", left)
	}
	return s.screen()
}

func wantLines(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
}

func TestDemoAllDefaults(t *testing.T) {
	s := startAy(t, 80, 24, nil, "setup", "--demo")
	s.see("[ Install ]")
	s.keys(kEnter, kEnter, kEnter, kEnter, kEnter, kEnter)
	s.see("Press Enter to install")
	s.keys(kEnter)
	s.see("Which provider")
	s.keys(kDown, kEnter)
	s.see("https://example.com/oauth")
	s.keys(kEnter)
	s.see("Command: ay-codex-foobar")
	s.keys(kEnter)
	s.see("Add another account?  ( ) Yes  (x) No")
	s.keys(kEnter)
	out := s.end(0)
	wantLines(t, out, "Demo: nothing was installed", "components        gateway,bulkhead,ay,ay-bar", "claude_code       yes",
		"path              yes", "skip_permissions  no", "telemetry         yes", "login             yes",
		"Signed in as foobar@gmail.com. To use it, run: ay-codex-foobar")
	if strings.Contains(out, "Esc") {
		t.Errorf("a screen was left behind:\n%s", out)
	}
}

func TestDemoGoingBackChangesAnswers(t *testing.T) {
	s := startAy(t, 80, 24, nil, "setup", "--demo")
	s.see("[ Install ]")
	s.keys(kEnter, kEnter, kEnter, kEnter, kEnter, kEnter)
	s.see("Press Enter to install")
	s.keys(kUp, kRight, kUp, kRight, kUp, " ", kUp, kUp, kUp, " ")
	s.see("> [x] logbook")
	s.keys(kUp, " ")
	s.see("> [ ] ay-bar")
	s.keys(kDown, kDown, "\x1b[200~me@192.0.2.10\n\x1b[201~")
	s.see("me@192.0.2.10")
	s.keys(kEnter, kEnter, kEnter, kEnter, kEnter, kEnter, kEnter)
	wantLines(t, s.end(0), "components        gateway,bulkhead,logbook,ay\n", "logbook_receiver  me@192.0.2.10", "telemetry         no", "skip_permissions  yes", "Next: run ay login")
}

func TestDemoCancel(t *testing.T) {
	for name, key := range map[string]string{"esc": kEsc, "ctrl-c": "\x03"} {
		t.Run(name, func(t *testing.T) {
			s := startAy(t, 80, 24, nil, "setup", "--demo")
			s.see("[ Install ]")
			s.keys(kDown, key)
			if out := s.end(130); out != "You left the setup. Nothing was installed or changed." {
				t.Errorf("screen:\n%s", out)
			}
		})
	}
}

func TestDemoKilled(t *testing.T) {
	s := startAy(t, 80, 24, nil, "setup", "--demo")
	s.see("[ Install ]")
	syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM)
	s.end(143)
}

func TestDemoNarrowAndResized(t *testing.T) {
	s := startAy(t, 60, 24, nil, "setup", "--demo")
	s.see("Esc leave")
	wantLines(t, s.screen(), "stored with your IP address", "[ Install ]", "[ ] logbook   archives every request")
	s.emu.Resize(100, 30)
	pty.Setsize(s.pty, &pty.Winsize{Cols: 100, Rows: 30})
	s.see("( ) Off  stored with your IP address")
	s.keys(kEsc)
	s.end(130)
}

// colours are SGR 30 to 37 and 38, 40 and up
var colourRe = regexp.MustCompile(`\x1b\[(?:\d+;)*(?:3[0-8]|4[0-8]|9[0-7])(?:;\d+)*m`)

func TestDemoNoColor(t *testing.T) {
	for _, tc := range []struct {
		env    []string
		colour bool
	}{{nil, true}, {[]string{"NO_COLOR=1"}, false}} {
		s := startAy(t, 80, 24, tc.env, "setup", "--demo")
		s.see("> [x] ay ")
		s.keys(kEsc)
		s.end(130)
		if got := colourRe.MatchString(s.output()); got != tc.colour {
			t.Errorf("%v: colour %v", tc.env, got)
		}
	}
}

func TestDemoWithoutAScreen(t *testing.T) {
	for _, tc := range []struct {
		name       string
		cols, rows uint16
		env        []string
		want       string
	}{
		{"dumb", 80, 24, []string{"TERM=dumb"}, "cannot move the cursor"},
		{"small", 40, 10, nil, "too small"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := startAy(t, tc.cols, tc.rows, tc.env, "setup", "--demo")
			out := strings.ReplaceAll(s.end(3), "\n", "")
			wantLines(t, out, "no setup screen here", tc.want)
		})
	}
	t.Run("no tty", func(t *testing.T) {
		cmd := exec.Command(ayBin, "setup", "--demo")
		cmd.Env = []string{"HOME=" + t.TempDir(), "TERM=xterm-256color"}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		out, _ := cmd.CombinedOutput()
		if cmd.ProcessState.ExitCode() != 3 || !strings.Contains(string(out), "there is no terminal") {
			t.Errorf("exit %d: %s", cmd.ProcessState.ExitCode(), out)
		}
	})
}

func TestDemoTakenNameAndCancelledSignIn(t *testing.T) {
	s := startAy(t, 80, 24, nil, "setup", "--demo")
	s.see("[ Install ]")
	s.keys(kEnter, kEnter, kEnter, kEnter, kEnter, kEnter, kEnter)
	s.see("Which provider")
	s.keys(kEnter)
	s.see("Waiting for you")
	s.keys(kEsc)
	s.see("Which provider")
	s.keys(kEnter)
	s.see("https://example.com/oauth")
	s.keys(kEnter)
	s.see("Name     foobar")
	s.keys(strings.Repeat(kBack, 6), "work")
	s.see("account work already exists")
	s.keys(kEnter, "2")
	s.see("Command: ay-claude-work2")
	s.keys("\x03")
	wantLines(t, s.end(130), "foobar@gmail.com is signed in but has no name yet")
}

func TestDemoIgnoresKeysTypedBeforeTheScreen(t *testing.T) {
	s := startAy(t, 80, 24, []string{"DELAY=1"}, "setup", "--demo")
	s.keys(strings.Repeat(kEnter, 9))
	s.see("> [x] ay ")
	time.Sleep(200 * time.Millisecond)
	if !strings.Contains(s.screen(), "> [x] ay ") {
		t.Errorf("early keys moved the focus:\n%s", s.screen())
	}
	s.keys(kEsc)
	s.end(130)
}
