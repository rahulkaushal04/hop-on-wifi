package passes

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/router"
)

type fakeRouter struct {
	nets    [4]router.Network
	broken  bool          // writes fail
	expired bool          // next call says the session is gone
	lost    bool          // writes apply, then the router stops answering
	away    bool          // nothing answers
	stuck   int           // writes to this slot fail
	hold    chan struct{} // when set, a write waits here
}

var errAway = errors.New("unreachable")

func (f *fakeRouter) SlotCount() int { return 3 }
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

	a, err := m.Create("Study group", 60)
	if err != nil || a.Slot != 1 || a.SSID != "Hop-on 1" || !f.nets[1].On {
		t.Fatal(a, err)
	}
	b, err := m.Create("", 0)
	if err != nil || b.Slot != 3 || b.Name != "Pass" || b.SSID != "Hop-on 3" || !b.Ends.IsZero() {
		t.Fatal("must skip a network switched on outside Hop-on", b, err)
	}
	for _, bad := range []string{"study group", "no;semi", strings.Repeat("x", 25)} {
		if _, err := m.Create(bad, 60); err == nil {
			t.Fatal("accepted name", bad)
		}
	}
	if _, err := m.Create("Third", 60); err == nil {
		t.Fatal("no free network, but a pass was made")
	}
	if _, err := m.Create("x", 4); err == nil {
		t.Fatal("unknown duration accepted")
	}
	if _, text, err := m.QRText(1); err != nil || !strings.Contains(text, "S:Hop-on 1;P:"+f.nets[1].Key) {
		t.Fatal(text, err)
	}
	old := f.nets[1].Key
	if err := m.Remove(1); err != nil || f.nets[1].On || f.nets[1].Key == old || len(m.Snapshot().Passes) != 1 {
		t.Fatal("revoke", err)
	}
}

func TestExpiryOnlyClaimsWhatTheRouterConfirms(t *testing.T) {
	f, m, file, logins := setup(t)
	if _, err := m.Create("Uncle", 30); err != nil {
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
	if _, err := m.Create("A", 0); err != nil {
		t.Fatal(err)
	}
	f.nets[1].On = false
	if err := m.Sync(); err != nil || len(m.Snapshot().Passes) != 0 {
		t.Fatal("still listed", err)
	}
	m.Create("B", 0)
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
	if _, err := m.Create("Refused", 60); err == nil || len(m.Snapshot().Passes) != 0 {
		t.Fatal("router refused, yet listed", err)
	}
	f.broken, f.lost = false, true // switched on, then no answer
	if _, err := m.Create("Study group", 60); err == nil {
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
	m.Create("A", 0)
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
		if _, err := m.Create(name, 30); err != nil {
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
	if _, err := m.Create("A", 0); err != nil {
		t.Fatal(err)
	}
	f.hold = make(chan struct{})
	done := make(chan error)
	go func() {
		_, err := m.Create("B", 0)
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
		if _, err := m.Create("", minutes); err == nil {
			t.Errorf("%d minutes was accepted", minutes)
		}
	}
	p, err := m.Create("", 95)
	if left := p.Ends.Sub(m.now()); err != nil || left > 95*time.Minute || left < 94*time.Minute {
		t.Fatalf("ends in %v, %v", left, err)
	}
}
