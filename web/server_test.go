package web

import (
	"bufio"
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/passes"
	"github.com/rahulkaushal04/hop-on-wifi/router"
)

// fakeRouter imitates the router pages, including uppercase, multi-line tags.
type fakeRouter struct {
	mu   sync.Mutex
	in   bool
	nets [8]struct { // 1 to 3 are 2.4 GHz, 5 to 7 are 5 GHz
		on        bool
		ssid, key string
	}
	delay time.Duration
}

func (f *fakeRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	login := strings.Contains(r.URL.Path, "login")
	switch {
	case r.Method == "POST" && login:
		want := fmt.Sprintf("%x", md5.Sum([]byte("p%40ss%20word1:abc123")))
		f.in = r.PostFormValue("LoginPasswordValue") == want
	case r.Method == "POST":
		time.Sleep(f.delay)
		i, _ := strconv.Atoi(r.PostFormValue("CurSSIDIdx"))
		box := "APOn"
		if strings.Contains(r.URL.Path, "wlan5") {
			i, box = i+4, "WlEnable"
		}
		f.nets[i].on = r.PostFormValue(box) == "1"
		f.nets[i].ssid, f.nets[i].key = r.PostFormValue("SSID"), r.PostFormValue("PreSharedKey")
	case login || !f.in:
		fmt.Fprint(w, "Welcome to AOT5221ZY var sid = 'abc123';")
	default:
		i, _ := strconv.Atoi(r.URL.Query().Get("EditSSIDIdx"))
		index, box := i, "APOn"
		if strings.Contains(r.URL.Path, "wlan5") {
			i, box = i+4, "WlEnable"
		}
		n, checked := f.nets[i], ""
		if n.on {
			checked = "CHECKED"
		}
		fmt.Fprintf(w, `<form name="moreap_edit"><input name="MbssMaxNum" value="4"><INPUT TYPE="HIDDEN" NAME="CurSSIDIdx" VALUE="%d">
<INPUT TYPE="HIDDEN"
 NAME="BssidNum"
 VALUE="4"><input type="checkbox" name="%s" %s>
<script>document.moreap_edit.OldSSID.value = decodeURIComponent("%s");
document.moreap_edit.OldWPAKey.value = decodeURIComponent("%s");</script>`, index, box, checked, url.PathEscape(n.ssid), url.PathEscape(n.key))
	}
}

const phone = "192.168.1.50:8765"

func setup(t *testing.T) (*fakeRouter, *Server) {
	f := &fakeRouter{}
	testServer := httptest.NewTLSServer(f)
	t.Cleanup(testServer.Close)
	dir := t.TempDir()
	m, err := passes.New(filepath.Join(dir, "passes.json"), func(u, p string) (router.Router, error) {
		return router.SignIn(testServer.URL, u, p, filepath.Join(dir, "certificate.json"))
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Passes: m, PINFile: filepath.Join(dir, "pin.json"), PhoneHost: func() string { return phone },
		OpenPhone: func() error { return nil }, Detect: func() (string, error) { return router.Detect(testServer.URL, filepath.Join(dir, "certificate.json")) }})
	if err != nil {
		t.Fatal(err)
	}
	return f, s
}

type call struct {
	path, body, host, from, cookie string
}

func do(s *Server, c call) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://x"+c.path, strings.NewReader(c.body))
	r.Host, r.RemoteAddr = c.host, c.from
	r.Header.Set("X-Hop-On", "1")
	if c.cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: c.cookie})
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func pc(path, body string) call {
	return call{path: path, body: body, host: "127.0.0.1:8765", from: "127.0.0.1:5000"}
}

func mobile(path, body, token string) call {
	return call{path: path, body: body, host: phone, from: "192.168.1.60:5000", cookie: token}
}

func TestFlowFromComputerAndPhone(t *testing.T) {
	f, s := setup(t)
	want := func(c call, code int, has string) *httptest.ResponseRecorder {
		t.Helper()
		w := do(s, c)
		if w.Code != code || !strings.Contains(w.Body.String(), has) {
			t.Fatal(c.path, w.Code, w.Body.String())
		}
		return w
	}
	want(pc("/api/detect", "{}"), 200, `"model":"Airtel AOT5221ZY"`)
	want(pc("/api/login", `{"user":"admin","password":"wrong"}`), 502, "sign-in failed")
	want(pc("/api/login", `{"user":"admin","password":"p@ss word1"}`), 200, `"signedIn":true`)

	want(mobile("/api/create", `{"minutes":60}`, ""), 401, `"authed":false`)
	want(mobile("/api/pin-login", `{"pin":"123456"}`, ""), 502, "not right") // no PIN set yet
	want(pc("/api/pin", `{"pin":"12ab"}`), 502, "6 digits")
	want(pc("/api/pin", `{"pin":"123456"}`), 200, `"pinSet":true`)
	token := want(mobile("/api/pin-login", `{"pin":"123456"}`, ""), 200, `"authed":true`).Result().Cookies()[0].Value

	want(mobile("/api/create", `{"name":"Study group","minutes":60}`, token), 200, `"created":1`)
	want(mobile("/api/qr", `{"slot":1}`, token), 200, "data:image/png;base64,")
	want(mobile("/api/login", `{"user":"admin","password":"p@ss word1"}`, token), 502, "computer running Hop-on")
	want(mobile("/api/pin", `{"pin":"000000"}`, token), 502, "computer running Hop-on")
	want(mobile("/api/remove", `{"slot":1}`, token), 200, `"passes":[]`)
	if f.nets[1].on {
		t.Fatal("still on")
	}

	for range maxWrongPINs {
		want(mobile("/api/pin-login", `{"pin":"000000"}`, ""), 502, "not right")
	}
	want(mobile("/api/pin-login", `{"pin":"123456"}`, ""), 502, "Too many")
	want(pc("/api/pin", `{"pin":"654321"}`), 200, "")
	want(mobile("/api/refresh", "{}", token), 401, "") // a new PIN signs phones out
	want(mobile("/api/pin-login", `{"pin":"654321"}`, ""), 200, `"authed":true`)
}

func TestOtherOriginsAreRefused(t *testing.T) {
	_, s := setup(t)
	for _, c := range []call{
		{host: "evil.example:8765", from: "127.0.0.1:5000"}, // DNS rebinding
		{host: "127.0.0.1:8765", from: "192.168.1.60:5000"}, // forged Host from the network
	} {
		c.path, c.body = "/api/logout", "{}"
		if w := do(s, c); w.Code != 403 {
			t.Fatal(c.host, c.from, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:8765/api/logout", strings.NewReader("{}"))
	r.RemoteAddr = "127.0.0.1:5000"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r) // no X-Hop-On header
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestEvents(t *testing.T) {
	_, s := setup(t)
	// Requests marked "Phone" are presented as coming from a phone on the home network.
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Phone") != "" {
			r.Host, r.RemoteAddr = phone, "192.168.1.60:5000"
		}
		s.ServeHTTP(w, r)
	}))
	defer testServer.Close()

	open := func(headers map[string]string) (*http.Response, func() string, *bufio.Scanner) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(cancel)
		r, _ := http.NewRequestWithContext(ctx, "GET", testServer.URL+"/api/events", nil)
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		res, err := testServer.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		lines := bufio.NewScanner(res.Body)
		// next returns the next non-empty line, or "" once the stream has ended.
		return res, func() string {
			for lines.Scan() {
				if lines.Text() != "" {
					return lines.Text()
				}
			}
			return ""
		}, lines
	}

	if res, _, _ := open(map[string]string{"Phone": "1"}); res.StatusCode != 401 {
		t.Fatal("phone without a session", res.StatusCode)
	}
	if res, _, _ := open(map[string]string{"Sec-Fetch-Site": "cross-site"}); res.StatusCode != 403 {
		t.Fatal("another website", res.StatusCode)
	}

	do(s, pc("/api/pin", `{"pin":"123456"}`))
	token := do(s, mobile("/api/pin-login", `{"pin":"123456"}`, "")).Result().Cookies()[0].Value
	_, computer, _ := open(nil)
	_, handset, handsetLines := open(map[string]string{"Phone": "1", "Cookie": sessionCookie + "=" + token})
	for _, next := range []func() string{computer, handset} {
		if got := next(); got != "retry: 2000" {
			t.Fatal(got)
		}
	}

	do(s, pc("/api/login", `{"user":"admin","password":"p@ss word1"}`))
	for _, next := range []func() string{computer, handset} {
		if got := next(); got != "data: changed" {
			t.Fatal("after sign-in", got)
		}
	}

	do(s, pc("/api/pin", `{"pin":"654321"}`)) // signs the phone out
	for {
		// Earlier changes may still be queued, but the phone's stream must end.
		if got := handset(); got == "" {
			break
		} else if got != "data: changed" {
			t.Fatal(got)
		}
	}
	// Ended by the server, not by this test giving up.
	if err := handsetLines.Err(); err != nil {
		t.Fatal("phone stream stayed open", err)
	}
}

// HOPON_DEMO=1 go test ./web -run Demo -timeout 0 serves the screens against the fake router.
func TestDemo(t *testing.T) {
	if os.Getenv("HOPON_DEMO") == "" {
		t.Skip("set HOPON_DEMO=1")
	}
	f, s := setup(t)
	f.delay = time.Second
	t.Log("demo on http://127.0.0.1:8766  user: admin  password: p@ss word1")
	s.PhoneHost = func() string { return "" }
	t.Fatal(http.ListenAndServe("127.0.0.1:8766", s))
}

func TestPasswordPhoneAddressAndCookie(t *testing.T) {
	f, s := setup(t)
	do(s, pc("/api/login", `{"user":"admin","password":"p@ss word1"}`))
	do(s, pc("/api/create", `{"minutes":60}`))
	do(s, pc("/api/pin", `{"pin":"123456"}`))
	cookie := do(s, mobile("/api/pin-login", `{"pin":"123456"}`, "")).Result().Cookies()[0]
	if cookie.MaxAge != 30*24*60*60 {
		t.Fatal("cookie forgotten when the browser closes", cookie.MaxAge)
	}
	if w := do(s, mobile("/api/qr", `{"slot":1}`, cookie.Value)); !strings.Contains(w.Body.String(), `"key":"`+f.nets[1].key+`"`) {
		t.Fatal(w.Body.String())
	}
	if w := do(s, mobile("/api/qr", `{"slot":1}`, "")); w.Code != 401 || strings.Contains(w.Body.String(), f.nets[1].key) {
		t.Fatal("password without a session", w.Code)
	}
	if w := do(s, pc("/api/qr", `{"slot":0}`)); !strings.Contains(w.Body.String(), "data:image/png") {
		t.Fatal("no code for the phone address", w.Body.String())
	}
	if w := do(s, mobile("/api/extend", `{"slot":1,"minutes":60}`, cookie.Value)); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func TestCreateOnFiveGHz(t *testing.T) {
	f, s := setup(t)
	do(s, pc("/api/login", `{"user":"admin","password":"p@ss word1"}`))
	w := do(s, pc("/api/create", `{"minutes":60,"fiveGHz":true}`))
	if w.Code != 200 || !f.nets[5].on || f.nets[1].on || !strings.Contains(w.Body.String(), `"has5GHz":true`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
