package main

import (
	"net"
	"net/http"
	"testing"
)

func TestPhoneListenerFollowsTheAddress(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()

	// The two loopback addresses stand in for an old and a new home-network address.
	ip := "127.0.0.1"
	phones := &phoneAccess{port: port, findIP: func() string { return ip },
		handler: func() http.Handler { return http.NotFoundHandler() }}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	answers := func(address string) bool {
		res, err := client.Get("http://" + address)
		if err == nil {
			res.Body.Close()
		}
		return err == nil
	}
	move := func(to string) {
		t.Helper()
		ip = to
		if changed, err := phones.Refresh(); !changed || err != nil {
			t.Fatal(to, changed, err)
		}
	}

	move("127.0.0.1")
	first := phones.Address()
	if answers(first) {
		t.Fatal("listening before phone access was switched on")
	}
	if err := phones.Open(); err != nil || !answers(first) {
		t.Fatal("not listening", err)
	}
	move("::1")
	if second := phones.Address(); answers(first) || !answers(second) {
		t.Fatal("did not move", second)
	}
	move("") // off the network
	if phones.Address() != "" || answers(first) {
		t.Fatal("still listening")
	}
	move("127.0.0.1")
	if !answers(first) {
		t.Fatal("did not come back")
	}
}
