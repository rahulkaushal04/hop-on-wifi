// Package web serves the screens (the files in static/) and their small JSON API.
//
//	GET  /api/state    what this caller may see
//	GET  /api/events   a stream that says when to read the state again
//	POST /api/<action> pin-login, pin-logout, refresh, create, extend, remove, qr,
//	                   and, on this computer only, detect, login, logout, pin
//
// Every reply to a POST, errors included, is the new state.
// The security rules are listed in CONTRIBUTING.md; keep them when changing this package.
package web

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/rahulkaushal04/hop-on-wifi/passes"
)

//go:embed static
var staticFiles embed.FS

// sessionCookie holds a phone's session token.
const sessionCookie = "hopon"

// sessionSeconds keeps a phone signed in while Hop-on runs; a restart still signs it out.
const sessionSeconds = 30 * 24 * 60 * 60

// Config is what a Server needs from the rest of the program.
type Config struct {
	Passes  *passes.Manager
	PINFile string // where the salted PIN hash is kept
	// Detect names the router model without signing in.
	Detect func() (string, error)
	// PhoneHost returns this computer's home-network address, "ip:port", or "" if there
	// is none. It can change while the program runs.
	PhoneHost func() string
	// OpenPhone starts listening on PhoneHost. It is safe to call more than once.
	OpenPhone func() error
}

// Server is the HTTP handler for the whole app.
type Server struct {
	Config
	pins  *pinGate
	files http.Handler
}

// New prepares the embedded screens and loads the saved PIN.
func New(c Config) (*Server, error) {
	g, err := newPINGate(c.PINFile)
	if err != nil {
		return nil, err
	}
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return nil, err
	}
	return &Server{Config: c, pins: g, files: http.FileServerFS(sub)}, nil
}

// HasPIN reports whether phone access has been switched on.
func (s *Server) HasPIN() bool { return s.pins.hasPIN() }

// apiRequest is the body of every POST; each action reads the fields it needs.
type apiRequest struct {
	User     string `json:"user"`
	Password string `json:"password"`
	PIN      string `json:"pin"`
	FiveGHz  bool   `json:"fiveGHz"`
	Name     string `json:"name"`
	Minutes  int    `json:"minutes"`
	Slot     int    `json:"slot"`
}

// apiResponse is the state, plus the result of the action just taken.
type apiResponse struct {
	Local  bool `json:"local"` // the request came from the computer running Hop-on
	Authed bool `json:"authed"`
	passes.Snapshot
	PINSet   bool   `json:"pinSet"`
	PhoneURL string `json:"phoneURL,omitempty"`
	Model    string `json:"model,omitempty"`
	Created  int    `json:"created,omitempty"`
	QR       string `json:"qr,omitempty"`
	Key      string `json:"key,omitempty"` // the pass password, sent with its QR code
	Error    string `json:"error,omitempty"`
}

// stateFor returns what this caller may see. A phone without a session gets almost no state.
func (s *Server) stateFor(local, authed bool) apiResponse {
	reply := apiResponse{Local: local, Authed: authed, PINSet: s.pins.hasPIN()}
	if authed {
		reply.Snapshot = s.Passes.Snapshot()
	}
	if phoneHost := s.PhoneHost(); local && phoneHost != "" {
		reply.PhoneURL = "http://" + phoneHost
	}
	return reply
}

// classifyCaller classifies a request. ok is false for any unexpected Host, which blocks DNS rebinding.
func (s *Server) classifyCaller(r *http.Request) (local, ok bool) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		return false, false
	}
	from, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false, false
	}
	if host == "127.0.0.1" || host == "localhost" {
		return true, net.ParseIP(from).IsLoopback()
	}
	phoneHost := s.PhoneHost()
	return false, phoneHost != "" && r.Host == phoneHost
}

// ServeHTTP checks who is asking, then routes the request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	local, ok := s.classifyCaller(r)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	header := w.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	token := ""
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		token = cookie.Value
	}
	authed := local || s.pins.hasSession(token)

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/state":
		s.writeJSON(w, http.StatusOK, s.stateFor(local, authed))
	case r.Method == http.MethodGet && r.URL.Path == "/api/events":
		s.streamEvents(w, r, local, token)
	case r.Method == http.MethodGet:
		s.files.ServeHTTP(w, r)
	case r.Method == http.MethodPost:
		// Another website cannot send this header without a CORS preflight, which is never granted.
		if r.Header.Get("X-Hop-On") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var body apiRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.handleAction(w, r.URL.Path, body, local, authed, token)
	default:
		http.NotFound(w, r)
	}
}

// streamEvents tells an open screen that something changed. It carries no data: the screen
// then reads /api/state, so what each caller may see is decided in one place.
func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request, local bool, token string) {
	// EventSource cannot send X-Hop-On, so other websites are turned away by where they come from.
	if from := r.Header.Get("Sec-Fetch-Site"); from != "" && from != "same-origin" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !local && !s.pins.hasSession(token) {
		http.Error(w, "signed out", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	stream := http.NewResponseController(w)
	heartbeat := time.NewTicker(25 * time.Second) // detects phones that disconnected silently
	defer heartbeat.Stop()
	changed, message := s.Passes.Changed(), "retry: 2000\n\n"
	for {
		if _, err := io.WriteString(w, message); err != nil || stream.Flush() != nil {
			return
		}
		// A phone that was signed out is told once, above, and then dropped.
		if !local && !s.pins.hasSession(token) {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
			changed, message = s.Passes.Changed(), "data: changed\n\n"
		case <-heartbeat.C:
			message = ": still here\n\n"
		}
	}
}

// writeJSON sends the reply to an API call.
func (s *Server) writeJSON(w http.ResponseWriter, code int, v apiResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

var errComputerOnly = errors.New("Do this on the computer running Hop-on.")

// handleAction performs one POSTed action and replies with the new state.
func (s *Server) handleAction(w http.ResponseWriter, path string, body apiRequest, local, authed bool, token string) {
	var err error
	var created int
	var model, qr, key string

	if path == "/api/pin-login" {
		var newToken string
		if newToken, err = s.pins.signIn(body.PIN); err == nil {
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: newToken, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: sessionSeconds})
			authed = true
		}
	} else if !authed {
		s.writeJSON(w, http.StatusUnauthorized, s.stateFor(local, false))
		return
	} else {
		switch path {
		case "/api/detect", "/api/login", "/api/logout", "/api/pin":
			if !local {
				err = errComputerOnly
				break
			}
			switch path {
			case "/api/detect":
				model, err = s.Detect()
			case "/api/login":
				err = s.Passes.SignIn(body.User, body.Password)
			case "/api/logout":
				s.Passes.SignOut()
			case "/api/pin":
				if s.PhoneHost() == "" {
					err = errors.New("This computer has no home-network address, so phones cannot reach it.")
				} else if err = s.pins.setPIN(body.PIN); err == nil {
					s.Passes.NotifyScreens() // phones just signed out should find out now
					err = s.OpenPhone()
				}
			}
		case "/api/pin-logout":
			s.pins.endSession(token)
			authed = local
		case "/api/refresh":
			if s.Passes.Snapshot().SignedIn {
				err = s.Passes.Sync()
			}
		case "/api/create":
			var p passes.Pass
			p, err = s.Passes.Create(body.Name, body.Minutes, body.FiveGHz)
			created = p.Slot
		case "/api/remove":
			err = s.Passes.Remove(body.Slot)
		case "/api/qr":
			var text string
			if body.Slot == 0 && local && s.PhoneHost() != "" {
				text = "http://" + s.PhoneHost() // the address to open on a phone
			} else if _, text, err = s.Passes.QRText(body.Slot); err == nil {
				key = s.Passes.Key(body.Slot)
			}
			if err == nil {
				var png []byte
				if png, err = qrcode.Encode(text, qrcode.Medium, 640); err == nil {
					qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
				}
			}
		case "/api/extend":
			err = s.Passes.Extend(body.Slot, body.Minutes)
		default:
			err = errors.New("Unknown action " + strconv.Quote(path))
		}
	}

	reply := s.stateFor(local, authed)
	reply.Created, reply.Model, reply.QR, reply.Key = created, model, qr, key
	code := http.StatusOK
	if err != nil {
		reply.Error, code = err.Error(), http.StatusBadGateway
	}
	s.writeJSON(w, code, reply)
}
