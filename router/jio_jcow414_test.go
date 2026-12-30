package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func jioAPTable(skip int) string {
	var b strings.Builder
	b.WriteString(`<table id="recordsData"><thead><tr><th>Status</th></tr></thead><tbody>`)
	for _, id := range []int{4, 1, 6, 2, 5, 3} {
		if id == skip {
			continue
		}
		band := "2.4 GHz"
		if id > 3 {
			band = "5 GHz"
		}
		status := "disableIcon"
		if id == 1 || id == 4 || id == 5 {
			status = "enableIcon"
		}
		fmt.Fprintf(&b, `<tr id="%d"><td class="%s sorting_1"></td><td>ap%d</td><td>%s</td><td>Guest &amp; %d</td><td></td><td>WPA2</td><td>Jio_%d</td></tr>`, id, status, id, band, (id-1)%3, id)
	}
	return b.String() + "</tbody></table>"
}

const jioLogin = `<title>Jio Centrum Home Gateway : </title>
<input name="thispage" value="index.html"><input name="users.password">
<button name="button.login.users.dashboard">Login</button>`

func TestJioAccessPoints(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "https://"+r.Host || r.Referer() != "https://"+r.Host+"/" {
			t.Error("missing gateway origin or referrer")
		}
		if r.Method == "POST" && r.URL.Path == "/platform.cgi" {
			if r.PostFormValue("users.username") != "user" || r.PostFormValue("users.password") != "a&b +" || r.PostFormValue("button.login.users.dashboard") != "Login" || r.PostFormValue("thispage") != "index.html" {
				t.Error("wrong sign-in form")
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "test"})
			fmt.Fprint(w, "Welcome")
			return
		}
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value != "test" || r.Method != "GET" || r.URL.RequestURI() != "/platform.cgi?page=accessPoints.html" {
			t.Error("unexpected request")
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, "SRCMTF1_JCOW414_R2.61", jioAPTable(0))
	}))
	defer server.Close()
	j, err := jioSignIn(newRouterClient(server.URL), jioLogin, "user", "a&b +")
	if err != nil {
		t.Fatal(err)
	}
	if j.SlotCount() != 4 || j.FiveGHz(2) || !j.FiveGHz(3) {
		t.Fatal("wrong band split")
	}
	got := j.slots
	want := []jioAP{
		{"2", "Guest & 1", false, false},
		{"3", "Guest & 2", false, false},
		{"5", "Guest & 1", true, true},
		{"6", "Guest & 2", false, true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestJioRejectUnsafeLayout(t *testing.T) {
	page := jioAPTable(0)
	if got, err := parseJioAPs(jioAPTable(1)); err != errUnexpectedPage || got != nil {
		t.Fatalf("accepted missing primary: %+v, %v", got, err)
	}
	for _, tc := range []struct{ name, old, new string }{
		{"shared primary", "Jio_2", "Jio_1"},
		{"wrong band", "5 GHz", "2.4 GHz"},
		{"duplicate row", `id="2"`, `id="3"`},
		{"unknown status", "disableIcon", "pending"},
		{"ambiguous status", "disableIcon", "disableIcon enableIcon"},
		{"unexpected AP", "ap3", "ap7"},
		{"other table", "recordsData", "profiles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := strings.Replace(page, tc.old, tc.new, 1)
			if got, err := parseJioAPs(changed); err != errUnexpectedPage || got != nil {
				t.Fatalf("got %+v", got)
			}
		})
	}
	if _, err := parseJioAPs(`<form><input type="password" name="users.password"></form>`); err != ErrSession {
		t.Fatalf("session error: %v", err)
	}
}

func TestJioLoginRefused(t *testing.T) {
	for name, reply := range map[string]string{"refused": jioLogin, "different model": "SRCMTF1_JCOW411_R2.61", "redirect": "redirect"} {
		t.Run(name, func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" && r.URL.Query().Get("page") == "accessPoints.html" {
					fmt.Fprint(w, jioLogin)
					return
				}
				attempts.Add(1)
				if reply == "redirect" {
					http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
					return
				}
				fmt.Fprint(w, reply)
			}))
			defer server.Close()
			c := newRouterClient(server.URL)
			if _, err := jioSignIn(c, "unrelated", "u", "p"); err != errUnexpectedPage || attempts.Load() != 0 {
				t.Fatal("unexpected login page accepted")
			}
			want := ErrSession
			if name == "different model" {
				want = errUnexpectedPage
			}
			if _, err := jioSignIn(c, jioLogin, "u", "p"); err != want || attempts.Load() != 1 {
				t.Fatalf("requests=%d, err=%v", attempts.Load(), err)
			}
		})
	}
}
