package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
