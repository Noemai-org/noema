// Package actions holds what the console needs to start a write that is bound to one exact action and one use (UI-08 slice 3; REQ-SEC-001, REQ-TRU-010; INV-12, INV-16, INV-21; A1905, A2021): the hash
// the person's token must carry, and the pending actions between the page's request and the identity provider's answer.
//
// The hash is the one the control plane's verifier computes for the same tenant and handoff (trust/operator.OpenActionHash): the SHA-256 of the RFC 8785 text of the action, the reference and the tenant.
// The console computes it itself because it may not link the verifier; a test that may import both holds the two equal. The only strings that enter it are a tenant ID and a handoff reference, each
// checked against its pattern first, and neither pattern holds a character that RFC 8785 would escape, so the text below IS the canonical text.
//
// A pending action is kept in memory (a restart ends it, as it ends a session), is spent by the first call to Take whatever follows, is bound to the session that began it, and ends at its length. A
// session holds one at a time. The store is bounded by a setting the enterprise gives; no number is written here.
//
// May import: platform/clock and the standard library.
//
// Must never: sign; mint or hold a token; read the wall clock; keep an action after Take; say which of state, session or length was wrong.
package actions

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// KindHandoffOpen is the one kind of action this release starts (console-common.v1 ActionKind).
const KindHandoffOpen = "handoff.open"

var (
	tenantRe = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	refRe    = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)
	stateRe  = regexp.MustCompile(`\A[A-Za-z0-9_-]{1,128}\z`)
)

// OpenHash is the hash a token must carry to open one handoff of one tenant.
func OpenHash(tenantID, handoffRef string) (string, error) {
	if !tenantRe.MatchString(tenantID) || !refRe.MatchString(handoffRef) {
		return "", errors.New("actions: the tenant or the handoff is not of its form")
	}
	text := `{"action":"` + KindHandoffOpen + `","handoff_ref":"` + handoffRef + `","tenant_id":"` + tenantID + `"}`
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// Pending is an action the person started and has not yet finished. Session is the key of the session that began it.
type Pending struct {
	Session    string
	Kind       string
	HandoffRef string
}

type held struct {
	Pending
	created time.Time
}

// Config is every bound of the store. All are required.
type Config struct {
	Clock clock.Clock
	TTL   time.Duration
	Max   int
}

// Store holds the pending actions, by state.
type Store struct {
	cfg Config
	mu  sync.Mutex
	m   map[string]held
}

// New refuses a configuration with a value missing.
func New(c Config) (*Store, error) {
	if c.Clock == nil || c.TTL <= 0 || c.Max <= 0 {
		return nil, errors.New("actions: a clock, a length and a bound are required")
	}
	return &Store{cfg: c, m: map[string]held{}}, nil
}

// Add keeps an action under its state. The session's earlier pending action, if any, ends. At the bound the oldest ends.
func (s *Store) Add(state string, p Pending) error {
	if !stateRe.MatchString(state) || p.Session == "" || p.Kind != KindHandoffOpen || !refRe.MatchString(p.HandoffRef) {
		return errors.New("actions: the action cannot be kept")
	}
	now := s.cfg.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, h := range s.m {
		if h.Session == p.Session || s.endedLocked(h, now) {
			delete(s.m, k)
		}
	}
	for len(s.m) >= s.cfg.Max {
		var oldest string
		var at time.Time
		for k, h := range s.m {
			if oldest == "" || h.created.Before(at) {
				oldest, at = k, h.created
			}
		}
		delete(s.m, oldest)
	}
	s.m[state] = held{Pending: p, created: now}
	return nil
}

func (s *Store) endedLocked(h held, now time.Time) bool {
	return now.Before(h.created) || now.Sub(h.created) > s.cfg.TTL
}

// Take spends the action of a state. It gives it once: a state that was never given, was taken, ended, or began after the clock now reads, gives nothing.
func (s *Store) Take(state string) (Pending, bool) {
	now := s.cfg.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.m[state]
	delete(s.m, state)
	if !ok || s.endedLocked(h, now) {
		return Pending{}, false
	}
	return h.Pending, true
}

// Len is how many are held.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}
