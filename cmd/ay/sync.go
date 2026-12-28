// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/tanguc/ay/internal/accounts"
	"github.com/tanguc/ay/internal/config"
	"github.com/tanguc/ay/internal/gateway"
	"github.com/tanguc/ay/internal/links"
	"github.com/tanguc/ay/internal/report"
)

// A computer that is connected to a gateway gets the keys of its person from
// there: a profile, a key and a command for each. Everything ay writes for
// them is below ~/.config/ay, and config.yaml stays as it is.

// syncCmd looks for new keys; ay starts itself with it, apart from the
// terminal.
const syncCmd = "__sync"

const (
	syncEvery = time.Minute
	syncFresh = 50 * time.Second // a look younger than this is not repeated in the background
	syncStart = 2 * time.Second  // what a look may add to a start
	syncLimit = 30 * time.Second // for one in the background
	syncHold  = 24 * time.Hour   // before a gateway without these routes is asked again
	syncAgain = 10 * time.Minute // before ay connects by itself again when no answer came

	// connectWait is for connecting by itself: giving up early loses the token
	// and leaves a computer at the gateway
	connectWait = time.Minute

	syncRounds = 2 // more tries in one look while the keys keep changing
)

// what a look can end with, besides good
const (
	syncAway   = "away"
	syncOld    = "old"
	syncChoose = "choose"
	syncNoKey  = "refused"
	syncEnded  = "ended"
	syncFull   = "full"
	syncLost   = "lost" // the answer to connecting by itself
	syncLeft   = "left" // by ay disconnect
)

// yours reports a problem that only the user can end.
func yours(problem string) bool {
	return problem == syncEnded || problem == syncChoose || problem == syncFull || problem == syncLost
}

// syncState is sync-state.json. Only the ay that holds sync.lock writes it.
type syncState struct {
	Gateways map[string]*syncedGateway `json:"gateways"`
}

type syncedGateway struct {
	URL      string         `json:"url"`
	Person   gateway.Person `json:"person"`
	Looked   time.Time      `json:"looked,omitzero"`
	Good     time.Time      `json:"good,omitzero"` // the last good answer
	Hold     time.Time      `json:"hold,omitzero"` // not asked before this
	ETag     string         `json:"etag,omitempty"`
	Revision string         `json:"revision,omitempty"` // that the etag is for
	// Confirm is a revision that is on this computer and that the gateway has
	// not heard of yet
	Confirm string `json:"confirm,omitempty"`
	Problem string `json:"problem,omitempty"`
	// Connecting is when ay asked for a token by itself, until it has the answer
	Connecting time.Time `json:"connecting,omitzero"`
	Detail     string    `json:"detail,omitempty"`
	// Links are the commands made for its keys. No other command is removed
	Links []syncedLink `json:"links,omitempty"`
}

func (a *app) syncDir() string       { return report.Dir(a.home) }
func (a *app) syncStatePath() string { return filepath.Join(a.syncDir(), "sync-state.json") }
func (a *app) syncSaidPath() string  { return filepath.Join(a.syncDir(), "sync-said.json") }
func (a *app) syncStamp() string     { return filepath.Join(a.cache, "sync.stamp") }
func (a *app) syncSlow() string      { return filepath.Join(a.cache, "sync.slow") }

func (a *app) readSyncState() *syncState {
	st := &syncState{}
	if a.home == "" || !readJSON(a.syncStatePath(), st) {
		*st = syncState{}
	}
	maps.DeleteFunc(st.Gateways, func(_ string, g *syncedGateway) bool { return g == nil })
	if st.Gateways == nil {
		st.Gateways = map[string]*syncedGateway{}
	}
	return st
}

func (a *app) writeSyncState(st *syncState) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return config.WriteOwn(a.syncStatePath(), append(data, '\n'))
}

// of is what is known of a gateway. Under another address it is another one,
// but the commands made for it still are ay's to remove.
func (st *syncState) of(name, url string) *syncedGateway {
	g := st.Gateways[name]
	switch {
	case g == nil:
		g = &syncedGateway{URL: url}
	case !config.SameURL(g.URL, url):
		g = &syncedGateway{URL: url, Links: g.Links}
	}
	st.Gateways[name] = g
	return g
}

// lockIn waits for a lock until ctx ends. The files the lock is for can be
// read without it.
func lockIn(ctx context.Context, path string, flags int) (func(), error) {
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { f.Close() }, nil
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EINTR {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, errSyncBusy
		case <-time.After(20 * time.Millisecond):
		}
	}
}

var errSyncBusy = errors.New("another ay is at work on the same files")

// lockSync is for everything that writes the files of the keys.
func (a *app) lockSync(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(a.syncDir(), 0o700); err != nil {
		return nil, err
	}
	unlock, err := lockIn(ctx, filepath.Join(a.syncDir(), "sync.lock"), os.O_RDWR|os.O_CREATE)
	if err == nil {
		config.DropTemps(a.syncDir())
	}
	return unlock, err
}

// lockConfig is lock with an end. Without a config there is nothing to wait
// for.
func (a *app) lockConfig(ctx context.Context) (func(), error) {
	unlock, err := lockIn(ctx, config.Dir(config.DefaultPath(a.env, a.home)), os.O_RDONLY)
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	return unlock, err
}

// syncLook is one look at one gateway.
type syncLook struct {
	name    string
	gw      *config.Gateway
	st      *syncedGateway
	token   string
	mgmtKey string // to connect with when there is no token

	answer *gateway.DeviceKeys
	picks  map[string]config.SyncedKey // models of keys that need some
	err    error
	before time.Time // the look before this one
	asked  bool      // by the user
	over   bool      // the keys changed before this computer had them

	connected bool // by this look
	changes   []syncChange
	notes     []string
}

type syncChange struct{ what, command string }

// syncHow is why a look is made.
type syncHow struct {
	only   string        // one gateway
	asked  bool          // by the user: nothing is put off
	nowait bool          // leave it to the ay that looks right now
	fresh  time.Duration // a look younger than this is enough
	quick  bool          // for a start: only gateways that need no connecting
}

// syncTargets are the gateways ay can ask: with a token, or with a management
// key file to connect with. The key from the environment is for the gateway
// the user has in mind, and not for all of them.
func (a *app) syncTargets(c *config.Config, only string) []*syncLook {
	var out []*syncLook
	if a.home == "" {
		return nil
	}
	for _, n := range c.GatewayNames() {
		g := c.Gateways[n]
		if only != "" && n != only {
			continue
		}
		l := &syncLook{name: n, gw: g, token: gateway.ReadToken(a.syncDir(), n, g.URL)}
		if l.token == "" {
			l.mgmtKey, _ = gateway.ManagementKey(g.ManagementKeyFile, nil)
		}
		if l.token != "" || l.mgmtKey != "" {
			out = append(out, l)
		}
	}
	return out
}

// look asks the gateways for the keys of this computer's person and does what
// changed. It changes nothing for a gateway without a good answer.
func (a *app) look(ctx context.Context, how syncHow) ([]*syncLook, error) {
	c, err := a.load()
	if err != nil {
		return nil, err
	}
	targets := func() []*syncLook {
		return slices.DeleteFunc(a.syncTargets(c, how.only), func(l *syncLook) bool { return how.quick && l.token == "" })
	}
	if len(targets()) == 0 {
		return nil, nil
	}
	began := time.Now()
	wait := ctx
	if how.nowait {
		done, cancel := context.WithCancel(ctx)
		cancel()
		wait = done
	}
	unlock, err := a.lockSync(wait)
	if err != nil {
		return nil, err
	}
	defer unlock()
	// again: somebody else had the lock
	if c, err = a.load(); err != nil {
		return nil, err
	}
	st, now := a.readSyncState(), a.now()
	var looks []*syncLook
	for _, l := range targets() {
		l.st, l.asked = st.of(l.name, l.gw.URL), how.asked
		if l.token == "" && !l.st.Connecting.IsZero() {
			// that ay did not get to its end
			l.st.Problem, l.st.Connecting = syncLost, time.Time{}
			if err := a.writeSyncState(st); err != nil {
				return nil, err
			}
		}
		if l.token == "" && (l.st.Problem == syncLeft || l.st.Problem == syncLost && !how.asked) {
			continue
		}
		if !how.asked {
			waited := time.Since(began)
			if within(how.fresh, l.st.Looked, now) || waited > time.Second/10 && within(waited, l.st.Looked, now) {
				continue
			}
			if l.st.Hold.After(now) && !l.st.Hold.After(now.Add(syncHold)) {
				continue
			}
		}
		if l.token == "" && l.st.Problem == syncEnded {
			if how.asked {
				l.err = gateway.ErrDeviceOver
				looks = append(looks, l)
			}
			continue
		}
		l.before, l.st.Looked = l.st.Looked, now
		if l.token == "" {
			l.st.Connecting, l.st.Hold = now, now.Add(syncAgain)
		}
		looks = append(looks, l)
	}
	if len(looks) == 0 {
		return nil, nil
	}
	// noted first: a computer that cannot write must not ask for a token
	if err := a.writeSyncState(st); err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	for _, l := range looks {
		if l.err == nil {
			wg.Go(func() { a.askGateway(ctx, c, l) })
		}
	}
	wg.Wait()
	for _, l := range looks {
		a.settle(ctx, st, l)
		// they changed while this computer took them in
		for n := 0; l.over && n < syncRounds; n++ {
			l.over = false
			if c, err = a.load(); err != nil {
				return looks, err
			}
			a.askGateway(ctx, c, l)
			a.settle(ctx, st, l)
			slices.Sort(l.notes)
			l.notes = slices.Compact(l.notes)
		}
	}
	return looks, a.writeSyncState(st)
}

// askGateway does the requests of one look, and changes nothing but the token.
func (a *app) askGateway(ctx context.Context, c *config.Config, l *syncLook) {
	d := &gateway.Device{URL: l.gw.URL, Token: l.token, HTTP: a.http}
	if l.token == "" {
		one, cancel := context.WithTimeout(context.WithoutCancel(ctx), connectWait)
		who, err := d.ByManagementKey(one, l.mgmtKey, computerName())
		cancel()
		if err == nil {
			if err = gateway.WriteToken(a.syncDir(), l.name, l.gw.URL, d.Token); err != nil {
				err = fmt.Errorf("%w: %w", gateway.ErrLost, err)
			}
		}
		if err != nil {
			l.err = err
			return
		}
		l.token, l.connected = d.Token, true
		l.st.Person, l.st.Hold, l.st.ETag = who, time.Time{}, ""
	}
	etag := ""
	if a.upToDate(c, l) {
		etag = l.st.ETag
	}
	if l.answer, l.err = d.Keys(ctx, etag); l.err != nil || l.answer.Same {
		return
	}
	l.picks = map[string]config.SyncedKey{}
	had := map[string]*config.SyncedKey{}
	if sg := c.Synced.File.Gateways[l.name]; sg != nil && config.SameURL(sg.URL, l.gw.URL) {
		had = sg.Keys
	}
	for _, k := range l.answer.Keys {
		if !config.SyncedName(k.Name) || !k.Good() || c.Covers(k.Name, k.KeySHA256) != "" {
			continue
		}
		if k.Accounts == 0 {
			continue // nothing answers for it
		}
		if old := had[k.Name]; c.Runs(old) && old.Provider == providerOf(k) {
			continue
		}
		if p, ok := a.syncModels(ctx, c, d, k); ok {
			l.picks[k.Name] = p
		}
	}
}

// upToDate reports whether everything of the last answer is still here, so
// that "the same" is an answer to go on with.
func (a *app) upToDate(c *config.Config, l *syncLook) bool {
	sg := c.Synced.File.Gateways[l.name]
	if l.st.ETag == "" || c.Synced.Err != nil || sg == nil || !config.SameURL(sg.URL, l.gw.URL) || sg.Revision != l.st.Revision {
		return false
	}
	here := map[string]bool{}
	for _, k := range gateway.SyncedKeys(a.syncDir(), l.name, l.gw.URL) {
		here[gateway.KeySum(k)] = true
	}
	for n, k := range sg.Keys {
		if !here[k.KeySHA256] || !c.Runs(k) && !k.Idle(a.now()) && c.Covers(n, k.KeySHA256) == "" {
			return false
		}
	}
	return true
}

var kindRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)

// providerOf is the kind of accounts behind a key: one of ay's own, another
// one the gateway has, "" without an account, else mixed.
func providerOf(k gateway.DeviceKey) string {
	switch {
	case k.Provider == config.ProviderID("gemini"):
		return "gemini"
	case k.Provider == "" || kindRe.MatchString(k.Provider):
		return k.Provider
	}
	return "mixed"
}

const plainWindow = 200_000

// syncModels chooses models as ay login does. ok is false while the gateway
// lists none Claude Code can run.
func (a *app) syncModels(ctx context.Context, c *config.Config, d *gateway.Device, k gateway.DeviceKey) (config.SyncedKey, bool) {
	own := c.ClaudeModels
	templates := own.Opus != "" && own.Sonnet != "" && own.Haiku != ""
	claude := func() (config.SyncedKey, bool) {
		return config.SyncedKey{Models: config.NewAccountProfile("", "", "", own.Fable != "").Models}, true
	}
	provider := providerOf(k)
	if provider == "claude" && templates {
		return claude()
	}
	ids, limits, err := d.KeyModels(ctx, k.Key)
	if err != nil {
		return config.SyncedKey{}, false
	}
	order, known := []string{config.ProviderID(provider)}, slices.Contains(config.BareNames(), provider)
	if !known {
		// whatever the key reaches, those made for claude code first
		order = []string{"claude", "codex", "copilot", "antigravity", ""}
	}
	for _, p := range order {
		if p == "claude" && templates && len(accounts.Unlisted(config.Models{Opus: own.Opus, Sonnet: own.Sonnet, Haiku: own.Haiku, Fable: own.Fable}, ids)) == 0 {
			return claude()
		}
		list := accounts.Ours(p, ids)
		if len(list) == 0 && known {
			list = ids
		}
		if x, ok := accounts.PickModels(p, list); ok {
			window := accounts.Window(p, x.Models, limits)
			if p == "" {
				// claude code counts on 200k when nothing is set
				if window = accounts.Fit(plainWindow, p, x.Models, limits); window == plainWindow {
					window = 0
				}
			}
			return config.SyncedKey{Models: &x.Models, Window: window, AutocompactPct: x.Pct}, true
		}
	}
	return config.SyncedKey{}, false
}

// settle takes in what a gateway answered and writes down how it went.
func (a *app) settle(ctx context.Context, st *syncState, l *syncLook) {
	g := l.st
	g.Connecting = time.Time{}
	if l.err == nil {
		l.err = a.apply(ctx, st, l)
	}
	defer func() {
		if ctx.Err() != nil {
			g.Looked = l.before // out of time is not a look: the next one asks at once
		}
	}()
	now := a.now()
	if l.err == nil {
		g.Good, g.Hold, g.Problem, g.Detail = now, time.Time{}, "", ""
		if g.Confirm == "" || a.writeSyncState(st) != nil {
			return
		}
		// only now: everything is on the disk
		d := &gateway.Device{URL: l.gw.URL, Token: l.token, HTTP: a.http}
		switch err := d.Done(ctx, g.Confirm); {
		case err == nil:
			g.Confirm = ""
		case errors.Is(err, gateway.ErrRevisionOver):
			g.Confirm, g.ETag, l.over = "", "", true
		}
		return
	}
	g.Problem, g.Detail = syncAway, l.err.Error()
	switch {
	case errors.Is(l.err, gateway.ErrDeviceOver):
		g.Problem, g.Detail, g.ETag, g.Confirm = syncEnded, "", "", ""
		if err := gateway.WriteToken(a.syncDir(), l.name, "", ""); err != nil {
			g.Detail = err.Error()
		}
	case errors.Is(l.err, gateway.ErrNoDevices):
		g.Problem, g.Hold = syncOld, now.Add(syncHold)
		if !g.Good.IsZero() {
			g.Hold = now.Add(syncAgain) // it had them: more likely a restart
		}
	case errors.Is(l.err, gateway.ErrTooManyComputers):
		g.Problem, g.Hold = syncFull, now.Add(syncHold)
	case errors.Is(l.err, gateway.ErrLost):
		g.Problem = syncLost
	case errors.Is(l.err, gateway.ErrChoosePerson):
		g.Problem, g.Hold = syncChoose, now.Add(syncHold)
	case errors.Is(l.err, gateway.ErrRefused):
		// a few of those and the gateway bans this address
		g.Problem, g.Hold = syncNoKey, now.Add(syncHold)
	case errors.Is(l.err, gateway.ErrTooMany):
		g.Hold = now.Add(syncAgain)
	}
}

// apply writes the keys, the profiles and the commands of an answer, in an
// order that leaves working commands wherever it stops.
func (a *app) apply(ctx context.Context, st *syncState, l *syncLook) error {
	unlock, err := a.lockConfig(ctx) // an ay login in progress writes its profile first
	if err != nil {
		return err
	}
	defer unlock()
	before, err := a.load()
	if err != nil {
		return err
	}
	if g := before.Gateways[l.name]; g == nil || !config.SameURL(g.URL, l.gw.URL) {
		return errors.New("the gateway changed in the config meanwhile")
	}
	if l.answer.Same {
		return a.syncLinks(before, st, l, l.asked)
	}
	dir, file := a.syncDir(), before.Synced.File
	if err := before.Synced.Err; errors.Is(err, config.ErrNotOurs) || errors.Is(err, config.ErrNewerFile) {
		return err
	}
	old := file.Gateways[l.name]
	if old == nil || !config.SameURL(old.URL, l.gw.URL) {
		old = &config.SyncedGateway{Own: old != nil && old.Own, Since: a.now().UTC().Truncate(time.Second)}
	}
	next := &config.SyncedGateway{URL: l.gw.URL, Own: old.Own, Since: old.Since, Revision: l.answer.Revision, Keys: map[string]*config.SyncedKey{}}

	keys, all, again := []string{}, true, false
	for _, k := range l.answer.Keys {
		if !config.SyncedName(k.Name) {
			l.notes = append(l.notes, fmt.Sprintf("the gateway gave a key with a name ay cannot use: %.80q", k.Name))
			all = false
			continue
		}
		had := old.Keys[k.Name]
		if !k.Good() {
			l.notes = append(l.notes, "the gateway gave "+k.Name+" without a key that fits it")
			all = false
			if had != nil {
				next.Keys[k.Name] = had
			}
			continue
		}
		now := &config.SyncedKey{KeySHA256: k.KeySHA256, Provider: providerOf(k), Accounts: max(k.Accounts, 0), Paused: k.Paused, EndsAt: k.EndsAt}
		if had != nil && (had.Provider == now.Provider || now.Accounts == 0) {
			// also without an account: it can get one again
			now.Provider = had.Provider
			now.Models, now.Window, now.AutocompactPct = had.Models, had.Window, had.AutocompactPct
		}
		if p, ok := l.picks[k.Name]; ok {
			now.Models, now.Window, now.AutocompactPct = p.Models, p.Window, p.AutocompactPct
		} else if had != nil && now.Models == nil && had.Models != nil {
			// the old models until the new ones are known
			now.Provider, now.Models, now.Window, now.AutocompactPct = had.Provider, had.Models, had.Window, had.AutocompactPct
			if !now.Idle(a.now()) {
				all, again = false, true
			}
		}
		next.Keys[k.Name] = now
		keys = append(keys, k.Key)
	}

	// both the old and the new keys while the profiles change
	mine := gateway.SyncedKeys(dir, l.name, l.gw.URL)
	if err := gateway.WriteSyncedKeys(dir, l.name, l.gw.URL, slices.Concat(mine, keys)); err != nil {
		return err
	}
	if file.Gateways == nil {
		file.Gateways = map[string]*config.SyncedGateway{}
	}
	file.Gateways[l.name] = next
	if err := config.WriteSynced(dir, file); err != nil {
		return err
	}
	after, err := a.load()
	if err != nil {
		return err
	}
	gone := slices.DeleteFunc(slices.Collect(maps.Keys(old.Keys)), func(n string) bool { return next.Keys[n] != nil })
	failed := a.syncLinks(after, st, l, true, gone...)
	a.compare(before, after, l, old, next)
	keep := map[string]bool{}
	for _, k := range next.Keys {
		keep[k.KeySHA256] = true
	}
	pruned := slices.DeleteFunc(slices.Concat(mine, keys), func(k string) bool { return !keep[gateway.KeySum(k)] })
	if err := gateway.WriteSyncedKeys(dir, l.name, l.gw.URL, pruned); err != nil {
		return err
	}

	if failed != nil {
		return failed // the next look gets everything again
	}
	for n, k := range next.Keys {
		all = all && (after.Runs(k) || k.Idle(a.now()) || after.Covers(n, k.KeySHA256) != "")
	}
	l.st.Person, l.st.ETag, l.st.Revision, l.st.Confirm = l.answer.Person, l.answer.ETag, next.Revision, ""
	if again {
		l.st.ETag = ""
	}
	if all {
		l.st.Confirm = next.Revision
	}
	return nil
}

// syncedLink is a command ay made for a key. Two ays with a folder each keep
// the same list.
type syncedLink struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

func (x syncedLink) good() bool {
	return filepath.IsAbs(x.Dir) && strings.HasPrefix(x.Name, links.Prefix) && x.Name == filepath.Base(x.Name)
}

// syncLinks makes the commands of a gateway's profiles and removes those whose
// profile is gone, in every folder ay made them in. Only commands on the list
// are removed, and those of the keys that are gone now, and only while they are
// ay's. The list is written first, so that a crash leaves no command it lacks.
// all makes the ones that are missing too, which somebody may have deleted.
func (a *app) syncLinks(c *config.Config, st *syncState, l *syncLook, all bool, gone ...string) error {
	m := links.Commands(c, reserved)
	d, err := a.linkDir(c)
	if err != nil {
		return err
	}
	mine, others := map[string]bool{}, map[string]bool{} // without case: they are files
	for n, cmd := range m.Cmd {
		if p := c.Profiles[n]; p.Synced != nil && p.Gateway == l.name {
			mine[strings.ToLower(cmd)] = true
		} else {
			others[strings.ToLower(cmd)] = true
		}
	}
	list, todo := slices.Clone(l.st.Links), []links.Action{}
	drop := func(x syncedLink) {
		list = slices.DeleteFunc(list, func(y syncedLink) bool { return x == y })
	}
	for _, n := range c.SyncedProfiles() {
		if c.Profiles[n].Gateway != l.name {
			continue
		}
		cmd := m.Cmd[n]
		if cmd == "" {
			l.notes = append(l.notes, n+" has no command, ay has one of that name; start it with ay run "+n)
			continue
		}
		at := syncedLink{d.Path, cmd}
		if !all && slices.Contains(list, at) {
			continue
		}
		drop(at)
		acts, err := d.Plan([]string{cmd}, false)
		if err != nil {
			return err
		}
		if acts[0].Kind == links.Conflict {
			l.notes = append(l.notes, "no "+cmd+" command: "+acts[0].Why+"; start it with ay run "+n)
			continue
		}
		list, todo = append(list, at), append(todo, acts...)
	}
	for _, n := range gone {
		at := syncedLink{d.Path, links.Command(n)}
		if at.good() && d.Ours(filepath.Join(at.Dir, at.Name)) {
			drop(at)
			list = append(list, at)
		}
	}
	slices.SortFunc(list, func(x, y syncedLink) int {
		return cmp.Or(strings.Compare(x.Dir, y.Dir), strings.Compare(x.Name, y.Name))
	})
	if !slices.Equal(list, l.st.Links) {
		l.st.Links = slices.Clone(list)
		if err := a.writeSyncState(st); err != nil {
			return err
		}
	}

	var errs []error
	for _, act := range todo {
		if err := d.Apply([]links.Action{act}); err != nil {
			errs = append(errs, err)
			drop(syncedLink{d.Path, act.Name})
		}
	}
	l.st.Links = slices.DeleteFunc(list, func(x syncedLink) bool {
		name := strings.ToLower(x.Name)
		if mine[name] {
			return false
		}
		if others[name] || !x.good() {
			return true
		}
		if _, err := os.Stat(x.Dir); err != nil {
			return false // its disk may come back
		}
		_, _, err := links.Dir{Path: x.Dir, Self: d.Self}.Remove([]string{x.Name})
		if err != nil {
			errs = append(errs, err)
		}
		return err == nil
	})
	return errors.Join(errs...)
}

// compare says what an answer changed.
func (a *app) compare(before, after *config.Config, l *syncLook, old, next *config.SyncedGateway) {
	cmds := links.Commands(after, reserved).Cmd
	run := func(n string) string {
		if after.Profiles[n] != nil && cmds[n] == "" {
			return "ay run " + n
		}
		return links.Command(n)
	}
	shown := func(c *config.Config, n string) bool {
		p := c.Profiles[n]
		return p != nil && p.Synced != nil && p.Gateway == l.name
	}
	for _, n := range slices.Sorted(maps.Keys(next.Keys)) {
		k, had := next.Keys[n], old.Keys[n]
		what := ""
		switch {
		case !shown(after, n):
			if why := after.Synced.Hidden[[2]string{l.name, n}]; why != "" {
				l.notes = append(l.notes, "no command for "+n+": "+why)
			}
		case !shown(before, n):
			what = "new"
		case had == nil || had.KeySHA256 != k.KeySHA256:
			what = "renewed"
		case had.Provider != k.Provider || had.Accounts != k.Accounts || had.Paused != k.Paused || !sameTime(had.EndsAt, k.EndsAt):
			what = "changed"
		}
		if what != "" {
			l.changes = append(l.changes, syncChange{what, run(n)})
		}
	}
	for _, n := range slices.Sorted(maps.Keys(old.Keys)) {
		if next.Keys[n] == nil && shown(before, n) {
			l.changes = append(l.changes, syncChange{"gone", links.Command(n)})
		}
	}
	if d := after.Synced.Lost; d != "" && before.Synced.Lost == "" {
		l.notes = append(l.notes, lostDefault(d))
	}
}

func lostDefault(name string) string {
	return "the default profile " + name + " is gone; choose another one with ay default <name>"
}

func sameTime(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

// computerName is what the gateway calls this computer.
func computerName() string {
	name, _ := os.Hostname()
	name = strings.TrimSuffix(strings.TrimSpace(name), ".local")
	name = strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || !unicode.IsGraphic(r) {
			return -1
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	if name == "" {
		return "computer"
	}
	return name
}

// startSync has a process of its own look for new keys, once a minute. The
// status line calls it all the time: in between it costs one stat.
func (a *app) startSync() {
	if a.syncer == nil || a.cache == "" || a.home == "" {
		return
	}
	now := a.now()
	if st, err := os.Stat(a.syncStamp()); err == nil && within(syncEvery, st.ModTime(), now) {
		return
	}
	c, err := a.load()
	if err != nil || !slices.ContainsFunc(a.syncTargets(c, ""), func(l *syncLook) bool { return l.token != "" }) && !a.connectsSoon(c) && !a.familiesDue(c) {
		return
	}
	// without the stamp every call would start a process
	if a.touch(a.syncStamp(), now) == nil {
		a.syncer()
	}
}

// connectsSoon reports a gateway that ay may connect this computer to by
// itself now. Only a look in the background or ay sync does that: it can take
// longer than a start may wait.
func (a *app) connectsSoon(c *config.Config) bool {
	st, now := a.readSyncState(), a.now()
	return slices.ContainsFunc(a.syncTargets(c, ""), func(l *syncLook) bool {
		g := st.of(l.name, l.gw.URL)
		held := g.Hold.After(now) && !g.Hold.After(now.Add(syncHold))
		return l.token == "" && !held && g.Problem != syncEnded && g.Problem != syncLost && g.Problem != syncLeft
	})
}

// backgroundSync is ay __sync. Nobody sees its output, so how it went is in
// the state file.
func (a *app) backgroundSync(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, syncLimit)
	defer cancel()
	a.look(ctx, syncHow{nowait: true, fresh: syncFresh})
	if c, err := a.load(); err == nil && a.familiesDue(c) && a.touch(a.familiesStamp(), a.now()) == nil {
		a.silent().refreshFamilies(ctx)
	}
}

// lookFirst looks for new keys before ay lists or starts something. It waits
// for syncWait at most and goes on with what is there; the look goes on in the
// background then. Nothing in it stops a start.
func (a *app) lookFirst() {
	if a.syncWait <= 0 || a.home == "" {
		return
	}
	now := a.now()
	if st, err := os.Stat(a.syncSlow()); a.cache != "" && err == nil && within(syncEvery, st.ModTime(), now) {
		a.startSync()
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), a.syncWait)
		looks, _ := a.look(ctx, syncHow{quick: true})
		slow := ctx.Err() != nil
		cancel()
		if slow && a.cache != "" {
			a.touch(a.syncSlow(), now)
			if a.syncer != nil {
				a.touch(a.syncStamp(), now)
				a.syncer()
			}
		} else if c, err := a.load(); err == nil && (a.connectsSoon(c) || a.familiesDue(c)) {
			a.startSync()
		} else if len(looks) > 0 && a.cache != "" {
			a.touch(a.syncStamp(), now)
		}
	}
}

// sayOnce tells at a start what only the user can change, once. ay list says it
// each time.
func (a *app) sayOnce() {
	c, err := a.load()
	if err != nil {
		return
	}
	said, now := map[string]string{}, map[string]string{}
	readJSON(a.syncSaidPath(), &said)
	st := a.readSyncState()
	for _, n := range slices.Sorted(maps.Keys(st.Gateways)) {
		g := st.Gateways[n]
		if x := c.Gateways[n]; x == nil || !config.SameURL(x.URL, g.URL) || !yours(g.Problem) {
			continue
		}
		now[n] = g.Problem
		if said[n] != g.Problem {
			fmt.Fprintln(a.stderr, "note: "+syncProblem(n, g))
		}
	}
	if !maps.Equal(said, now) {
		writeJSON(a.syncSaidPath(), now)
	}
}

// syncProblem says why the last look at a gateway brought nothing, "" when it
// did.
func syncProblem(name string, g *syncedGateway) string {
	switch g.Problem {
	case "", syncLeft:
		return ""
	case syncEnded:
		return "gateway " + name + " does not know this computer any more. Its commands stay, but get no changes; to connect again, run ay connect " + name
	case syncChoose:
		return "gateway " + name + " cannot tell by itself whose computer this is; run ay connect " + name
	case syncOld:
		return "gateway " + name + " does not hand out keys to computers: it is too old, or its back office is off"
	case syncFull:
		return "gateway " + name + " has as many computers of yours as it allows. Take one away in its back office, under your name and Computers, then run ay sync"
	case syncLost:
		return "gateway " + name + " gave no answer when ay connected this computer. It may be in your list there now, without ever being used: in the back office, take it away under your name and Computers. To try again, run ay sync"
	case syncNoKey:
		return "gateway " + name + " refused the management key, so ay could not connect this computer"
	}
	return "the last look at gateway " + name + " did not finish: " + g.Detail
}
