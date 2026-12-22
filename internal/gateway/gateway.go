// Package gateway reads gateway client keys and probes gateways.
package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ReadKey returns the client key: env[keyEnv] when keyEnv is set, else
// the first client key in the gateway config file. Called on every run so
// key rotation needs no ay change.
func ReadKey(configPath, keyEnv string, env map[string]string) (string, error) {
	if keyEnv != "" {
		return strings.TrimSpace(env[keyEnv]), nil
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", fmt.Errorf("read gateway config: %w", err)
	}
	keys, err := ClientKeys(data)
	if err != nil {
		return "", fmt.Errorf("parse gateway config %s: %w", configPath, err)
	}
	if len(keys) == 0 {
		return "", nil
	}
	return strings.TrimSpace(keys[0]), nil
}

// ClientKeys lists the gateway's client keys: access.api-keys in a v8
// config, else the legacy top-level api-keys list. In v8 the top-level
// api-keys is a map of upstream keys, never client keys.
func ClientKeys(data []byte) ([]string, error) {
	var gc struct {
		Access struct {
			APIKeys []string `yaml:"api-keys"`
		} `yaml:"access"`
		APIKeys yaml.Node `yaml:"api-keys"`
	}
	if err := yaml.Unmarshal(data, &gc); err != nil {
		return nil, err
	}
	if len(gc.Access.APIKeys) > 0 {
		return gc.Access.APIKeys, nil
	}
	if gc.APIKeys.Kind != yaml.SequenceNode {
		return nil, nil
	}
	var keys []string
	if err := gc.APIKeys.Decode(&keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// Probe checks that url answers /v1/models with key.
func Probe(ctx context.Context, url, key string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(url, "/")+"/v1/models", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/v1/models answered %s", resp.Status)
	}
	return nil
}

// KeySum is the hex sha256 of a client key, as account-scope lists it.
func KeySum(key string) string {
	s := sha256.Sum256([]byte(key))
	return hex.EncodeToString(s[:])
}

// KeyBySum returns the client key in the gateway config whose sha256 is
// sum, or "" when none matches.
func KeyBySum(configPath, sum string) (string, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", fmt.Errorf("read gateway config: %w", err)
	}
	keys, err := ClientKeys(data)
	if err != nil {
		return "", fmt.Errorf("parse gateway config %s: %w", configPath, err)
	}
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" && KeySum(k) == strings.ToLower(sum) {
			return k, nil
		}
	}
	return "", nil
}
