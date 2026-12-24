// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadKeyFromConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(p, []byte("port: 1\napi-keys:\n  - sk-first\n  - sk-second\n"), 0o600)
	key, err := ReadKey(p, "", nil)
	if err != nil || key != "sk-first" {
		t.Fatalf("key %q err %v", key, err)
	}
}

func TestReadKeyEmpty(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(p, []byte("port: 1\n"), 0o600)
	key, err := ReadKey(p, "", nil)
	if err != nil || key != "" {
		t.Fatalf("key %q err %v", key, err)
	}
}

func TestReadKeyFromEnv(t *testing.T) {
	key, err := ReadKey("/nonexistent", "MY_KEY", map[string]string{"MY_KEY": "sk-env\n"})
	if err != nil || key != "sk-env" {
		t.Fatalf("key %q err %v", key, err)
	}
}

func TestProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer sk-good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()
	if err := Probe(context.Background(), srv.URL+"/", "sk-good"); err != nil {
		t.Error(err)
	}
	if err := Probe(context.Background(), srv.URL, "sk-bad"); err == nil {
		t.Error("bad key accepted")
	}
}

func TestReadKeyV8Access(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	body := `config-version: 8
access:
  api-keys:
    - "sk-v8"
api-keys:
  openai-compatibility:
    - name: up
      keys: [{api-key: up-key}]
`
	os.WriteFile(p, []byte(body), 0o600)
	key, err := ReadKey(p, "", nil)
	if err != nil || key != "sk-v8" {
		t.Fatalf("key %q err %v", key, err)
	}
}

func TestReadKeyV8UpstreamMapOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(p, []byte("config-version: 8\napi-keys:\n  openai-compatibility: []\n"), 0o600)
	key, err := ReadKey(p, "", nil)
	if err != nil || key != "" {
		t.Fatalf("key %q err %v", key, err)
	}
}

func TestManagementKey(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "main.management-key")
	os.WriteFile(p, []byte("mgmt-secret\nignored\n"), 0o600)
	if k, err := ManagementKey(p, nil); err != nil || k != "mgmt-secret" {
		t.Fatalf("key %q err %v", k, err)
	}
	if k, _ := ManagementKey(p, map[string]string{ManagementKeyEnv: "from-env"}); k != "from-env" {
		t.Errorf("env did not override: %q", k)
	}
	os.Chmod(p, 0o644)
	if _, err := ManagementKey(p, nil); err == nil || !strings.Contains(err.Error(), "0600") {
		t.Errorf("loose mode accepted: %v", err)
	}
	empty := filepath.Join(dir, "empty")
	os.WriteFile(empty, []byte("\n"), 0o600)
	if _, err := ManagementKey(empty, nil); err == nil {
		t.Error("empty file accepted")
	}
	if _, err := ManagementKey("", nil); !errors.Is(err, ErrNoManagementKey) {
		t.Errorf("err %v", err)
	}
}

func TestKeyBySum(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(p, []byte("access:\n  api-keys: [sk-a, sk-b]\n"), 0o600)
	keys, err := ClientKeys(p)
	if k, st := keys.Find(KeySum("sk-b")); err != nil || k != "sk-b" || st != nil {
		t.Fatalf("key %q err %v", k, err)
	}
	if k, _ := keys.Find(KeySum("sk-c")); k != "" {
		t.Errorf("matched %q", k)
	}
}
