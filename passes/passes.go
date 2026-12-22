// Package passes hands out temporary Wi-Fi passes and takes them back.
//
// A pass is one of the router's spare networks, switched on with a new name and key.
// The package follows two rules:
//   - A network is never on without being written down, so it can always be switched off.
//   - A pass is never reported as on or off until the router confirms it.
//
// Manager has two locks. routerMu is held for as long as the router takes, which can be
// a minute. viewMu is only ever held briefly, so screens stay responsive meanwhile.
// Methods ending in "Locked" expect the caller to hold routerMu.
package passes

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/router"
	"github.com/rahulkaushal04/hop-on-wifi/store"
)

// The shortest and longest time limit, in minutes. A limit of 0 means until revoked.
const (
	minMinutes = 5
	maxMinutes = 7 * 24 * 60
)

// Pass is one spare network that Hop-on switched on. It holds no key.
type Pass struct {
	Slot int       `json:"slot"`
	Name string    `json:"name"`
	SSID string    `json:"ssid"`
	Ends time.Time `json:"ends,omitzero"`
	// Pending means the router has not yet confirmed the network is on.
	Pending bool `json:"pending,omitempty"`
}

// Snapshot is what the screens show: the state at one moment, safe to read while the router is busy.
type Snapshot struct {
	SignedIn  bool      `json:"signedIn"`
	Passes    []Pass    `json:"passes"`
	MaxPasses int       `json:"max"`
	CheckedAt time.Time `json:"checkedAt,omitzero"`
}

// Manager owns the passes and the router session. It is safe for concurrent use.
type Manager struct {
	signInToRouter func(user, password string) (router.Router, error)
	listFile       string
	now            func() time.Time

	routerMu                   sync.Mutex // one router operation at a time; guards session to passes
	session                    router.Router
	routerUser, routerPassword string         // memory only, never written to disk
	keys                       map[int]string // Wi-Fi key by slot, memory only
	passes                     []Pass

	viewMu   sync.Mutex // guards snapshot, qrTexts and changed, so screens load while the router is busy
	snapshot Snapshot
	qrTexts  map[int]string // QR text of each confirmed pass
	changed  chan struct{}
}

// New loads the saved passes from listFile. signInToRouter is called to sign in,
// and again when the router session expires.
func New(listFile string, signInToRouter func(user, password string) (router.Router, error)) (*Manager, error) {
	m := &Manager{signInToRouter: signInToRouter, listFile: listFile, now: time.Now, keys: map[int]string{}, changed: make(chan struct{})}
	if err := store.Load(listFile, &m.passes); err != nil {
		return nil, err
	}
	m.publishLocked()
	return m, nil
}

// Snapshot returns the current state without waiting for the router.
func (m *Manager) Snapshot() Snapshot {
	m.viewMu.Lock()
	defer m.viewMu.Unlock()
	return m.snapshot
}

// Changed returns a channel that is closed at the next change, to wake every open screen.
func (m *Manager) Changed() <-chan struct{} {
	m.viewMu.Lock()
	defer m.viewMu.Unlock()
	return m.changed
}

// NotifyScreens tells open screens to look again.
func (m *Manager) NotifyScreens() {
	m.viewMu.Lock()
	defer m.viewMu.Unlock()
	close(m.changed)
	m.changed = make(chan struct{})
}

// publishLocked copies the working state for readers and wakes the open screens.
func (m *Manager) publishLocked() {
	defer m.NotifyScreens() // runs after the unlock below
	m.viewMu.Lock()
	defer m.viewMu.Unlock()
	m.snapshot.SignedIn = m.session != nil
	m.snapshot.Passes = append([]Pass{}, m.passes...)
	m.qrTexts = map[int]string{}
	for _, p := range m.passes {
		if !p.Pending && m.keys[p.Slot] != "" {
			m.qrTexts[p.Slot] = wifiQRText(p.SSID, m.keys[p.Slot])
		}
	}
	m.snapshot.MaxPasses = 3
	if m.session != nil {
		m.snapshot.MaxPasses = m.session.SlotCount()
	}
}

// saveLocked publishes the passes and writes them to disk. Keys are never written.
func (m *Manager) saveLocked() error {
	slices.SortFunc(m.passes, func(a, b Pass) int { return a.Slot - b.Slot })
	m.publishLocked()
	return store.Save(m.listFile, m.passes)
}

// withSession runs operation on the router session. If the session has expired, it signs
// in again once and retries.
func (m *Manager) withSession(operation func(router.Router) error) error {
	if m.session == nil {
		return errors.New("Sign in to the router on the computer running Hop-on first.")
	}
	err := operation(m.session)
	if !errors.Is(err, router.ErrSession) {
		return err
	}
	r, err := m.signInToRouter(m.routerUser, m.routerPassword)
	if err != nil {
		// Never retry a password the router refused: it locks. An unreachable router,
		// say while it reboots, has refused nothing.
		if errors.Is(err, router.ErrSession) {
			m.signOutLocked()
		}
		return err
	}
	m.session = r
	return operation(r)
}

// SignIn signs in to the router and checks every pass against it. The login is kept
// in memory only, to renew the session.
func (m *Manager) SignIn(user, password string) error {
	m.routerMu.Lock()
	defer m.routerMu.Unlock()
	r, err := m.signInToRouter(user, password)
	if err != nil {
		return err
	}
	m.session, m.routerUser, m.routerPassword = r, user, password
	m.publishLocked()
	return m.syncLocked()
}

// signOutLocked forgets the login and every key.
func (m *Manager) signOutLocked() {
	m.session, m.routerUser, m.routerPassword = nil, "", ""
	clear(m.keys)
	m.publishLocked()
}

// SignOut forgets the router login and keys. Passes stay listed and their networks stay on.
func (m *Manager) SignOut() {
	m.routerMu.Lock()
	defer m.routerMu.Unlock()
	m.signOutLocked()
}

// Sync drops passes that the router says are off, reads the keys of the rest,
// then removes any that are due.
func (m *Manager) Sync() error {
	m.routerMu.Lock()
	defer m.routerMu.Unlock()
	return m.syncLocked()
}

// syncLocked is Sync for a caller that already holds routerMu.
func (m *Manager) syncLocked() error {
	var kept []Pass
	for _, p := range m.passes {
		var network router.Network
		if err := m.withSession(func(r router.Router) (err error) { network, err = r.ReadNetwork(p.Slot); return }); err != nil {
			return err
		}
		switch {
		case network.On && network.SSID == p.SSID:
			p.Pending, m.keys[p.Slot] = false, network.Key
			kept = append(kept, p)
		case network.On && p.Pending:
			kept = append(kept, p) // see confirmLocked
		}
	}
	m.passes = kept
	m.viewMu.Lock()
	m.snapshot.CheckedAt = m.now()
	m.viewMu.Unlock()
	if err := m.saveLocked(); err != nil {
		return err
	}
	return m.expireLocked()
}

// Expire removes due passes and re-checks unconfirmed ones. A pass stays listed until the router confirms it is off.
func (m *Manager) Expire() error {
	m.routerMu.Lock()
	defer m.routerMu.Unlock()
	return m.expireLocked()
}

// expireLocked is Expire for a caller that already holds routerMu. Signed out, it does nothing.
func (m *Manager) expireLocked() error {
	if m.session == nil {
		return nil
	}
	var errs []error // every pass gets its turn, whatever happens to the others
	for _, p := range slices.Clone(m.passes) {
		switch {
		case !p.Ends.IsZero() && !m.now().Before(p.Ends):
			errs = append(errs, m.removeLocked(p.Slot))
		case p.Pending:
			errs = append(errs, m.confirmLocked(p.Slot))
		}
	}
	return errors.Join(errs...)
}

var passNamePattern = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,24}$`)

// chooseName validates the requested name, or picks "Pass", "Pass 2", ... when it is empty.
func (m *Manager) chooseName(name string) (string, error) {
	taken := func(n string) bool {
		return slices.ContainsFunc(m.passes, func(p Pass) bool { return strings.EqualFold(p.Name, n) })
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Pass"
		for i := 2; taken(name); i++ {
			name = fmt.Sprintf("Pass %d", i)
		}
		return name, nil
	}
	if !passNamePattern.MatchString(name) {
		return "", errors.New("Use up to 24 letters, numbers, spaces, - or _ for the name.")
	}
	if taken(name) {
		return "", fmt.Errorf("A pass called %q already exists.", name)
	}
	return name, nil
}

// Create switches on a free spare network and returns the new pass. minutes is 0 or from
// minMinutes to maxMinutes. If the router does not confirm, the pass is kept as Pending and an
// error returned.
func (m *Manager) Create(name string, minutes int) (Pass, error) {
	m.routerMu.Lock()
	defer m.routerMu.Unlock()
	if minutes != 0 && (minutes < minMinutes || minutes > maxMinutes) {
		return Pass{}, errors.New("Choose a time from 5 minutes to 7 days.")
	}
	name, err := m.chooseName(name)
	if err != nil {
		return Pass{}, err
	}
	// Only a network that is off is taken, so one switched on outside Hop-on is left alone.
	slot := 0
	for s := 1; slot == 0 && s <= m.Snapshot().MaxPasses; s++ {
		if m.indexOfSlot(s) >= 0 {
			continue
		}
		var network router.Network
		if err := m.withSession(func(r router.Router) (err error) { network, err = r.ReadNetwork(s); return }); err != nil {
			return Pass{}, err
		}
		if !network.On {
			slot = s
		}
	}
	if slot == 0 {
		return Pass{}, errors.New("All spare networks are in use. Revoke a pass first.")
	}
	// Anyone nearby can see the network name, so it never carries the name typed for the pass.
	p := Pass{Slot: slot, Name: name, SSID: fmt.Sprintf("Hop-on %d", slot), Pending: true}
	if minutes > 0 {
		p.Ends = m.now().Add(time.Duration(minutes) * time.Minute)
	}
	network := router.Network{On: true, SSID: p.SSID, Key: newWiFiKey()}
	// Written down before the router is touched: a network must never be on without Hop-on knowing.
	m.keys[slot] = network.Key
	m.passes = append(m.passes, p)
	if err := m.saveLocked(); err != nil {
		m.forgetLocked(slot)
		m.publishLocked()
		return Pass{}, err
	}
	if err := m.withSession(func(r router.Router) error { return r.WriteNetwork(slot, network, minutes) }); err != nil {
		// The router may have applied it anyway, so ask. If it cannot say, the pass stays listed.
		asked := m.confirmLocked(slot)
		switch i := m.indexOfSlot(slot); {
		case i < 0:
			return Pass{}, err
		case asked != nil || m.passes[i].Pending:
			return Pass{}, fmt.Errorf("The router did not confirm the new pass, so it is listed as not confirmed. Check again, or revoke it. (%w)", err)
		}
	}
	i := m.indexOfSlot(slot)
	m.passes[i].Pending = false
	p = m.passes[i]
	return p, m.saveLocked()
}

// indexOfSlot returns the position of the pass in that slot, or -1.
func (m *Manager) indexOfSlot(slot int) int {
	return slices.IndexFunc(m.passes, func(p Pass) bool { return p.Slot == slot })
}

// forgetLocked drops a pass from memory only; the caller saves.
func (m *Manager) forgetLocked(slot int) {
	delete(m.keys, slot)
	m.passes = slices.DeleteFunc(m.passes, func(p Pass) bool { return p.Slot == slot })
}

// confirmLocked asks the router about a pass it has not confirmed yet. Call with routerMu held.
func (m *Manager) confirmLocked(slot int) error {
	var network router.Network
	if err := m.withSession(func(r router.Router) (err error) { network, err = r.ReadNetwork(slot); return }); err != nil {
		return err
	}
	i := m.indexOfSlot(slot)
	switch {
	case !network.On:
		m.forgetLocked(slot)
	case network.SSID == m.passes[i].SSID:
		m.passes[i].Pending, m.keys[slot] = false, network.Key
	default:
		return nil // on, but not readable as ours: keep it, so it can still be revoked
	}
	return m.saveLocked()
}

// Remove switches a pass off and replaces its key. The pass stays listed if the router refuses.
func (m *Manager) Remove(slot int) error {
	m.routerMu.Lock()
	defer m.routerMu.Unlock()
	return m.removeLocked(slot)
}

// removeLocked is Remove for a caller that already holds routerMu.
func (m *Manager) removeLocked(slot int) error {
	i := m.indexOfSlot(slot)
	if i < 0 {
		return errors.New("That pass no longer exists.")
	}
	switchedOff := router.Network{On: false, SSID: m.passes[i].SSID, Key: newWiFiKey()}
	if err := m.withSession(func(r router.Router) error { return r.WriteNetwork(slot, switchedOff, 0) }); err != nil {
		return err
	}
	m.forgetLocked(slot)
	return m.saveLocked()
}

// QRText returns the text for a pass's QR code. It never waits for the router.
func (m *Manager) QRText(slot int) (Pass, string, error) {
	m.viewMu.Lock()
	defer m.viewMu.Unlock()
	for _, p := range m.snapshot.Passes {
		if p.Slot == slot && m.qrTexts[slot] != "" {
			return p, m.qrTexts[slot], nil
		}
	}
	return Pass{}, "", errors.New("No code for this pass yet. Sign in to the router on the computer, then check again.")
}

// wifiQRText is the text phone cameras read to join a network, with special characters escaped.
func wifiQRText(ssid, key string) string {
	escape := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`).Replace
	return "WIFI:T:WPA;S:" + escape(ssid) + ";P:" + escape(key) + ";;"
}

// secureRandomInt returns a random number in [0, n) from the system's secure source.
func secureRandomInt(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(v.Int64())
}

// newWiFiKey has upper, lower, digit and symbol, as the router requires, and needs no QR escaping.
func newWiFiKey() string {
	sets := []string{"ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnpqrstuvwxyz", "23456789", "@#*-_"}
	all := strings.Join(sets, "")
	key := make([]byte, 16)
	for i := range key {
		set := all
		if i < len(sets) {
			set = sets[i]
		}
		key[i] = set[secureRandomInt(len(set))]
	}
	for i := len(key) - 1; i > 0; i-- {
		j := secureRandomInt(i + 1)
		key[i], key[j] = key[j], key[i]
	}
	return string(key)
}
