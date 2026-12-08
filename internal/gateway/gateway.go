// Package gateway reads gateway client keys and probes gateways.
package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ReadKey returns the client key: env[keyEnv] when keyEnv is set, else
// api-keys[0] from the gateway config file. Called on every run so key
// rotation needs no tosun change.
func ReadKey(configPath, keyEnv string, env map[string]string) (string, error) {
	if keyEnv != "" {
		return strings.TrimSpace(env[keyEnv]), nil
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", fmt.Errorf("read gateway config: %w", err)
	}
	var gc struct {
		APIKeys []string `yaml:"api-keys"`
	}
	if err := yaml.Unmarshal(data, &gc); err != nil {
		return "", fmt.Errorf("parse gateway config %s: %w", configPath, err)
	}
	if len(gc.APIKeys) == 0 {
		return "", nil
	}
	return strings.TrimSpace(gc.APIKeys[0]), nil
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
