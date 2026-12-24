// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package pins

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanguc/ay/internal/gateway"
	"github.com/tanguc/ay/internal/testmgmt"
)

// a gateway whose first client key is the one of pin work
const pinnedFirst = `{
  "server": {"port": 8317},
  "access": {"api-keys": [KEYS]},
  "plugins": {"enabled": true, "require": ["account-scope"],
    "configs": {"account-scope": {"enabled": true, "priority": 1, "default_scope": "personal", "pins": {
      "work": {"credentials": ["a.json"], "client_keys_sha256": ["SUM"]}}}}}
}`

// a key that a pin limited must be gone or still limited, whatever is asked
// and wherever it stops
func TestAKeyNeverGainsReach(t *testing.T) {
	sum := gateway.KeySum("work-key")
	free := func(Pin) error { return nil }
	for what, run := range map[string]func(*gateway.Mgmt) error{
		"logout": func(m *gateway.Mgmt) error { _, err := RemoveAccount(m, "work", sum, []string{"a.json"}); return err },
		"logout without a profile": func(m *gateway.Mgmt) error {
			_, err := RemoveAccount(m, "work", "", []string{"a.json"})
			return err
		},
		"key remove": func(m *gateway.Mgmt) error { _, err := RemoveKey(m, "work", free); return err },
		"login with a new key": func(m *gateway.Mgmt) error {
			_, err := Ensure(m, "work", []string{"a.json"}, nil, "", Options{Wait: time.Millisecond, Poll: time.Millisecond})
			return err
		},
	} {
		for keys, only := range map[string]bool{
			`"work-key"`:                                  true,
			`"work-key", " "`:                             true,
			`"work-key", "other"`:                         false,
			`"work-key", "other", "work-key"`:             false,
			`"other", "work-key"`:                         false,
			`"work-key", "` + testmgmt.Guard + `"`:        false,
			`"other", "work-key", "third", " work-key " `: false,
		} {
			for _, up := range []bool{true, false} { // whether account-scope runs
				if !up && !strings.HasPrefix(what, "login") {
					continue
				}
				for fail := range 6 {
					name := fmt.Sprintf("%s, keys %s, up %v, write %d fails", what, keys, up, fail)
					s := testmgmt.New(t, "mgmt", strings.NewReplacer("KEYS", keys, "SUM", sum).Replace(pinnedFirst))
					s.PinsOnly = up
					before := s.Config()
					check := func() {
						t.Helper()
						list := at(t, s.Config(), "access/api-keys").([]any)
						if !slices.ContainsFunc(list, func(k any) bool { return strings.TrimSpace(k.(string)) != "" }) {
							t.Errorf("%s: no client key is left, which lets everyone in", name)
						}
						pin, _ := at(t, s.Config(), pinPath+"/work").(map[string]any)
						sums, _ := pin["client_keys_sha256"].([]any)
						if slices.ContainsFunc(list, func(k any) bool { return strings.TrimSpace(k.(string)) == "work-key" }) && !slices.Contains(sums, any(sum)) {
							t.Errorf("%s: the key is left without its pin", name)
						}
					}
					n := 0
					s.BeforeWrite = func(s *testmgmt.Server) {
						check()
						if n++; n == fail {
							s.Set("server/port", n)
						}
					}
					err := run(client(s))
					s.BeforeWrite = nil
					check()
					if only && what != "login with a new key" {
						if !errors.Is(err, ErrOnlyKey) || !reflect.DeepEqual(s.Config(), before) {
							t.Errorf("%s: err %v", name, err)
						}
					} else if fail == 0 && up && err != nil {
						t.Errorf("%s: %v", name, err)
					} else if fail == 0 && !up && !strings.Contains(keys, testmgmt.Guard) && (!errors.Is(err, ErrPluginRefused) || !reflect.DeepEqual(s.Config(), before)) {
						t.Errorf("%s: not rolled back, %v", name, err)
					}
				}
			}
		}
	}
}

// the gateway's own key that a profile has by hand is no pin's, so it reaches
// what it did before and stays for the others
func TestLogoutLeavesTheGatewaysOwnKey(t *testing.T) {
	s := testmgmt.New(t, "mgmt", strings.NewReplacer("KEYS", `"own", "work-key"`, "SUM", gateway.KeySum("work-key")).Replace(pinnedFirst))
	r, err := Remove(client(s), "work", gateway.KeySum("own"))
	if err != nil || r.Keys != 1 || r.First || !reflect.DeepEqual(at(t, s.Config(), "access/api-keys"), []any{"own"}) {
		t.Errorf("%+v err %v", r, err)
	}
}

func TestRemoveRulesWithoutAPin(t *testing.T) {
	s := ruledServer(t)
	s.Set(pinPath, map[string]any{"team": at(t, s.Config(), pinPath+"/team")})
	v, err := Read(client(s))
	if err != nil || !slices.Equal(v.Orphans, []string{"work"}) {
		t.Fatalf("%v err %v", v.Orphans, err)
	}
	if r, err := RemoveKey(client(s), "work", func(Pin) error { return nil }); err != nil || r.Keys != 2 {
		t.Errorf("%+v err %v", r, err)
	}
	// the last key goes neither with its rules
	s = ruledServer(t)
	s.Set("access/api-keys", []any{testmgmt.Guard})
	s.Set("access/managed-keys", at(t, s.Config(), "access/managed-keys").([]any)[:1])
	if _, err := RemoveKey(client(s), "team", func(Pin) error { return nil }); !errors.Is(err, ErrOnlyKey) || at(t, s.Config(), pinPath+"/team") == nil {
		t.Errorf("err %v", err)
	}
}
