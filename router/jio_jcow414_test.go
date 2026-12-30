package router

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
		if id == 1 || id == 4 {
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
	if j.SlotCount() != 4 {
		t.Fatalf("got %d slots, want AP2, AP3, AP5 and AP6", j.SlotCount())
	}
	for slot := 1; slot <= 4; slot++ {
		got, err := j.ReadNetwork(slot)
		if err != nil || got.On || got.SSID != fmt.Sprintf("Guest & %d", (slot-1)%2+1) || j.FiveGHz(slot) != (slot > 2) {
			t.Fatalf("slot %d: %+v %v", slot, got, err)
		}
	}
	for _, slot := range []int{0, 5, 6} {
		if _, err := j.ReadNetwork(slot); err != errUnexpectedPage {
			t.Fatalf("read slot %d: %v", slot, err)
		}
		for _, on := range []bool{true, false} {
			if err := j.WriteNetwork(slot, Network{On: on}, 0); err != errUnexpectedPage {
				t.Fatalf("write slot %d: %v", slot, err)
			}
		}
	}
}

func TestJioRejectUnsafeLayout(t *testing.T) {
	page := jioAPTable(0)
	if got, err := parseJioAPs(jioAPTable(1)); err != errUnexpectedPage || got != nil {
		t.Fatalf("accepted missing primary: %+v, %v", got, err)
	}
	for _, tc := range []struct{ name, old, new string }{
		{"shared across bands", "Jio_5", "Jio_2"},
		{"shared primary", "Jio_2", "Jio_1"},
		{"wrong spare band", "2.4 GHz", "5 GHz"},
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

func TestJioPass(t *testing.T) {
	for _, scenario := range []string{"AP2", "AP3", "AP5", "AP6", "dropped replies", "unconfirmed save", "ignored activation", "ignored revoke", "missing token", "open network", "ambiguous security"} {
		t.Run(scenario, func(t *testing.T) {
			slot, id := 1, "2"
			switch scenario {
			case "AP3":
				slot, id = 2, "3"
			case "AP5", "dropped replies":
				slot, id = 3, "5"
			case "AP6":
				slot, id = 4, "6"
			}
			original := fmt.Sprintf("Guest & %d", (slot-1)%2+1)
			ssid, on := original, false
			var switches, saves atomic.Int32
			var dropRead atomic.Bool
			if scenario == "dropped replies" {
				wait, step := settleWait, settleStep
				settleWait, settleStep = time.Second, time.Millisecond
				t.Cleanup(func() { settleWait, settleStep = wait, step })
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.RequestURI() {
				case "/cgi-bin/login_advance.cgi":
					http.NotFound(w, r)
				case "/":
					fmt.Fprint(w, jioLogin)
				case "/platform.cgi?page=accessPoints.html":
					if dropRead.Swap(false) {
						panic(http.ErrAbortHandler)
					}
					// The 5 GHz rows use the same SSIDs. Change only the selected row.
					prefix, row, _ := strings.Cut(jioAPTable(0), `<tr id="`+id+`">`)
					row = strings.Replace(row, html.EscapeString(original), html.EscapeString(ssid), 1)
					if on {
						row = strings.Replace(row, "disableIcon", "enableIcon", 1)
					}
					table := prefix + `<tr id="` + id + `">` + row
					fmt.Fprint(w, `SRCMTF1_JCOW414_R2.61<input name="token" value="ap-token">`, table)
				case "/platform.cgi":
					r.ParseForm()
					f := r.PostForm
					switch {
					case f.Has("button.login.users.dashboard"):
						fmt.Fprint(w, "SRCMTF1_JCOW414_R2.61")
					case f.Has("button.edit.profiles.profiles." + id):
						if f.Get("configRowId") != id || f.Get("thispage") != "profiles.html" {
							t.Error("wrong editor")
						}
						if scenario != "missing token" {
							fmt.Fprint(w, `<input type="hidden" name="token" value="editor-token">`)
						}
						fmt.Fprintf(w, `<input type="hidden" name="dot11Profile.profileName" value="Jio_%s"><input name="dot11Profile.ssid" value="%s"><input name="dot11Profile.pskPassAscii" type="password" value="********"><input type="submit" name="button.config.profiles.profiles.%s" value="Save">`, id, html.EscapeString(ssid), id)
						for name, label := range map[string]string{"security": "WPA2", "authMethods": "PSK", "pairwiseCiphers": "CCMP"} {
							if scenario == "open network" && name == "security" {
								label = "Open"
							}
							fmt.Fprintf(w, `<select name="dot11Profile.%s"><option selected value="%s">%s</option>`, name, label, label)
							if scenario == "ambiguous security" && name == "security" {
								fmt.Fprint(w, `<option selected value="OPEN">Open</option>`)
							}
							fmt.Fprint(w, "</select>")
						}
					case f.Has("button.config.profiles.profiles." + id):
						if f.Get("thispage") != "profiles.html" || r.Referer() != "https://"+r.Host+"/platform.cgi?page=profiles.html" {
							t.Error("missing profile page context")
						}
						saves.Add(1)
						if on || f.Get("dot11Profile.profileName") != "Jio_"+id || f.Get("token") != "editor-token" || f.Get("dot11Profile.security") != "WPA2" {
							t.Error("unsafe profile save")
						}
						ssid = f.Get("dot11Profile.ssid")
						if scenario == "dropped replies" && saves.Load() == 1 {
							dropRead.Store(true)
						}
						if scenario != "unconfirmed save" {
							if f.Get("dot11Profile.pskPassAscii") == "" {
								t.Error("missing key")
							}
							fmt.Fprint(w, "Operation succeeded")
						}
					case f.Has("button.enable.accessPoints.accessPoints") || f.Has("button.disable.accessPoints.accessPoints"):
						switches.Add(1)
						if f.Get("accessPoints.checkbox") != id || f.Get("token") != "ap-token" {
							t.Error("wrong AP or token")
						}
						enable := f.Has("button.enable.accessPoints.accessPoints")
						if enable && scenario != "ignored activation" || !enable && scenario != "ignored revoke" {
							on = enable
							if scenario == "dropped replies" {
								dropRead.Store(true)
								panic(http.ErrAbortHandler)
							}
						}
					default:
						t.Error("unexpected form")
					}
				default:
					t.Error("unexpected page")
				}
			}))
			defer server.Close()
			j, err := SignIn(server.URL, "user", "password", "")
			if err != nil {
				t.Fatal(err)
			}
			n := Network{On: true, SSID: "Test guest", Key: "test-key-&+42"}
			err = j.WriteNetwork(slot, n, 30)
			switch scenario {
			case "missing token", "open network", "ambiguous security", "unconfirmed save":
				if err == nil || switches.Load() != 0 || scenario != "unconfirmed save" && saves.Load() != 0 {
					t.Fatal("unsafe write")
				}
				return
			case "ignored activation":
				if err != errJioUnconfirmed {
					t.Fatal("unconfirmed activation", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if j.WriteNetwork(slot, Network{On: true, SSID: "different"}, 0) == nil {
				t.Fatal("overwrote active AP")
			}
			if err := j.WriteNetwork(slot, n, 60); err != nil || saves.Load() != 1 || switches.Load() != 1 {
				t.Fatal("extension changed AP", err)
			}
			j, err = SignIn(server.URL, "user", "password", "")
			if err != nil {
				t.Fatal(err)
			}
			if got, err := j.ReadNetwork(slot); err != nil || !got.On || got.Key != "" || got.SSID != n.SSID {
				t.Fatalf("restart: %+v %v", got, err)
			}
			n.On = false
			n.Key = "replacement-key"
			err = j.WriteNetwork(slot, n, 0)
			if switches.Load() != 2 {
				t.Fatal("unexpected toggle count", switches.Load())
			}
			if scenario == "ignored revoke" {
				if err != errJioUnconfirmed {
					t.Fatal("unconfirmed revoke", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReadAfterChangeStopsOnOtherErrors(t *testing.T) {
	for _, want := range []error{ErrSession, ErrCertificateChanged, errUnexpectedPage} {
		attempts := 0
		_, err := readAfterChange(func() (Network, error) {
			attempts++
			if attempts > 1 {
				t.Fatal("retried a non-connectivity error")
			}
			return Network{}, want
		})
		if err != want {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
}

func TestReadAfterChangeTimesOut(t *testing.T) {
	old := settleWait
	settleWait = 0
	defer func() { settleWait = old }()
	_, err := readAfterChange(func() (Network, error) { return Network{}, errUnreachable })
	if err != errUnreachable {
		t.Fatalf("got %v, want unreachable", err)
	}
}
