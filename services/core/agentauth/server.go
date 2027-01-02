package agentauth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"slices"
	"sync"
	"time"
)

var (
	// ErrRefused is the one answer for every failed open, redemption and agreement: it never says which check failed.
	ErrRefused = errors.New("agentauth: refused")
	// ErrAgentNotApproved is the vetting port's refusal: the publisher, deployment, key or the enterprise's list does not allow this agent.
	ErrAgentNotApproved = errors.New("agentauth: the agent is not approved")
	// ErrNotConfigured means a lifetime is unset. There is no default (AGENT-16).
	ErrNotConfigured = errors.New("agentauth: a lifetime is not configured")
)

// Config holds the lifetimes and the bound on what the server holds. They are Founder values; zero refuses. MaxHeld limits the pushed requests, and separately the codes, held at once: expired ones
// are swept first, and a server still full refuses (fails closed), so a flood cannot grow it without limit.
type Config struct {
	RequestLifetime time.Duration
	CodeLifetime    time.Duration
	MaxHeld         int
}

// Vetting is the caller's check that the enterprise accepts this agent: publisher status, deployment, key validity and revocation, and the allow or block list.
// It runs at the pushed request, before the person sees any sign-in or consent page.
type Vetting struct {
	Allow func(Client) error
}

// PushedRequest is what the agent pushes before the browser opens. KeyThumbprint is the agent's key the token will be bound to (OD-P-412: required).
type PushedRequest struct {
	RedirectURI         string
	Scopes              []string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	KeyThumbprint       string
}

// Pending is a pushed request the browser has opened.
type Pending struct {
	ref           string
	ClientID      string
	RedirectURI   string
	Scopes        []string
	State         string
	KeyThumbprint string
	challenge     string
	expires       time.Time
}

// Redemption is what the agent presents at the token endpoint.
type Redemption struct {
	ClientID      string
	RedirectURI   string
	Verifier      string
	KeyThumbprint string
}

// Grant is what a successful redemption yields. It authorises nothing consequential: every action still goes through Trust, Execution, the Record and the person's own
// confirmation page (design v3.4 8.3B).
type Grant struct {
	Person        string
	ClientID      string
	KeyThumbprint string
	Scopes        []string
}

type codeRec struct {
	client, redirect, challenge, jkt, person string
	scopes                                   []string
	expires                                  time.Time
}

// Server holds pushed requests and codes in memory. It is the rules' reference; a store-backed one keeps the same behaviour behind the same methods.
type Server struct {
	mu    sync.Mutex
	cfg   Config
	vet   Vetting
	reqs  map[string]Pending
	codes map[string]codeRec
}

// NewServer returns a server with the given lifetimes and vetting port.
func NewServer(cfg Config, v Vetting) *Server {
	return &Server{cfg: cfg, vet: v, reqs: map[string]Pending{}, codes: map[string]codeRec{}}
}

// sweep drops every expired request and code. The caller holds the lock.
func (s *Server) sweep(now time.Time) {
	for k, p := range s.reqs {
		if !now.Before(p.expires) {
			delete(s.reqs, k)
		}
	}
	for k, c := range s.codes {
		if !now.Before(c.expires) {
			delete(s.codes, k)
		}
	}
}

// Held is the number of pushed requests and of codes the server holds now.
func (s *Server) Held() (requests, codes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reqs), len(s.codes)
}

func token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("agentauth: the system's random source failed")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Push takes a pushed authorization request from an authenticated agent. The agent is vetted here, so a blocked or unreviewed publisher never reaches a sign-in page.
func (s *Server) Push(c Client, r PushedRequest, now time.Time) (string, error) {
	if s.cfg.RequestLifetime <= 0 || s.cfg.CodeLifetime <= 0 || s.cfg.MaxHeld <= 0 {
		return "", ErrNotConfigured
	}
	if s.vet.Allow == nil {
		return "", ErrAgentNotApproved
	}
	if err := s.vet.Allow(c); err != nil {
		return "", err
	}
	raw, err := base64.RawURLEncoding.DecodeString(r.CodeChallenge)
	if r.CodeChallengeMethod != "S256" || err != nil || len(raw) != sha256.Size || r.State == "" || len(r.Scopes) == 0 || r.KeyThumbprint == "" || !slices.Contains(c.RedirectURIs, r.RedirectURI) {
		return "", ErrRefused
	}
	ref := token()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep(now)
	if len(s.reqs) >= s.cfg.MaxHeld {
		return "", ErrRefused
	}
	s.reqs[ref] = Pending{ref: ref, ClientID: c.ID, RedirectURI: r.RedirectURI, Scopes: slices.Clone(r.Scopes), State: r.State, KeyThumbprint: r.KeyThumbprint, challenge: r.CodeChallenge, expires: now.Add(s.cfg.RequestLifetime)}
	return "urn:ietf:params:oauth:request_uri:" + ref, nil
}

// Open reads a pushed request for the browser's page. Only the agent that pushed it may open it, and an expired one is gone.
func (s *Server) Open(requestURI, clientID string, now time.Time) (Pending, error) {
	ref, ok := trimURI(requestURI)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, found := s.reqs[ref]
	if !ok || !found || p.ClientID != clientID || !now.Before(p.expires) {
		return Pending{}, ErrRefused
	}
	return p, nil
}

func trimURI(u string) (string, bool) {
	const prefix = "urn:ietf:params:oauth:request_uri:"
	if len(u) <= len(prefix) || u[:len(prefix)] != prefix {
		return "", false
	}
	return u[len(prefix):], true
}

// IssueCode issues the one-time code for a person the caller has already proved and who has consented. The pushed request is used up.
func (s *Server) IssueCode(p Pending, person string, now time.Time) (string, error) {
	if person == "" {
		return "", ErrRefused
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, found := s.reqs[p.ref]
	if !found || !now.Before(cur.expires) {
		return "", ErrRefused
	}
	s.sweep(now)
	if len(s.codes) >= s.cfg.MaxHeld {
		return "", ErrRefused
	}
	delete(s.reqs, p.ref)
	code := token()
	s.codes[code] = codeRec{client: cur.ClientID, redirect: cur.RedirectURI, challenge: cur.challenge, jkt: cur.KeyThumbprint, person: person, scopes: slices.Clone(cur.Scopes), expires: now.Add(s.cfg.CodeLifetime)}
	return code, nil
}

// Redeem exchanges a code for a grant. Any attempt uses the code up, right or wrong: a code someone else presented is compromised. Every refusal is the same answer.
func (s *Server) Redeem(code string, r Redemption, now time.Time) (Grant, error) {
	s.mu.Lock()
	rec, found := s.codes[code]
	delete(s.codes, code)
	s.mu.Unlock()
	if !found || !now.Before(rec.expires) || rec.client != r.ClientID || rec.redirect != r.RedirectURI || r.KeyThumbprint == "" || rec.jkt != r.KeyThumbprint {
		return Grant{}, ErrRefused
	}
	if len(r.Verifier) < 43 || len(r.Verifier) > 128 {
		return Grant{}, ErrRefused
	}
	h := sha256.Sum256([]byte(r.Verifier))
	if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(h[:])), []byte(rec.challenge)) != 1 {
		return Grant{}, ErrRefused
	}
	return Grant{Person: rec.person, ClientID: rec.client, KeyThumbprint: rec.jkt, Scopes: rec.scopes}, nil
}
