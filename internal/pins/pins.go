// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

// Package pins sets up and removes account-scope pins through a gateway's
// management API: one client key per account, which the plugin lets reach
// only that account's credentials.
package pins

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/gateway"
)

// PluginID is the gateway plugin id of ay-bulkhead.
const PluginID = "account-scope"

// DefaultScope is set when the gateway has no account-scope block yet,
// the same name the ay-shipyard installer writes.
const DefaultScope = "personal"

var (
	// ErrPluginMissing means the gateway has no account-scope library.
	ErrPluginMissing = errors.New("ay-bulkhead (plugin account-scope) is not installed on this gateway")
	// ErrPluginRefused means the plugin did not come up with the new config.
	ErrPluginRefused = errors.New("account-scope did not become active with the pin, the change was rolled back. " +
		"An ay-bulkhead release that predates pins-only configs refuses a config with pins and no other scope: " +
		"upgrade ay-bulkhead and run the command again. The gateway log has the reason (grep account-scope)")
)

var pinNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// PinName is the pin name for an ay account: lower case, dots as dashes.
func PinName(account string) (string, error) {
	n := strings.ReplaceAll(strings.ToLower(account), ".", "-")
	if !pinNameRe.MatchString(n) {
		return "", fmt.Errorf("account name %q does not make a valid pin name", account)
	}
	return n, nil
}

// ID is a credential file's id in the gateway: its path relative to the
// auth dir that holds it.
func ID(credPath string, authDirs []string) string {
	for _, d := range authDirs {
		if r, err := filepath.Rel(d, credPath); err == nil && !strings.HasPrefix(r, "..") {
			return filepath.ToSlash(r)
		}
	}
	return filepath.Base(credPath)
}

// Glob is the account-scope credential glob for one credential file: its
// id with glob characters escaped, so it matches that file only.
func Glob(credPath string, authDirs []string) string {
	var b strings.Builder
	for _, r := range ID(credPath, authDirs) {
		if strings.ContainsRune(`*?[\`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// NewKey returns a random client key, 48 hex characters like the
// installer's.
func NewKey() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Pin is one entry of account-scope's pins.
type Pin struct {
	Scope            string   `json:"scope,omitempty"`
	Credentials      []string `json:"credentials"`
	ClientKeysSHA256 []string `json:"client_keys_sha256"`
	Shared           []string `json:"shared,omitempty"`
}

// state is what Ensure and Remove read before changing anything.
type state struct {
	etag    string
	keys    []string
	plugins map[string]any // nil when the config has no plugins block
}

func read(m *gateway.Mgmt) (*state, error) {
	s := &state{}
	// the etag must come from the first read: a change after it makes the
	// write fail instead of applying to a stale view
	etag, found, err := m.Get("access/api-keys", &s.keys)
	if err != nil {
		return nil, err
	}
	if !found || len(s.keys) == 0 {
		return nil, errors.New("the gateway has no client key in access.api-keys")
	}
	s.etag = etag
	if _, _, err := m.Get("plugins", &s.plugins); err != nil {
		return nil, err
	}
	return s, nil
}

func obj(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	v, _ := m[key].(map[string]any)
	return v
}

func strs(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func has(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), s) {
			return true
		}
	}
	return false
}

// Block returns plugins.configs.account-scope, nil when absent.
func (s *state) block() map[string]any {
	return obj(obj(s.plugins, "configs"), PluginID)
}

func (s *state) pin(name string) (Pin, bool) {
	raw := obj(obj(s.block(), "pins"), name)
	if raw == nil {
		return Pin{}, false
	}
	scope, _ := raw["scope"].(string)
	return Pin{Scope: scope, Credentials: strs(raw["credentials"]), ClientKeysSHA256: strs(raw["client_keys_sha256"]), Shared: strs(raw["shared"])}, true
}

// otherScopes counts scopes besides default_scope.
func otherScopes(block map[string]any) int {
	def, _ := block["default_scope"].(string)
	n := 0
	for name := range obj(block, "scopes") {
		if name != def {
			n++
		}
	}
	return n
}

// check mirrors the plugin's rules for a new pin, so a pin that would be
// refused on an already active plugin (which keeps its old config and
// looks healthy) is caught before writing.
func (s *state) check(name string, globs []string, sum string) error {
	block := s.block()
	for _, glob := range globs {
		if _, err := path.Match(glob, ""); err != nil || glob == "" || strings.TrimSpace(glob) != glob {
			return fmt.Errorf("credential glob %q is invalid", glob)
		}
	}
	if def, _ := block["default_scope"].(string); def == name {
		return fmt.Errorf("pin %s has the name of the default scope", name)
	}
	for scope, raw := range obj(block, "scopes") {
		if scope == name {
			return fmt.Errorf("pin %s has the name of a scope, rename the scope or the account", name)
		}
		r, _ := raw.(map[string]any)
		if has(strs(r["client_keys_sha256"]), sum) {
			return fmt.Errorf("key hash %s... is already listed in scope %s", sum[:8], scope)
		}
	}
	for other, raw := range obj(block, "pins") {
		r, _ := raw.(map[string]any)
		if other != name && has(strs(r["client_keys_sha256"]), sum) {
			return fmt.Errorf("key hash %s... is already listed in pin %s", sum[:8], other)
		}
	}
	return nil
}

// scopeOf is the one scope besides the default whose globs match every id:
// where a pin that also lists shared credentials goes.
func scopeOf(block map[string]any, ids []string) (string, error) {
	def, _ := block["default_scope"].(string)
	if len(ids) == 0 {
		return "", errors.New("shared needs credentials in a scope of their own (extra_credentials)")
	}
	var found []string
	for name, raw := range obj(block, "scopes") {
		r, _ := raw.(map[string]any)
		globs := strs(r["credentials"])
		if name == def || slices.ContainsFunc(ids, func(id string) bool { return !match(globs, id) }) {
			continue
		}
		found = append(found, name)
	}
	sort.Strings(found)
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no account-scope scope besides %s holds %s; shared needs them in a scope of their own", def, strings.Join(ids, ", "))
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%s match several scopes (%s)", strings.Join(ids, ", "), strings.Join(found, ", "))
}

// Options tune Ensure's wait for the plugin to come up.
type Options struct {
	Wait time.Duration // default 10s
	Poll time.Duration // default 250ms
}

// Result says what Ensure did. Key is set only when a new key was made.
type Result struct {
	Key     string
	Sum     string
	Changed bool
	Version string // the plugin's reported version
}

// Ensure makes sure pin name exists, lets exactly one client key reach the
// credentials matching globs (kept in the order given) and, when shared is
// set, the default-scope credentials matching shared, and that
// account-scope is enabled and required. A pin with shared globs goes in
// the scope its globs belong to: ay-bulkhead takes shared only on a pin
// outside the default scope. reuse is the sha256 of a key to keep when the
// gateway still has it (the profile's key_sha256). Keys of an earlier
// version of the pin are removed. All changes go in one PATCH, guarded by
// the config's ETag.
func Ensure(m *gateway.Mgmt, name string, globs, shared []string, reuse string, opt Options) (*Result, error) {
	if len(globs) == 0 {
		return nil, errors.New("a pin needs at least one credential glob")
	}
	pl, err := m.Plugin(PluginID)
	if err != nil {
		return nil, err
	}
	if !pl.Installed() {
		return nil, ErrPluginMissing
	}
	wasActive := pl.Registered && pl.EffectiveEnabled
	for attempt := 0; attempt < 3; attempt++ {
		s, err := read(m)
		if err != nil {
			return nil, err
		}
		res, prev, err := ensureOnce(m, s, name, globs, shared, reuse)
		if errors.Is(err, gateway.ErrConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !res.Changed && wasActive {
			res.Version = pl.Version()
			return res, nil
		}
		active, version, err := waitActive(m, wasActive, opt)
		if err != nil {
			return nil, err
		}
		if !active {
			if rerr := rollback(m, prev); rerr != nil {
				return nil, fmt.Errorf("%w; the rollback failed too: %v", ErrPluginRefused, rerr)
			}
			return nil, ErrPluginRefused
		}
		res.Version = version
		return res, nil
	}
	return nil, gateway.ErrConflict
}

func ensureOnce(m *gateway.Mgmt, s *state, name string, globs, shared []string, reuse string) (*Result, *state, error) {
	block := s.block()
	old, exists := s.pin(name)
	scope := ""
	if len(shared) > 0 {
		var err error
		if scope, err = scopeOf(block, globs); err != nil {
			return nil, nil, fmt.Errorf("pin %s: %w", name, err)
		}
	}
	require := strs(s.plugins["require"])
	enabled, _ := block["enabled"].(bool)
	pluginsOn, _ := s.plugins["enabled"].(bool)

	byHash := map[string]string{}
	for _, k := range s.keys {
		byHash[gateway.KeySum(strings.TrimSpace(k))] = k
	}
	res := &Result{}
	if reuse != "" && byHash[reuse] != "" {
		res.Sum = reuse
	} else {
		res.Key = NewKey()
		res.Sum = gateway.KeySum(res.Key)
	}
	if exists && pluginsOn && enabled && has(require, PluginID) && byHash[res.Sum] != "" &&
		len(old.ClientKeysSHA256) == 1 && has(old.ClientKeysSHA256, res.Sum) &&
		slices.Equal(old.Credentials, globs) && old.Scope == scope && slices.Equal(old.Shared, shared) {
		return res, s, nil
	}
	if err := s.check(name, globs, res.Sum); err != nil {
		return nil, nil, err
	}

	// keys of an older version of this pin go, the default key never does
	var keys []string
	for i, k := range s.keys {
		h := gateway.KeySum(strings.TrimSpace(k))
		if i > 0 && h != res.Sum && has(old.ClientKeysSHA256, h) {
			continue
		}
		keys = append(keys, k)
	}
	if res.Key != "" {
		keys = append(keys, res.Key)
	}
	if !has(require, PluginID) {
		require = append(require, PluginID)
	}
	pin := map[string]any{"credentials": globs, "client_keys_sha256": []string{res.Sum}}
	// the gateway merges maps key by key: clear what an older version set
	if scope != "" || old.Scope != "" {
		pin["scope"] = scope
	}
	if len(shared) > 0 || len(old.Shared) > 0 {
		pin["shared"] = append([]string{}, shared...)
	}
	scopeBlock := map[string]any{
		"enabled": true,
		"pins":    map[string]any{name: pin},
	}
	if _, ok := block["priority"]; !ok {
		scopeBlock["priority"] = 1
	}
	if def, _ := block["default_scope"].(string); def == "" {
		scopeBlock["default_scope"] = DefaultScope
	}
	patch := map[string]any{
		"access": map[string]any{"api-keys": keys},
		"plugins": map[string]any{
			"enabled": true,
			"require": require,
			"configs": map[string]any{PluginID: scopeBlock},
		},
	}
	if _, err := m.Write(http.MethodPatch, "", patch, s.etag); err != nil {
		return nil, nil, err
	}
	res.Changed = true
	return res, s, nil
}

// waitActive polls the plugin list until account-scope is registered and
// effective. A plugin that was active before keeps reporting so even when
// a reconfigure fails, which is why Ensure checks the pin rules itself.
func waitActive(m *gateway.Mgmt, wasActive bool, opt Options) (bool, string, error) {
	if opt.Wait == 0 {
		opt.Wait = 10 * time.Second
	}
	if opt.Poll == 0 {
		opt.Poll = 250 * time.Millisecond
	}
	deadline := time.Now().Add(opt.Wait)
	for {
		pl, err := m.Plugin(PluginID)
		if err != nil {
			return false, "", err
		}
		if pl != nil && pl.Registered && pl.EffectiveEnabled {
			return true, pl.Version(), nil
		}
		if time.Now().After(deadline) {
			return false, pl.Version(), nil
		}
		time.Sleep(opt.Poll)
	}
}

// rollback puts plugins and access.api-keys back as they were read.
func rollback(m *gateway.Mgmt, prev *state) error {
	cur, err := read(m)
	if err != nil {
		return err
	}
	etag := cur.etag
	if prev.plugins == nil {
		etag, err = m.Write(http.MethodDelete, "plugins", nil, etag)
	} else {
		etag, err = m.Write(http.MethodPut, "plugins", prev.plugins, etag)
	}
	if err != nil {
		return err
	}
	_, err = m.Write(http.MethodPut, "access/api-keys", prev.keys, etag)
	return err
}

// Removed says what Remove did.
type Removed struct {
	Keys     int  // client keys taken out of access.api-keys
	Pin      bool // the pin was deleted
	Disabled bool // account-scope was turned off, no pin or scope left
}

// Remove deletes pin name and its client keys (plus the key with sha256
// extra, the profile's). When no pin and no scope is left it takes
// account-scope out of plugins.require and disables it, in that order, so
// the gateway never requires a plugin with nothing to enforce. The key
// goes first: a pin key without its pin would reach every account.
func Remove(m *gateway.Mgmt, name, extra string) (*Removed, error) {
	s, err := read(m)
	if err != nil {
		return nil, err
	}
	out := &Removed{}
	old, exists := s.pin(name)
	drop := old.ClientKeysSHA256
	if extra != "" {
		drop = append(drop, extra)
	}
	var keys []string
	for i, k := range s.keys {
		if i > 0 && has(drop, gateway.KeySum(strings.TrimSpace(k))) {
			out.Keys++
			continue
		}
		keys = append(keys, k)
	}
	etag := s.etag
	if out.Keys > 0 {
		if etag, err = m.Write(http.MethodPut, "access/api-keys", keys, etag); err != nil {
			return out, fmt.Errorf("remove the key: %w", err)
		}
	}
	if !exists {
		return out, nil
	}
	block := s.block()
	pins := obj(block, "pins")
	delete(pins, name)
	if len(pins) == 0 && otherScopes(block) == 0 {
		var require []string
		for _, r := range strs(s.plugins["require"]) {
			if r != PluginID {
				require = append(require, r)
			}
		}
		if require == nil {
			require = []string{}
		}
		if etag, err = m.Write(http.MethodPut, "plugins/require", require, etag); err != nil {
			return out, fmt.Errorf("drop account-scope from plugins.require: %w", err)
		}
		block["enabled"] = false
		out.Disabled = true
	}
	if len(pins) == 0 {
		delete(block, "pins")
	}
	if _, err = m.Write(http.MethodPut, "plugins/configs/"+PluginID, block, etag); err != nil {
		return out, fmt.Errorf("remove the pin: %w", err)
	}
	out.Pin = true
	return out, nil
}

// Status is what doctor checks on a gateway.
type Status struct {
	Plugin *gateway.Plugin
	Pins   map[string]Pin
}

// Inspect reads the plugin state and its pins.
func Inspect(m *gateway.Mgmt) (*Status, error) {
	pl, err := m.Plugin(PluginID)
	if err != nil {
		return nil, err
	}
	st := &Status{Plugin: pl, Pins: map[string]Pin{}}
	var block map[string]any
	if _, _, err := m.Get("plugins/configs/"+PluginID, &block); err != nil {
		return nil, err
	}
	s := &state{plugins: map[string]any{"configs": map[string]any{PluginID: block}}}
	for name := range obj(block, "pins") {
		st.Pins[name], _ = s.pin(name)
	}
	return st, nil
}

func match(globs []string, id string) bool {
	for _, g := range globs {
		if ok, _ := path.Match(g, id); ok {
			return true
		}
	}
	return false
}

// Matches reports whether any of the pin's credential globs matches id.
func (p Pin) Matches(id string) bool { return match(p.Credentials, id) }

// SharedMatches reports whether any of the pin's shared globs matches id.
func (p Pin) SharedMatches(id string) bool { return match(p.Shared, id) }

// Missing returns the globs of want the pin does not list as is.
func (p Pin) Missing(want []string) []string {
	var out []string
	for _, g := range want {
		if !slices.Contains(p.Credentials, g) {
			out = append(out, g)
		}
	}
	return out
}

// Has reports whether the pin lists key hash sum.
func (p Pin) Has(sum string) bool { return has(p.ClientKeysSHA256, sum) }
