// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/launch"
	"github.com/tanguc/ay/internal/report"
)

// receiver takes reports and answers with code.
func receiver(t *testing.T, code int) (string, chan report.Payload) {
	t.Helper()
	got := make(chan report.Payload, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p report.Payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil || r.Method != http.MethodPost {
			t.Errorf("%s %v", r.Method, err)
		}
		got <- p
		w.WriteHeader(code)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}

func newSendHarness(t *testing.T, url string) *harness {
	h := newLogsHarness(t, cfg)
	h.app.env["AY_TELEMETRY_URL"] = url
	oldVersion, oldMac := version, macOS
	version, macOS = "0.11.0", func() string { return "26.6" }
	t.Cleanup(func() { version, macOS = oldVersion, oldMac })
	return h
}

func TestSendReport(t *testing.T) {
	url, got := receiver(t, http.StatusNoContent)
	h := newSendHarness(t, url)
	h.app.main([]string{"run", "foobar@example.com"})
	h.out.Reset()
	h.app.main([]string{"logs", "--sent-preview"})
	preview := h.out.String()
	if len(got) != 0 {
		t.Fatal("the preview was sent")
	}
	if err := h.app.sendReport(context.Background()); err != nil {
		t.Fatal(err)
	}
	p := <-got
	if len(p.Events) != 2 || p.Events[0].Component != "ay" || p.Events[1].Count != 2 || p.Versions["ay"] != "0.11.0" || p.Versions["claude"] != "2.1.354" || p.MacOS != "26.6" {
		t.Errorf("%+v", p)
	}
	want, _ := json.MarshalIndent(p, "", "  ")
	want = []byte(strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(want)))
	if _, shown, _ := strings.Cut(preview, "\n"); strings.TrimSpace(shown) != string(want) {
		t.Errorf("preview\n%s\nsent\n%s", preview, want)
	}
	// nothing new
	now := h.app.now()
	h.app.now = func() time.Time { return now.Add(time.Hour) }
	if err := h.app.sendReport(context.Background()); err != nil || len(got) != 0 {
		t.Errorf("sent twice, %v", err)
	}
}

func TestReportsAreOff(t *testing.T) {
	url, got := receiver(t, http.StatusNoContent)
	for name, off := range map[string]func(*harness){
		"AY_TELEMETRY": func(h *harness) { h.app.env["AY_TELEMETRY"] = "0" },
		"DO_NOT_TRACK": func(h *harness) { h.app.env["DO_NOT_TRACK"] = "1" },
		"no-telemetry": func(h *harness) {
			os.MkdirAll(report.Dir(h.app.home), 0o755)
			os.WriteFile(filepath.Join(report.Dir(h.app.home), "no-telemetry"), nil, 0o600)
		},
		"no version":  func(h *harness) { version = "" },
		"dev version": func(h *harness) { version = "dev-abc" },
	} {
		t.Run(name, func(t *testing.T) {
			h := newSendHarness(t, url)
			started := false
			h.app.background = func() { started = true }
			off(h)
			h.app.main([]string{"run", "nope"})
			h.app.sendReport(context.Background())
			if started || len(got) != 0 {
				t.Errorf("started %v, sent %d", started, len(got))
			}
			if _, err := os.Stat(filepath.Join(report.Dir(h.app.home), "report-state.json")); err == nil {
				t.Error("wrote a state file")
			}
			h.out.Reset()
			if code := h.app.main([]string{"logs"}); code != 0 || !strings.Contains(h.out.String(), "usage_error") {
				t.Errorf("ay logs: exit %d\n%s", code, h.out.String())
			}
		})
	}
}

func TestWhenAReportStarts(t *testing.T) {
	h := newSendHarness(t, "http://127.0.0.1:1")
	n := 0
	h.app.background = func() { n++ }
	h.app.exec = func(*launch.Plan) error {
		if n != 1 {
			t.Errorf("%d reports before claude", n)
		}
		return nil
	}
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"run", "glm"}, 1}, {[]string{"run", "nope"}, 1}, {[]string{"doctor"}, 1},
		{[]string{"list"}, 0}, {[]string{"logs", "--nope"}, 0}, {[]string{"statusline", "nope"}, 0},
	} {
		n = 0
		if h.app.main(tc.args); n != tc.want {
			t.Errorf("%v: %d reports, want %d", tc.args, n, tc.want)
		}
	}
	// the endpoint does not answer: wait ten minutes
	if err := h.app.sendReport(context.Background()); err == nil {
		t.Error("no error")
	}
	n = 0
	if h.app.main([]string{"run", "nope"}); n != 0 {
		t.Error("started a report right after one")
	}
}

// the released binary: ay is not held up by a receiver that hangs, says
// nothing, and the report still arrives.
func TestReportOfTheBinary(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs sw_vers")
	}
	h := newLogsHarness(t, cfg)
	bin := filepath.Join(h.dir, "ay-of-a-release")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=0.11.0", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := make(chan string, 10)
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
		<-stop
	}))
	defer srv.Close()
	defer close(stop)
	cmd := exec.Command(bin, "run", "nope")
	cmd.Env = []string{"HOME=" + h.dir, "AY_CONFIG=" + h.app.env["AY_CONFIG"], "PATH=" + h.app.env["PATH"] + ":/usr/bin:/bin", "AY_TELEMETRY_URL=" + srv.URL}
	begin := time.Now()
	out, err := cmd.CombinedOutput()
	if took := time.Since(begin); err == nil || took > 2*time.Second || strings.Count(string(out), "\n") != 1 {
		t.Errorf("%v after %v: %s", err, took, out)
	}
	select {
	case body := <-got:
		if !strings.Contains(body, `"code":"usage_error"`) {
			t.Errorf("%s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no report")
	}
	// it is gone after its three seconds
	for end := time.Now().Add(6 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if exec.Command("pgrep", "-f", bin).Run() != nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the report process is still there")
		}
	}
}
