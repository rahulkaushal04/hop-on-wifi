package router

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/store"
)

// Router certificates are self-signed, so they cannot be checked against an authority.
// Instead Hop-on remembers the one it first signed in to, and refuses any other, so that
// another device posing as the router never gets the password.

// ErrCertificateChanged means the router is not showing the remembered certificate.
var ErrCertificateChanged = errors.New("The router's security certificate has changed, so nothing was sent to it")

// savedCertificate is the file on disk.
type savedCertificate struct {
	Router string // the address it belongs to
	SHA256 string
}

// pinCertificate makes the client refuse any certificate but the one remembered in file.
// With nothing remembered, it holds the client to the first certificate it sees.
// file "" or an http address means there is nothing to check.
func (c *routerClient) pinCertificate(file string) error {
	if file == "" {
		return nil
	}
	var saved savedCertificate
	if err := store.Load(file, &saved); err != nil {
		return err
	}
	if saved.Router == c.base {
		c.fingerprint, c.remembered = saved.SHA256, true
	} else if saved.Router != "" {
		log.Printf("the router address changed from %s to %s, so its certificate is learnt again", saved.Router, c.base)
	}
	c.certificateFile = file
	return nil
}

// AtHome reports whether the router at base is the remembered one, so that Hop-on does not
// serve phones after this computer has moved to a network that merely uses the same addresses.
// With nothing remembered there is nothing to check.
func AtHome(base, certificateFile string) bool {
	c := newRouterClient(base)
	if err := c.pinCertificate(certificateFile); err != nil {
		return false
	}
	u, err := url.Parse(c.base)
	if !c.remembered || err != nil || u.Scheme != "https" {
		return true
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	// Only the handshake: nothing is asked of the router.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp",
		net.JoinHostPort(u.Hostname(), port), c.http.Transport.(lenientTransport).tls)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// verifyCertificate runs during every TLS handshake, before anything is sent.
func (c *routerClient) verifyCertificate(state tls.ConnectionState) error {
	sum := sha256.Sum256(state.PeerCertificates[0].Raw)
	seen := hex.EncodeToString(sum[:])
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fingerprint == "" {
		c.fingerprint = seen
	}
	if seen == c.fingerprint {
		return nil
	}
	if c.certificateFile == "" {
		return ErrCertificateChanged
	}
	return fmt.Errorf("%w. If you reset or updated the router, delete %s and try again", ErrCertificateChanged, c.certificateFile)
}

// rememberCertificate saves the certificate after the first successful sign-in.
func (c *routerClient) rememberCertificate() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.certificateFile == "" || c.remembered || c.fingerprint == "" {
		return nil
	}
	c.remembered = true
	return store.Save(c.certificateFile, savedCertificate{Router: c.base, SHA256: c.fingerprint})
}
