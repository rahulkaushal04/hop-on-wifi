package web

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"regexp"
	"sync"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/store"
)

// After maxWrongPINs wrong guesses, nobody can sign in by PIN for lockoutDuration.
const (
	maxWrongPINs    = 5
	lockoutDuration = 15 * time.Minute
)

var pinPattern = regexp.MustCompile(`^\d{6}$`)

// storedPIN is the file on disk. The PIN itself is never stored.
type storedPIN struct{ Salt, Hash []byte }

// pinGate guards phone access: one PIN, a shared lock-out and in-memory sessions.
type pinGate struct {
	mu          sync.Mutex
	file        string
	now         func() time.Time
	stored      storedPIN
	wrongTries  int
	lockedUntil time.Time
	sessions    map[string]bool
}

// newPINGate loads the saved PIN, if there is one.
func newPINGate(file string) (*pinGate, error) {
	g := &pinGate{file: file, now: time.Now, sessions: map[string]bool{}}
	return g, store.Load(file, &g.stored)
}

// hashPIN is deliberately slow, so a stolen file is costly to guess.
func hashPIN(pin string, salt []byte) []byte {
	hash, err := pbkdf2.Key(sha256.New, pin, salt, 600_000, 32)
	if err != nil {
		panic(err)
	}
	return hash
}

// hasPIN reports whether a PIN has been set.
func (g *pinGate) hasPIN() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.stored.Hash) > 0
}

// setPIN stores a new PIN, signs every phone out and lifts any lock.
func (g *pinGate) setPIN(pin string) error {
	if !pinPattern.MatchString(pin) {
		return errors.New("A PIN is exactly 6 digits.")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	salt := []byte(rand.Text())
	updated := storedPIN{Salt: salt, Hash: hashPIN(pin, salt)}
	if err := store.Save(g.file, updated); err != nil {
		return err
	}
	g.stored, g.wrongTries, g.lockedUntil = updated, 0, time.Time{}
	clear(g.sessions)
	return nil
}

// signIn checks the PIN and returns a session token.
func (g *pinGate) signIn(pin string) (string, error) {
	g.mu.Lock() // held while hashing, so guesses cannot run in parallel
	defer g.mu.Unlock()
	if g.now().Before(g.lockedUntil) {
		return "", errors.New("Too many wrong PINs. Try again in 15 minutes, or set a new PIN on the computer.")
	}
	if len(g.stored.Hash) == 0 || subtle.ConstantTimeCompare(hashPIN(pin, g.stored.Salt), g.stored.Hash) != 1 {
		if g.wrongTries++; g.wrongTries >= maxWrongPINs {
			g.wrongTries, g.lockedUntil = 0, g.now().Add(lockoutDuration)
		}
		return "", errors.New("That PIN is not right.")
	}
	g.wrongTries = 0
	token := rand.Text()
	g.sessions[token] = true
	return token, nil
}

// hasSession reports whether token belongs to a signed-in phone.
func (g *pinGate) hasSession(token string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sessions[token]
}

// endSession signs one phone out.
func (g *pinGate) endSession(token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.sessions, token)
}
