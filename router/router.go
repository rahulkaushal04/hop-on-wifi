// Package router talks to home routers.
//
// To support a model, add a file that implements Router, define its Driver and list it
// in drivers. CONTRIBUTING.md walks through the steps.
package router

import (
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Network is one of the router's spare Wi-Fi networks.
type Network struct {
	On        bool
	SSID, Key string
}

// Router is a signed-in router. Implement it to support another model.
type Router interface {
	// SlotCount is how many spare networks can be used; they are numbered from 1.
	SlotCount() int
	// FiveGHz reports whether a spare network is on the 5 GHz band. 2.4 GHz slots come first.
	FiveGHz(slot int) bool
	ReadNetwork(slot int) (Network, error)
	// WriteNetwork turns a spare network on or off. minutes 0 means no time limit. A router's own
	// timer is only a backup, so it may run longer than asked, or not at all.
	WriteNetwork(slot int, n Network, minutes int) error
}

// Driver supports one router model.
type Driver struct {
	Model     string
	loginPath string
	// matchesLoginPage recognises the model from its sign-in page, before anything is sent.
	matchesLoginPage func(loginPage string) bool
	// signIn logs in and returns a Router, or ErrSession if the router refuses.
	signIn func(c *routerClient, loginPage, user, password string) (Router, error)
}

// drivers is every supported model.
var drivers = []Driver{airtelAOT5221ZY, jioJCOW414}

// ErrSession means the router no longer accepts the session.
var ErrSession = errors.New("Router sign-in failed, or another admin session is open. The router locks after 3 wrong tries.")

// errUnreachable means no answer at all, so nothing is known about the password.
var errUnreachable = errors.New("Could not talk to the router. Check that this computer is on your home network.")

// routerClient is an HTTP session with a router: an address and its cookies.
type routerClient struct {
	base string
	http *http.Client

	certificateFile string     // where the certificate is remembered; see certificate.go
	mu              sync.Mutex // guards the two fields below
	fingerprint     string     // the only certificate this client accepts, once known
	remembered      bool       // fingerprint is already on disk
}

// newRouterClient accepts the self-signed certificates and old TLS that home routers use.
// pinCertificate narrows which certificate is accepted.
func newRouterClient(base string) *routerClient {
	cfg := &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10}
	for _, s := range append(tls.CipherSuites(), tls.InsecureCipherSuites()...) {
		cfg.CipherSuites = append(cfg.CipherSuites, s.ID)
	}
	jar, _ := cookiejar.New(nil)
	c := &routerClient{base: strings.TrimRight(base, "/"), http: &http.Client{
		Jar: jar, Timeout: 45 * time.Second, Transport: lenientTransport{cfg}}}
	cfg.VerifyConnection = c.verifyCertificate
	return c
}

// fetchPage GETs path, or POSTs form to it.
func (c *routerClient) fetchPage(path string, form url.Values) (string, error) {
	return c.fetchWithHeaders(path, form, nil)
}

func (c *routerClient) fetchWithHeaders(path string, form url.Values, headers http.Header) (string, error) {
	method := http.MethodGet
	var bodyReader io.Reader
	if form != nil {
		method = http.MethodPost
		bodyReader = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, c.base+path, bodyReader)
	if err != nil {
		return "", errUnreachable
	}
	if headers != nil {
		req.Header = headers.Clone()
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := c.http.Do(req)
	if errors.Is(err, ErrCertificateChanged) {
		return "", errors.Unwrap(err) // without the URL the HTTP client adds
	}
	if err != nil {
		log.Print("router: ", errors.Unwrap(err)) // the detail is for the terminal, not the screen
		return "", errUnreachable
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return string(body), err
}

// detectDriver reads the sign-in page and picks the matching driver.
func detectDriver(base, certificateFile string) (Driver, *routerClient, string, error) {
	c := newRouterClient(base)
	if err := c.pinCertificate(certificateFile); err != nil {
		return Driver{}, nil, "", err
	}
	var supported []string
	for _, d := range drivers {
		path := d.loginPath
		if path == "" {
			path = "/"
		}
		page, err := c.fetchPage(path, nil)
		if err != nil {
			return Driver{}, nil, "", err
		}
		if d.matchesLoginPage(page) {
			return d, c, page, nil
		}
		supported = append(supported, d.Model)
	}
	return Driver{}, nil, "", errors.New("This router is not supported yet. Supported: " + strings.Join(supported, ", ") + ".")
}

// Detect names the router model without signing in. certificateFile is where the
// router's certificate is remembered, or "" to skip that check.
func Detect(base, certificateFile string) (string, error) {
	d, _, _, err := detectDriver(base, certificateFile)
	return d.Model, err
}

// SignIn detects the model and signs in.
func SignIn(base, user, password, certificateFile string) (Router, error) {
	d, c, page, err := detectDriver(base, certificateFile)
	if err != nil {
		return nil, err
	}
	r, err := d.signIn(c, page, user, password)
	if err != nil {
		return nil, err
	}
	return r, c.rememberCertificate()
}

// Applying Wi-Fi changes can temporarily disconnect the host. Retry only
// readback, never the write, a refused login or a certificate mismatch.
var settleWait, settleStep = 45 * time.Second, 2 * time.Second

func readAfterChange[T any](read func() (T, error)) (T, error) {
	result, err := read()
	for end := time.Now().Add(settleWait); errors.Is(err, errUnreachable) && time.Now().Before(end); {
		time.Sleep(settleStep)
		result, err = read()
	}
	return result, err
}
