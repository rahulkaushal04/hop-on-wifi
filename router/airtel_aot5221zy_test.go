package router

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAirtelTimer(t *testing.T) {
	for asked, want := range map[int]int{0: 0, 5: 30, 30: 30, 90: 180, 361: 720, 720: 720, 721: 1440, 1440: 1440, 1441: 0} {
		if got := airtelTimer(asked); got != want {
			t.Errorf("airtelTimer(%d) = %d, want %d", asked, got, want)
		}
	}
}

func TestBusyPageIsNotSignedOut(t *testing.T) {
	page := "<html>Please wait</html>"
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, page) }))
	defer ts.Close()
	a := &airtelRouter{c: newRouterClient(ts.URL)}
	if _, err := a.ReadNetwork(1); err == nil || errors.Is(err, ErrSession) {
		t.Fatal("a busy router reads as signed out, so the password would be sent again:", err)
	}
	for _, signIn := range []string{"var sid = 'abc123';", `<script>top.location="/cgi-bin/login_advance.cgi"</script>`} {
		page = signIn
		if _, err := a.ReadNetwork(1); !errors.Is(err, ErrSession) {
			t.Fatal(signIn, "must mean the session is gone:", err)
		}
	}
}

func TestSpareNetworkCountComesFromTheRouter(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `<form name="moreap_edit"><input name="BssidNum" value="3"><input name="MbssMaxNum" value="3">
<input type="checkbox" name="APOn"><input type="checkbox" name="WlEnable">`)
	}))
	defer ts.Close()
	r, err := airtelSignIn(newRouterClient(ts.URL), "var sid = 'abc123'", "u", "p")
	if err != nil || r.SlotCount() != 4 {
		t.Fatal("main plus two spares on each band means four:", r, err)
	}
}
