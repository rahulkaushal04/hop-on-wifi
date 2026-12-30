package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

func TestJioAccessPoints(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RequestURI() != "/platform.cgi?page=accessPoints.html" {
			t.Error("unexpected request")
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, jioAPTable(0))
	}))
	defer server.Close()
	got, err := readJioAPs(newRouterClient(server.URL))
	want := []jioAP{
		{"2", "Jio_2", "Guest & 1", false, false},
		{"3", "Jio_3", "Guest & 2", false, false},
		{"5", "Jio_5", "Guest & 1", true, true},
		{"6", "Jio_6", "Guest & 2", false, true},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v", got, err)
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
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
	if _, err := parseJioAPs(`<form><input type="password" name="users.password"></form>`); err != ErrSession {
		t.Fatalf("session error: %v", err)
	}
}
