package passes

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/router"
)

type fakeRouter struct {
	nets    [7]router.Network
	five    int           // 5 GHz slots, numbered after the three 2.4 GHz ones
	broken  bool          // writes fail
	expired bool          // next call says the session is gone
	lost    bool          // writes apply, then the router stops answering
	away    bool          // nothing answers
	stuck   int           // writes to this slot fail
	hold    chan struct{} // when set, a write waits here
}

var errAway = errors.New("unreachable")

func (f *fakeRouter) SlotCount() int     { return 3 + f.five }
func (f *fakeRouter) FiveGHz(s int) bool { return s > 3 }
func (f *fakeRouter) ReadNetwork(s int) (router.Network, error) {
	if f.away {
		return router.Network{}, errAway
	}
	if f.expired {
		f.expired = false
		return router.Network{}, router.ErrSession
	}
	return f.nets[s], nil
}
func (f *fakeRouter) WriteNetwork(s int, n router.Network, _ int) error {
	if f.hold != nil {
		f.hold <- struct{}{}
		<-f.hold
	}
	if f.broken || f.stuck == s {
		return errors.New("router said no")
	}
	f.nets[s] = n
	if f.lost {
		f.away = true
		return errAway
	}
	return nil
}

func setup(t *testing.T) (*fakeRouter, *Manager, string, *int) {
	f, logins, file := &fakeRouter{}, 0, filepath.Join(t.TempDir(), "passes.json")
	m, err := New(file, func(_, p string) (router.Router, error) {
		logins++
		if p != "right" {
			return nil, router.ErrSession
		}
		return f, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SignIn("admin", "right"); err != nil {
		t.Fatal(err)
	}
	return f, m, file, &logins
}

func TestPassLifecycle(t *testing.T) {
	f, m, _, _ := setup(t)
	f.nets[2] = router.Network{On: true, SSID: "someone else's"}

	a, err := m.Create("Study group", 60, false)
	if err != nil || a.Slot != 1 || !named(a.SSID, "1") || !f.nets[1].On {
		t.Fatal(a, err)
	}
	b, err := m.Create("", 0, false)
	if err != nil || b.Slot != 3 || b.Name != "Pass" || !named(b.SSID, "3") || !b.Ends.IsZero() {
		t.Fatal("must skip a network switched on outside Hop-on", b, err)
	}
	for _, bad := range []string{"study group", "no;semi", strings.Repeat("x", 25)} {
		if _, err := m.Create(bad, 60, false); err == nil {
			t.Fatal("accepted name", bad)
		}
	}
	if _, err := m.Create("Third", 60, false); err == nil {
		t.Fatal("no free network, but a pass was made")
	}
	if _, err := m.Create("x", 4, false); err == nil {
		t.Fatal("unknown duration accepted")
	}
	if _, text, err := m.QRText(1); err != nil || !strings.Contains(text, "S:"+a.SSID+";P:"+f.nets[1].Key) {
		t.Fatal(text, err)
	}
	old := f.nets[1].Key
	if err := m.Remove(1); err != nil || f.nets[1].On || f.nets[1].Key == old || len(m.Snapshot().Passes) != 1 {
		t.Fatal("revoke", err)
	}
}

func TestExpiryOnlyClaimsWhatTheRouterConfirms(t *testing.T) {
	f, m, file, logins := setup(t)
	if _, err := m.Create("Uncle", 30, false); err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return time.Now().Add(31 * time.Minute) }

	f.broken = true
	if err := m.Expire(); err == nil || len(m.Snapshot().Passes) != 1 {
		t.Fatal("pass vanished although the router refused", err)
	}
	// After a restart the pass is still listed, and removed once signed in.
	again, err := New(file, m.signInToRouter)
	if err != nil || len(again.Snapshot().Passes) != 1 || again.Snapshot().SignedIn {
		t.Fatal("restart", err)
	}
	f.broken, f.expired = false, true
	again.now = m.now
	before := *logins
	if err := again.SignIn("admin", "right"); err != nil || len(again.Snapshot().Passes) != 0 || f.nets[1].On {
		t.Fatal("not removed at sign-in", err)
	}
	if *logins != before+2 {
		t.Fatal("expired session should sign in again once", *logins-before)
	}
}

func TestSwitchedOffOnRouterAndStalePassword(t *testing.T) {
	f, m, _, logins := setup(t)
	if _, err := m.Create("A", 0, false); err != nil {
		t.Fatal(err)
	}
	f.nets[1].On = false
	if err := m.Sync(); err != nil || len(m.Snapshot().Passes) != 0 {
		t.Fatal("still listed", err)
	}
	m.Create("B", 0, false)
	m.routerPassword, f.expired = "stale", true
	before := *logins
	if err := m.Sync(); err == nil || m.Snapshot().SignedIn || *logins != before+1 {
		t.Fatal("must try a bad password once, then forget it", err)
	}
}

func TestKeyAndQRText(t *testing.T) {
	if got := wifiQRText("a;b", "c:d"); got != `WIFI:T:WPA;S:a\;b;P:c\:d;;` {
		t.Fatal(got)
	}
	if k := newWiFiKey(); len(k) != 16 || !strings.ContainsAny(k, "@#*-_") || !strings.ContainsAny(k, "23456789") {
		t.Fatal("weak key")
	}
}

func TestPassIsNeverOnWithoutBeingListed(t *testing.T) {
	f, m, file, _ := setup(t)
	f.broken = true
	if _, err := m.Create("Refused", 60, false); err == nil || len(m.Snapshot().Passes) != 0 {
		t.Fatal("router refused, yet listed", err)
	}
	f.broken, f.lost = false, true // switched on, then no answer
	if _, err := m.Create("Study group", 60, false); err == nil {
		t.Fatal("claimed success without confirmation")
	}
	if p := m.Snapshot().Passes; len(p) != 1 || !p[0].Pending || p[0].Ends.IsZero() {
		t.Fatal("must stay listed, unconfirmed, with its time limit", p)
	}
	if _, _, err := m.QRText(1); err == nil {
		t.Fatal("gave out a code for an unconfirmed pass")
	}
	if again, err := New(file, m.signInToRouter); err != nil || len(again.Snapshot().Passes) != 1 {
		t.Fatal("forgotten after a restart", err)
	}
	f.lost, f.away = false, false
	if err := m.Expire(); err != nil || m.Snapshot().Passes[0].Pending {
		t.Fatal("not confirmed once the router answers", err)
	}
	if _, _, err := m.QRText(1); err != nil {
		t.Fatal(err)
	}
}

func TestUnreachableRouterDoesNotSignOut(t *testing.T) {
	f, m, _, _ := setup(t)
	connect := m.signInToRouter
	m.signInToRouter = func(string, string) (router.Router, error) { return nil, errAway }
	m.Create("A", 0, false)
	f.expired = true
	if err := m.Sync(); err == nil || !m.Snapshot().SignedIn {
		t.Fatal("a rebooting router signed Hop-on out", err)
	}
	m.signInToRouter = connect
	f.expired = true
	if err := m.Sync(); err != nil {
		t.Fatal(err)
	}
}

func TestOneStuckPassDoesNotKeepTheOthers(t *testing.T) {
	f, m, _, _ := setup(t)
	for _, name := range []string{"A", "B", "C"} {
		if _, err := m.Create(name, 30, false); err != nil {
			t.Fatal(err)
		}
	}
	m.now = func() time.Time { return time.Now().Add(time.Hour) }
	f.stuck = 1
	if err := m.Expire(); err == nil || f.nets[2].On || f.nets[3].On || len(m.Snapshot().Passes) != 1 {
		t.Fatal(err, m.Snapshot().Passes)
	}
}

func TestCodeDoesNotWaitForTheRouter(t *testing.T) {
	f, m, _, _ := setup(t)
	if _, err := m.Create("A", 0, false); err != nil {
		t.Fatal(err)
	}
	f.hold = make(chan struct{})
	done := make(chan error)
	go func() {
		_, err := m.Create("B", 0, false)
		done <- err
	}()
	<-f.hold // the router is now busy with B
	got := make(chan error, 1)
	go func() {
		_, _, err := m.QRText(1)
		got <- err
	}()
	select {
	case err := <-got:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("waited for the router")
	}
	f.hold <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestCustomTimeLimit(t *testing.T) {
	_, m, _, _ := setup(t)
	for _, minutes := range []int{-1, 4, maxMinutes + 1} {
		if _, err := m.Create("", minutes, false); err == nil {
			t.Errorf("%d minutes was accepted", minutes)
		}
	}
	p, err := m.Create("", 95, false)
	if left := p.Ends.Sub(m.now()); err != nil || left > 95*time.Minute || left < 94*time.Minute {
		t.Fatalf("ends in %v, %v", left, err)
	}
}

func TestEndIsWallClock(t *testing.T) {
	_, m, _, _ := setup(t)
	p, err := m.Create("A", 30, false)
	// A monotonic reading stops while a Mac sleeps, which would end the pass late.
	if err != nil || strings.Contains(p.Ends.String(), "m=") {
		t.Fatal(err, p.Ends)
	}
}

func TestNetworkTakenOverByTheOwnerIsLeftAlone(t *testing.T) {
	for _, on := range []bool{true, false} {
		f, m, _, _ := setup(t)
		if _, err := m.Create("A", 30, false); err != nil {
			t.Fatal(err)
		}
		mine := router.Network{On: on, SSID: "Mine", Key: "k"}
		f.nets[1] = mine
		m.now = func() time.Time { return time.Now().Add(time.Hour) }
		if err := m.Expire(); err != nil || f.nets[1] != mine || len(m.Snapshot().Passes) != 0 {
			t.Fatal(on, err, f.nets[1], m.Snapshot().Passes)
		}
	}
}

func TestOwnNetworksAreCounted(t *testing.T) {
	f, m, _, _ := setup(t)
	f.nets[2] = router.Network{On: true, SSID: "Mine"}
	if _, err := m.Create("A", 0, false); err != nil {
		t.Fatal(err)
	}
	if err := m.Sync(); err != nil || m.Snapshot().Others != 1 {
		t.Fatal("others:", m.Snapshot().Others, err)
	}
	f.nets[3] = router.Network{On: true, SSID: "Mine too"}
	_, err := m.Create("B", 0, false)
	if err == nil || !strings.Contains(err.Error(), "on the router") || m.Snapshot().Others != 2 {
		t.Fatal(m.Snapshot().Others, err)
	}
	m.SignOut()
	if s := m.Snapshot(); s.MaxPasses != 0 || s.Others != 0 {
		t.Fatal("signed out, nothing is known about the router", s)
	}
}

func TestExtend(t *testing.T) {
	f, m, _, _ := setup(t)
	p, _ := m.Create("A", 60, false)
	if err := m.Extend(p.Slot, 60); err != nil || m.Snapshot().Passes[0].Ends.Sub(p.Ends) != time.Hour || !f.nets[1].On {
		t.Fatal(err, m.Snapshot().Passes)
	}
	before := m.Snapshot().Passes[0].Ends
	f.broken = true
	if err := m.Extend(p.Slot, 60); err == nil || !m.Snapshot().Passes[0].Ends.Equal(before) {
		t.Fatal("claimed more time although the router refused", err)
	}
	f.broken = false
	if err := m.Extend(p.Slot, maxMinutes); err != nil || m.Snapshot().Passes[0].Ends.After(m.now().Add(maxMinutes*time.Minute)) {
		t.Fatal("over 7 days", err)
	}
	forever, _ := m.Create("B", 0, false)
	if m.Extend(forever.Slot, 60) == nil {
		t.Fatal("a pass with no limit has nothing to add to")
	}
}

func TestKeyIsNeverSavedAndNamesInAnyScript(t *testing.T) {
	f, m, file, _ := setup(t)
	for _, name := range []string{"Dad's friends", "मेहमान"} {
		if _, err := m.Create(name, 0, false); err != nil {
			t.Fatal(name, err)
		}
	}
	saved, _ := os.ReadFile(file)
	if m.Key(1) != f.nets[1].Key || strings.Contains(string(saved), f.nets[1].Key) {
		t.Fatal("key missing, or written to disk")
	}
}

func TestRecheckNoticesButNeverSignsIn(t *testing.T) {
	f, m, _, logins := setup(t)
	if _, err := m.Create("A", 60, false); err != nil {
		t.Fatal(err)
	}
	f.expired = true
	before := *logins
	if err := m.Recheck(); err != nil || *logins != before || len(m.Snapshot().Passes) != 1 || !m.Snapshot().SignedIn {
		t.Fatal("a background check took the router's admin session", err, *logins-before)
	}
	f.nets[1].On = false // switched off on the router
	if err := m.Recheck(); err != nil || len(m.Snapshot().Passes) != 0 {
		t.Fatal(err, m.Snapshot().Passes)
	}
	m.SignOut()
	if err := m.Recheck(); err != nil {
		t.Fatal("signed out, there is nothing to do:", err)
	}
}

func TestFiveGHzPass(t *testing.T) {
	f, m, _, _ := setup(t)
	f.five = 3
	f.nets[6] = router.Network{On: true, SSID: "Mesh"}
	if err := m.Sync(); err != nil || !m.Snapshot().Has5GHz {
		t.Fatal(err, m.Snapshot())
	}
	a, err := m.Create("A", 0, true)
	if err != nil || a.Slot < 4 || a.Slot > 5 || !strings.HasSuffix(a.SSID, " 5G") || !f.nets[a.Slot].On {
		t.Fatal(a, err)
	}
	b, err := m.Create("B", 0, true)
	if err != nil || b.Slot == a.Slot || b.Slot == 6 || a.SSID == b.SSID {
		t.Fatal(b, err)
	}
	if _, err := m.Create("C", 0, true); err == nil || !strings.Contains(err.Error(), "5 GHz") || f.nets[6].SSID != "Mesh" {
		t.Fatal("a full band must not spill over or take a network that is on:", err)
	}
	if c, err := m.Create("C", 0, false); err != nil || c.Slot > 3 || !named(c.SSID, "1") {
		t.Fatal(c, err)
	}
}

// named reports whether ssid is the name of a pass with this number: "Hop-on 1 K7Q".
func named(ssid, number string) bool {
	return regexp.MustCompile(`^Hop-on ` + number + ` [A-Z2-9]{3}$`).MatchString(ssid)
}

// A device that joined an earlier pass keeps its password, so a name must not come back with a new one.
func TestEveryPassGetsItsOwnNetworkName(t *testing.T) {
	f, m, _, _ := setup(t)
	f.five = 3
	seen := map[string]bool{}
	for _, fiveGHz := range []bool{false, false, false, true, true, true} {
		p, err := m.Create("x", 60, fiveGHz)
		if err != nil {
			t.Fatal(err)
		}
		if seen[p.SSID] || len(p.SSID) > 32 || strings.HasSuffix(p.SSID, " 5G") != fiveGHz {
			t.Fatal(p.SSID)
		}
		seen[p.SSID] = true
		if err := m.Remove(p.Slot); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMaskedKey(t *testing.T) {
	f, m, file, _ := setup(t)
	p, err := m.Create("Study group", 60, false)
	if err != nil {
		t.Fatal(err)
	}
	key := m.Key(p.Slot)
	f.nets[p.Slot].Key = ""
	if err = m.Sync(); err != nil || key == "" || m.Key(p.Slot) != key {
		t.Fatal("lost generated key during sync", err)
	}
	data, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(data), key) {
		t.Fatal("key persisted or file unavailable", err)
	}
	m.SignOut()
	if err = m.SignIn("admin", "right"); err != nil || m.Key(p.Slot) != "" {
		t.Fatal("recovered a masked key after sign-out", err)
	}
	if err = m.Remove(p.Slot); err != nil || f.nets[p.Slot].On {
		t.Fatal("could not revoke without the original key", err)
	}
}
