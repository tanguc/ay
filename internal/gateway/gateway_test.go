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
