package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
)

// phoneAccess is the listener that phones connect to. It follows this computer's home
// address, which the home router may change at any time.
type phoneAccess struct {
	port    int
	findIP  func() string // this computer's home-network IP, or ""
	handler func() http.Handler

	mu      sync.Mutex
	wanted  bool         // phone access has been switched on
	address string       // "ip:port", or "" if there is no home network
	server  *http.Server // nil while not listening
}

// Address is where phones should connect, or "".
func (p *phoneAccess) Address() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.address
}

// Open switches phone access on. Calling it again does nothing.
func (p *phoneAccess) Open() error {
	p.mu.Lock()
	p.wanted = true
	p.mu.Unlock()
	_, err := p.Refresh()
	return err
}

// Refresh looks up the address again and moves the listener if it changed. It reports
// whether the address changed. A failed listen is tried again at the next call.
func (p *phoneAccess) Refresh() (changed bool, err error) {
	var address string
	if ip := p.findIP(); ip != "" {
		address = net.JoinHostPort(ip, strconv.Itoa(p.port))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if address != p.address {
		if p.server != nil {
			p.server.Close() // also ends the live-update streams on the old address
			p.server = nil
		}
		p.address, changed = address, true
	}
	if !p.wanted || p.server != nil || address == "" {
		return changed, nil
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return changed, err
	}
	p.server = newHTTPServer(p.handler())
	go func(server *http.Server) {
		if err := server.Serve(listener); err != http.ErrServerClosed {
			log.Print(err)
		}
	}(p.server)
	fmt.Println("Phones on your Wi-Fi can open http://" + address)
	return changed, nil
}
