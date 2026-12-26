// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

// Package gateway reads gateway client keys and probes gateways.
package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ReadKey returns the client key: env[keyEnv] when keyEnv is set, else
// the first plain client key in the gateway config file. Called on every run
// so key rotation needs no ay change.
func ReadKey(configPath, keyEnv string, env map[string]string) (string, error) {
	if keyEnv != "" {
		return strings.TrimSpace(env[keyEnv]), nil
	}
	f, err := readKeyFile(configPath)
	if err != nil {
		return "", err
	}
	keys, err := f.plain()
	if err != nil {
		return "", fmt.Errorf("parse gateway config %s: %w", configPath, err)
	}
	if len(keys) == 0 {
		return "", nil
	}
	return strings.TrimSpace(keys[0]), nil
}

// keyFile is the part of a gateway config that holds client keys. In v8 the
// top-level api-keys is a map of upstream keys, never client keys.
type keyFile struct {
	Access struct {
		APIKeys []string  `yaml:"api-keys"`
		Managed yaml.Node `yaml:"managed-keys"`
		Pooled  yaml.Node `yaml:"pool-keys"`
	} `yaml:"access"`
	APIKeys yaml.Node `yaml:"api-keys"`
	Managed yaml.Node `yaml:"managed-keys"`
	Pooled  yaml.Node `yaml:"pool-keys"`
}

func readKeyFile(path string) (*keyFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read gateway config: %w", err)
	}
	var f keyFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse gateway config %s: %w", path, err)
	}
	return &f, nil
}

// plain lists access.api-keys in a v8 config, else the legacy top-level
// api-keys list, without the guard.
func (f *keyFile) plain() ([]string, error) {
	keys := f.Access.APIKeys
	if len(keys) == 0 && f.APIKeys.Kind == yaml.SequenceNode {
		if err := f.APIKeys.Decode(&keys); err != nil {
			return nil, err
		}
	}
	return withoutGuard(keys), nil
}

func (f *keyFile) managed() ([]ManagedKey, error) {
	return entries("managed-keys", &f.Access.Managed, &f.Managed)
}

func (f *keyFile) pooled() ([]ManagedKey, error) {
	return entries("pool-keys", &f.Access.Pooled, &f.Pooled)
}

// entries reads the list called name: n in a v8 config, else old.
func entries(name string, n, old *yaml.Node) ([]ManagedKey, error) {
	if n.Kind != yaml.SequenceNode {
		n = old
	}
	if n.Kind != yaml.SequenceNode {
		return nil, nil
	}
	var list []ManagedKey
	if n.Decode(&list) != nil {
		// without the reason, which can quote a key
		return nil, errors.New("access." + name + " has an entry ay cannot read; a newer ay may")
	}
	return list, nil
}

// ClientKeys lists the client keys in a gateway config file.
func ClientKeys(configPath string) (Keys, error) {
	f, err := readKeyFile(configPath)
	if err != nil {
		return Keys{}, err
	}
	var k Keys
	if k.Plain, err = f.plain(); err == nil {
		k.Managed, err = f.managed()
	}
	if err == nil {
		k.Pooled, err = f.pooled()
	}
	if err != nil {
		return Keys{}, fmt.Errorf("parse gateway config %s: %w", configPath, err)
	}
	return k, nil
}

// Probe checks that url answers /v1/models with key.
func Probe(ctx context.Context, url, key string) error {
	_, err := get(ctx, url, "/v1/models", key, 5*time.Second)
	return err
}

// NoModels reports whether the gateway at url answers with an empty model
// list: nobody signed in and no provider is set up. Any doubt (no answer,
// another reply) is false.
func NoModels(url, key string) bool {
	body, err := get(context.Background(), url, "/v1/models", key, 2*time.Second)
	if err != nil {
		return false
	}
	var list struct {
		Data *[]json.RawMessage `json:"data"`
	}
	return json.Unmarshal(body, &list) == nil && list.Data != nil && len(*list.Data) == 0
}

// Refuses reports whether the gateway at url turns key away. Any doubt is
// false.
func Refuses(url, key string) bool {
	_, err := get(context.Background(), url, "/v1/models", key, 5*time.Second)
	var st *statusError
	return errors.As(err, &st) && (st.code == http.StatusUnauthorized || st.code == http.StatusForbidden)
}

type statusError struct {
	path, status string
	code         int
}

func (e *statusError) Error() string { return e.path + " answered " + e.status }

func get(ctx context.Context, url, path, key string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(url, "/")+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, &statusError{path, resp.Status, resp.StatusCode}
	}
	return body, nil
}

// KeySum is the hex sha256 of a client key, as account-scope lists it.
func KeySum(key string) string {
	s := sha256.Sum256([]byte(key))
	return hex.EncodeToString(s[:])
}

// Listed is every model id /v1/models lists for key, across accounts.
func Listed(url, key string) ([]string, error) {
	body, err := get(context.Background(), url, "/v1/models", key, 5*time.Second)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	var ids []string
	for _, m := range list.Data {
		ids = append(ids, m.ID)
	}
	return ids, nil
}

// PromptLimits is the longest prompt each model takes, as far as the gateway
// says. Only the Gemini shape of the list has it.
func PromptLimits(url, key string) map[string]int {
	body, err := get(context.Background(), url, "/v1beta/models", key, 5*time.Second)
	if err != nil {
		return nil
	}
	return readLimits(body)
}

func readLimits(body []byte) map[string]int {
	var list struct {
		Models []struct {
			Name  string `json:"name"`
			Limit int    `json:"inputTokenLimit"`
		} `json:"models"`
	}
	json.Unmarshal(body, &list)
	out := map[string]int{}
	for _, m := range list.Models {
		out[strings.TrimPrefix(m.Name, "models/")] = m.Limit
	}
	return out
}
