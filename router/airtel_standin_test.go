package router

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// standIn answers like the router's More AP pages, built from their real field names.
type standIn struct {
	nets  map[string]Network // by "2.4/1", "5/3"
	posts map[string]url.Values
	deaf  bool // accepts a save and does nothing
	drops bool // stops answering once a save arrives, as when Wi-Fi restarts
	gone  bool
	blips int // requests lost after a save before it answers again
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.blips > 0 && len(s.posts) > 0 {
		s.blips--
		panic(http.ErrAbortHandler)
	}
	if s.gone = s.gone || (s.drops && r.Method == "POST"); s.gone {
		panic(http.ErrAbortHandler)
	}
	band, box := "2.4", "APOn"
	if strings.HasPrefix(r.URL.Path, "/cgi-bin/wlan5_") {
		band, box = "5", "WlEnable"
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "_moreap_edit.cgi"):
		index := r.URL.Query().Get("EditSSIDIdx")
		n, checked := s.nets[band+"/"+index], ""
		if n.On {
			checked = "checked"
		}
		count := `name="BssidNum" value="4"`
		if band == "5" {
			count = `name="MbssMaxNum" value="4"><input name="MaxAssoc" value="64"`
		}
		fmt.Fprintf(w, `<form name="moreap_edit"><input %s><input name="CurSSIDIdx" value="%s">
<input type="checkbox" name="%s" %s></form><script>
document.moreap_edit.OldSSID.value = decodeURIComponent("%s");
document.moreap_edit.OldWPAKey.value = decodeURIComponent("%s");</script>`,
			count, index, box, checked, url.PathEscape(n.SSID), url.PathEscape(n.Key))
	case strings.HasSuffix(r.URL.Path, "_moreAP.cgi"):
		r.ParseForm()
		key := band + "/" + r.PostForm.Get("CurSSIDIdx")
		s.posts[key] = r.PostForm
		if !s.deaf {
			s.nets[key] = Network{On: r.PostForm.Get(box) == "1", SSID: r.PostForm.Get("SSID"), Key: r.PostForm.Get("PreSharedKey")}
		}
	default:
		io.WriteString(w, "ok") // the sign-in form
	}
}

func signedIn(t *testing.T) (*standIn, Router) {
	s := &standIn{nets: map[string]Network{"5/3": {On: true, SSID: "Mesh", Key: "m"}}, posts: map[string]url.Values{}}
	ts := httptest.NewTLSServer(s)
	t.Cleanup(ts.Close)
	r, err := airtelSignIn(newRouterClient(ts.URL), "var sid = 'abc123'", "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	return s, r
}

func TestBothBands(t *testing.T) {
	_, r := signedIn(t)
	if r.SlotCount() != 6 || r.FiveGHz(3) || !r.FiveGHz(4) {
		t.Fatal("want three 2.4 GHz slots and then three 5 GHz slots:", r.SlotCount())
	}
	if n, err := r.ReadNetwork(6); err != nil || !n.On || n.SSID != "Mesh" {
		t.Fatal("row 3 on 5 GHz:", n, err)
	}
}

func TestWriteSendsWhatTheRouterPageSends(t *testing.T) {
	s, r := signedIn(t)
	n := Network{On: true, SSID: "Hop-on 1", Key: "example-key-1"}
	for slot, c := range map[int]struct {
		post string
		want map[string]string
	}{
		1: {"2.4/1", map[string]string{"APOn": "1", "EncrypTypeMode": "AESEncryption", "AuthMode": "WPA2PSK", "timeLimit": "720", "BssidNum": "4"}},
		4: {"5/1", map[string]string{"WlEnable": "1", "EncrypTypeMode": "AESEncryption", "WpaAuthMode": "psk2",
			"WpaEncryMode": "AESEncryption", "BeaconType": "11i", "CurSecurityMode": "3", "MbssMaxNum": "4", "MaxAssoc": "64"}},
	} {
		if err := r.WriteNetwork(slot, n, 400); err != nil {
			t.Fatal(slot, err)
		}
		for field, want := range c.want {
			if got := s.posts[c.post].Get(field); got != want {
				t.Errorf("slot %s: %s = %q, want %q", strconv.Itoa(slot), field, got, want)
			}
		}
		if got, err := r.ReadNetwork(slot); err != nil || got != n {
			t.Fatal(slot, got, err)
		}
	}
	if _, ok := s.posts["5/1"]["timeLimit"]; ok {
		t.Error("the 5 GHz page has no time limit")
	}
}

func TestIgnoredSaveIsReported(t *testing.T) {
	s, r := signedIn(t)
	s.deaf = true
	for _, slot := range []int{1, 4} {
		if err := r.WriteNetwork(slot, Network{On: true, SSID: "x", Key: "12345678"}, 0); err == nil {
			t.Error("claimed a change the router did not make", slot)
		}
	}
}

// The message is shown on screen as it is, so it must be said once and without network internals.
func TestLostConnectionMessageIsPlain(t *testing.T) {
	s, r := signedIn(t)
	s.drops = true
	quickSettle(t)
	err := r.WriteNetwork(1, Network{On: true, SSID: "x", Key: "12345678"}, 0)
	if err == nil || err.Error() != errUnreachable.Error() {
		t.Fatal(err)
	}
}

// quickSettle keeps the wait after a save short.
func quickSettle(t *testing.T) {
	wait, step := settleWait, settleStep
	settleWait, settleStep = 200*time.Millisecond, time.Millisecond
	t.Cleanup(func() { settleWait, settleStep = wait, step })
}

// Saving restarts the router's Wi-Fi, so the first reads afterwards can fail.
func TestSaveSurvivesAShortDrop(t *testing.T) {
	s, r := signedIn(t)
	quickSettle(t)
	s.blips = 3
	if err := r.WriteNetwork(1, Network{On: true, SSID: "x", Key: "12345678"}, 0); err != nil {
		t.Fatal(err)
	}
}
