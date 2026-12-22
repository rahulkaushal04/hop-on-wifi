package router

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/rahulkaushal04/hop-on-wifi/store"
)

func TestCertificateIsRememberedAndEnforced(t *testing.T) {
	requests := 0
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		io.WriteString(w, "<html>TestModel</html>")
	}))
	defer ts.Close()

	accept := true
	saved := drivers
	defer func() { drivers = saved }()
	drivers = []Driver{{
		Model:            "TestModel",
		matchesLoginPage: func(string) bool { return true },
		signIn: func(*routerClient, string, string, string) (Router, error) {
			if !accept {
				return nil, ErrSession
			}
			return nil, nil
		},
	}}

	file := filepath.Join(t.TempDir(), "certificate.json")
	var stored savedCertificate
	load := func() savedCertificate {
		stored = savedCertificate{}
		if err := store.Load(file, &stored); err != nil {
			t.Fatal(err)
		}
		return stored
	}

	// A refused sign-in proves nothing about the router, so nothing is remembered.
	accept = false
	SignIn(ts.URL, "u", "p", file)
	if load().SHA256 != "" {
		t.Fatal("remembered after a refused sign-in")
	}
	accept = true
	if _, err := SignIn(ts.URL, "u", "p", file); err != nil || load().SHA256 == "" {
		t.Fatal("not remembered", err)
	}
	if _, err := SignIn(ts.URL, "u", "p", file); err != nil {
		t.Fatal("same certificate refused", err)
	}

	// Another certificate: refused before any request reaches the other end.
	if err := store.Save(file, savedCertificate{Router: ts.URL, SHA256: "something else"}); err != nil {
		t.Fatal(err)
	}
	before := requests
	if _, err := SignIn(ts.URL, "u", "p", file); !errors.Is(err, ErrCertificateChanged) || requests != before {
		t.Fatal(err, requests-before)
	}
}
