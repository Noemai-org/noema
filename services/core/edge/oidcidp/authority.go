package oidcidp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

// Config is everything an Authority needs. Nothing has a default (AGENT-16): the bound on how long an answer may be reused, the bound on one question and every other value are the enterprise's settings,
// given by the composition from its environment.
type Config struct {
	Issuer        string        // the one issuer, compared for exact equality
	Audience      string        // the one audience, compared for exact equality
	Alg           string        // ES256 or RS256, the one the provider is configured with (A2022)
	Tenants       []string      // the tenants this deployment serves
	MaxLifetime   time.Duration // the longest a token may live (exp - iat): positive and at most session.CeilingLifetime
	Skew          time.Duration // the leeway on iat and exp: zero or more and below MaxLifetime
	Clock         clock.Clock   // the only source of time (INV-21)
	Mapping       Mapping       // the provider's claims to a tenant and a role
	Directory     Directory     // whether a person is active at the provider
	MaxAnswerAge  time.Duration // the longest a positive answer of the directory is reused; 0 asks every time; negative is not a bound. No default
	AnswerTimeout time.Duration // the longest one question to the directory may take; positive
}

// Authority is the adapter. It is safe for concurrent use. The nil Authority refuses everything.
type Authority struct {
	cfg     Config
	tenants map[string]bool

	mu       sync.RWMutex
	ks       *keySet
	answered map[string]time.Time // by "tenant/subject": when a positive answer was asked for; only positive answers are kept
}

var _ session.Authenticator = (*Authority)(nil)

// New builds the adapter. A missing or unusable setting is ErrConfig and no adapter. It holds no keys until LoadKeys gives it some.
func New(c Config) (*Authority, error) {
	switch {
	case c.Issuer == "", c.Audience == "":
		return nil, config("an issuer and an audience are required")
	case c.Alg != "ES256" && c.Alg != "RS256":
		return nil, config("the algorithm is ES256 or RS256")
	case len(c.Tenants) == 0:
		return nil, config("the tenants the deployment serves are required")
	case c.MaxLifetime <= 0 || c.MaxLifetime > session.CeilingLifetime:
		return nil, config("the maximum lifetime is positive and at most 15 minutes")
	case c.Skew < 0 || c.Skew >= c.MaxLifetime:
		return nil, config("the skew is zero or more and below the maximum lifetime")
	case absent(c.Clock):
		return nil, config("a clock is required")
	case absent(c.Mapping), absent(c.Directory):
		return nil, config("a mapping and a directory are required")
	case c.MaxAnswerAge < 0:
		return nil, config("the bound on reusing an answer is zero or more")
	case c.AnswerTimeout <= 0:
		return nil, config("the bound on one question is positive")
	}
	if v, ok := c.Mapping.(interface{ validate() error }); ok {
		if err := v.validate(); err != nil {
			return nil, err
		}
	}
	a := &Authority{cfg: c, tenants: make(map[string]bool, len(c.Tenants)), answered: map[string]time.Time{}}
	for _, t := range c.Tenants {
		if t == "" {
			return nil, config("a tenant is empty")
		}
		a.tenants[t] = true
	}
	return a, nil
}

// LoadKeys replaces the provider's key set with the one the document holds. It is called outside the request path (at start and when the provider rotates). A document that is wrong in any way is refused whole
// and the last good set stays; the adapter that never had one refuses every token.
func (a *Authority) LoadKeys(doc []byte) error {
	if a == nil {
		return config("no adapter")
	}
	ks, err := parseKeys(doc, a.cfg.Alg)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.ks = ks
	a.mu.Unlock()
	return nil
}

// Ready says whether the adapter holds a key set.
func (a *Authority) Ready() bool { return a != nil && a.keys() != nil }

func (a *Authority) keys() *keySet {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ks
}

// Authenticate implements session.Authenticator. It does no I/O: a request that is already over is refused, and nothing in the credential or the context names the caller but the verified token.
func (a *Authority) Authenticate(ctx context.Context, credential string) (p session.Principal, err error) {
	defer func() {
		if recover() != nil { // a Mapping that panics refuses the credential (INV-16)
			p, err = session.Principal{}, invalid("verifier failed")
		}
	}()
	if a == nil {
		return session.Principal{}, invalid("no adapter")
	}
	if ctx == nil || ctx.Err() != nil {
		return session.Principal{}, invalid("request ended")
	}
	claims, kid, err := a.verify(credential)
	if err != nil {
		return session.Principal{}, err
	}
	p, err = a.principal(claims, kid)
	if err != nil {
		return session.Principal{}, err
	}
	return p, nil
}

// InForce implements standing.Authority: whether the person is in force at the provider now. A person of a tenant the deployment does not serve, and an identifier that is not one the Record can carry, is not in
// force and is not asked about. A positive answer is reused for at most MaxAnswerAge. An error means the provider could not tell, which is never "in force".
func (a *Authority) InForce(ctx context.Context, tenantID, principalID string) (in bool, err error) {
	defer func() {
		if recover() != nil { // a Directory that panics shows no one in force
			in, err = false, fmt.Errorf("%w: the directory failed", ErrUnavailable)
		}
	}()
	if a == nil {
		return false, fmt.Errorf("%w: no adapter", ErrUnavailable)
	}
	if ctx == nil || ctx.Err() != nil {
		return false, fmt.Errorf("%w: the request ended", ErrUnavailable)
	}
	if !a.tenants[tenantID] || !principalid.Valid(principalID) {
		return false, nil
	}
	key := tenantID + "/" + principalID
	asked := a.cfg.Clock.Now()
	if a.cfg.MaxAnswerAge > 0 && a.reusable(key, asked) {
		return true, nil
	}
	qctx, cancel := context.WithTimeout(ctx, a.cfg.AnswerTimeout)
	defer cancel()
	active, err := a.cfg.Directory.Active(qctx, tenantID, principalID)
	if err != nil {
		if !errors.Is(err, ErrUnavailable) {
			err = fmt.Errorf("%w: %v", ErrUnavailable, errKind(err))
		}
		a.forget(key)
		return false, err
	}
	a.remember(key, active, asked)
	return active, nil
}

// reusable says whether a positive answer for key is young enough: asked no more than MaxAnswerAge ago and not in the future of the clock (a clock that moved backwards makes an answer stale, never young).
func (a *Authority) reusable(key string, now time.Time) bool {
	a.mu.RLock()
	at, ok := a.answered[key]
	a.mu.RUnlock()
	return ok && !now.Before(at) && now.Sub(at) <= a.cfg.MaxAnswerAge
}

// remember keeps a positive answer (and forgets a negative one: "not in force" is never reused) and drops every answer that is already past the bound, so what is held is what may still be used.
func (a *Authority) remember(key string, active bool, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, at := range a.answered {
		if now.Before(at) || now.Sub(at) > a.cfg.MaxAnswerAge {
			delete(a.answered, k)
		}
	}
	if active && a.cfg.MaxAnswerAge > 0 {
		a.answered[key] = now
		return
	}
	delete(a.answered, key)
}

func (a *Authority) forget(key string) {
	a.mu.Lock()
	delete(a.answered, key)
	a.mu.Unlock()
}
