// Package session is the console's server-side session, held in process memory (UI-08 slice 1; REQ-UI-003, REQ-SEC-001; INV-12, INV-21; A1905, A2021, A2028; design note 5.2).
//
// A session is created only from a verified sign-in. The cookie value is 256 random bits; the store keeps the SHA-256 of it, never the value, so a dump of the process holds nothing a browser
// could send. The absolute and the idle lengths, the bound on sessions and the bound per person are the enterprise's values and have no default (A2028). The idle end slides, the absolute end
// does not. A clock that moves back past a session's last use ends it (the safer reading, INV-21). At the bound the oldest idle session ends; a person over their share loses their oldest.
//
// The honest limit is the design note's: a restart ends every session and the person signs in again. There is one console process per tenant (A2028) and no second store (INV-30).
//
// For the writes of slice 2: Fresh answers from the login time the identity provider SIGNED (the ID token's auth_time), never from the age of the session or from the last use, so a session
// that is kept busy never becomes a fresh sign-in (A1905: raising a mode or releasing the kill switch needs a fresh login). Slice 2 keeps its pending actions on the session by its hash key.
//
// May import: console/access, platform/clock and the standard library.
//
// Must never: store a cookie value; keep a session past its absolute end; treat use as a fresh sign-in; read the wall clock (platform/clock only).
package session

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Config is every bound of the store. All are required.
type Config struct {
	Clock           clock.Clock
	Absolute, Idle  time.Duration
	Max             int // sessions held at once
	MaxPerPrincipal int // sessions one person holds at once
}

// Identity is what the sign-in verified about the person. Subject is the identity provider's `sub`; it stays in memory, is never sent to the page and is never logged.
type Identity struct {
	Subject  string
	Role     access.Role
	AuthTime time.Time // the login time the provider signed
	// Permissions are the enterprise's groups mapped to permissions at sign-in (access.Map.Permissions): what the role may start is only what these allow (A2022). None when no group maps to any.
	Permissions []string
}

// Session is a copy of one session. It holds no cookie value.
type Session struct {
	Identity
	CSRF      string
	CreatedAt time.Time
	LastSeen  time.Time
	EndsAt    time.Time // the absolute end
}

type entry struct {
	Session
	key [sha256.Size]byte
}

// Store holds the sessions.
type Store struct {
	cfg Config
	mu  sync.Mutex
	m   map[[sha256.Size]byte]*entry
}

// New refuses a configuration with a value missing or out of relation.
func New(c Config) (*Store, error) {
	if c.Clock == nil || c.Absolute <= 0 || c.Idle <= 0 || c.Max <= 0 || c.MaxPerPrincipal <= 0 {
		return nil, errors.New("session: a clock, an absolute length, an idle length, a bound and a bound per person are all required")
	}
	if c.Idle > c.Absolute || c.MaxPerPrincipal > c.Max {
		return nil, errors.New("session: the idle length is at most the absolute length and a person's share at most the bound")
	}
	return &Store{cfg: c, m: map[[sha256.Size]byte]*entry{}}, nil
}

func random() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashOf(token string) [sha256.Size]byte { return sha256.Sum256([]byte(token)) }

// Create makes a session for a verified identity and returns the cookie value (the only copy) and the session.
func (s *Store) Create(id Identity) (string, Session, error) {
	if id.Subject == "" || id.AuthTime.IsZero() {
		return "", Session{}, errors.New("session: a subject and a login time are required")
	}
	switch id.Role {
	case access.Ops, access.Approver, access.Audit:
	default:
		return "", Session{}, errors.New("session: a role of the console is required")
	}
	token, err := random()
	if err != nil {
		return "", Session{}, errors.New("session: no randomness")
	}
	csrf, err := random()
	if err != nil {
		return "", Session{}, errors.New("session: no randomness")
	}
	now := s.cfg.Clock.Now()
	e := &entry{Session: Session{Identity: id, CSRF: csrf, CreatedAt: now, LastSeen: now, EndsAt: now.Add(s.cfg.Absolute)}, key: hashOf(token)}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(now)
	for s.countLocked(id.Subject) >= s.cfg.MaxPerPrincipal {
		s.dropOldestLocked(id.Subject)
	}
	for len(s.m) >= s.cfg.Max {
		s.dropOldestLocked("")
	}
	s.m[e.key] = e
	return token, e.Session, nil
}

// alive says whether the entry is still a session at now. A clock behind the session's own times is not trusted.
func (s *Store) alive(e *entry, now time.Time) bool {
	if now.Before(e.CreatedAt) || now.Before(e.LastSeen) {
		return false
	}
	return now.Before(e.EndsAt) && now.Sub(e.LastSeen) < s.cfg.Idle
}

func (s *Store) sweepLocked(now time.Time) {
	for k, e := range s.m {
		if !s.alive(e, now) {
			delete(s.m, k)
		}
	}
}

func (s *Store) countLocked(subject string) int {
	n := 0
	for _, e := range s.m {
		if subtle.ConstantTimeCompare([]byte(e.Subject), []byte(subject)) == 1 {
			n++
		}
	}
	return n
}

// dropOldestLocked ends the session least recently used, of one person or (subject "") of anyone.
func (s *Store) dropOldestLocked(subject string) {
	var oldest *entry
	for _, e := range s.m {
		if subject != "" && e.Subject != subject {
			continue
		}
		if oldest == nil || e.LastSeen.Before(oldest.LastSeen) || (e.LastSeen.Equal(oldest.LastSeen) && e.CreatedAt.Before(oldest.CreatedAt)) {
			oldest = e
		}
	}
	if oldest != nil {
		delete(s.m, oldest.key)
	}
}

// Lookup returns a copy of the session of a cookie value and records its use. An unknown, ended, idle or clock-jumped session is no.
func (s *Store) Lookup(token string) (Session, bool) {
	if len(token) != 43 {
		return Session{}, false
	}
	k := hashOf(token)
	now := s.cfg.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[k]
	if !ok {
		return Session{}, false
	}
	if !s.alive(e, now) {
		delete(s.m, k)
		return Session{}, false
	}
	e.LastSeen = now
	return e.Session, true
}

// Peek is Lookup without recording a use: a background poll of an open page is liveness, not a person using the console, so it does not slide the idle end.
func (s *Store) Peek(token string) (Session, bool) {
	if len(token) != 43 {
		return Session{}, false
	}
	k := hashOf(token)
	now := s.cfg.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[k]
	if !ok {
		return Session{}, false
	}
	if !s.alive(e, now) {
		delete(s.m, k)
		return Session{}, false
	}
	return e.Session, true
}

// End ends a session. Ending an unknown or ended session is harmless.
func (s *Store) End(token string) {
	k := hashOf(token)
	s.mu.Lock()
	delete(s.m, k)
	s.mu.Unlock()
}

// Fresh says whether the person's signed login time is at most maxAge before now and not in the future. It does not touch the session's use. An unknown session or a zero age is no.
func (s *Store) Fresh(token string, maxAge time.Duration) bool {
	if maxAge <= 0 {
		return false
	}
	k := hashOf(token)
	now := s.cfg.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[k]
	if !ok || !s.alive(e, now) {
		return false
	}
	age := now.Sub(e.AuthTime)
	return age >= 0 && age <= maxAge
}

// Len is the number of sessions held, ended ones swept.
func (s *Store) Len() int {
	now := s.cfg.Clock.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(now)
	return len(s.m)
}

// HeldKeys is what the store holds in place of cookie values: for a test that proves a value is not among them.
func (s *Store) HeldKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.m))
	for k := range s.m {
		out = append(out, base64.RawURLEncoding.EncodeToString(k[:]))
	}
	sort.Strings(out)
	return out
}
