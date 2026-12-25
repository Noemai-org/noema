package session

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

// The two reasons a verified token is refused for its principal's identifier (A2135; the Record's SECURITY_EVENT PRINCIPAL_REFUSED, record-event.v4 minor 4.16). A colon is the actor separator: no actor
// can carry it and no suspension can name it, so such a principal cannot sign in or act at all. PrincipalRefusalForm is any other identifier the Record cannot carry.
const (
	PrincipalRefusalColon = "PRINCIPAL_ID_COLON"
	PrincipalRefusalForm  = "PRINCIPAL_ID_FORM"
)

// PrincipalRefusal is what the Record needs of a refusal: the tenant (from a token whose signature verified), the reason, a digest of the identifier and never the identifier, the reference of the session
// that was refused, when that session ends, and the correlation of the request that asked (empty when the caller gave none).
type PrincipalRefusal struct {
	TenantID      string
	AuthnRef      string
	Reason        string
	IDDigest      string
	CorrelationID string
	Expires       time.Time
}

// PrincipalFormError is the refusal of a token that verified but names a principal that cannot exist: errors.Is(err, ErrInvalid), so the client sees the one 401 of every refusal, and errors.As finds
// the facts for the Record. It holds no identifier and no token.
type PrincipalFormError struct{ PrincipalRefusal }

func (*PrincipalFormError) Error() string        { return "session: invalid token: principal" }
func (*PrincipalFormError) Is(target error) bool { return target == ErrInvalid }

// PrincipalRefusalSink records a refusal in the Record. It is called only for a token that verified (an unauthenticated caller cannot write to the Record). An error means the Record did not take it: the
// sign-in stays refused either way.
type PrincipalRefusalSink interface {
	PrincipalRefused(ctx context.Context, r PrincipalRefusal) error
}

// WithCorrelation puts the request's correlation ID in the context, as Middleware does, so the refusal event can carry it.
func WithCorrelation(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, corrKey{}, id)
}

// WithPrincipalRefusals wraps an Authenticator so that a refusal for the principal's identifier is recorded (A2135, half two), once for each session until the session's own expiry. It also refuses, and
// records, a principal that the inner Authenticator hands back with a colon in its identifier: whatever sits behind the seam, such a principal never reaches a handler. A nil sink records nothing and
// still refuses. The wrapper holds one entry for each refused session that has not expired and no number of its own: the bound is the tokens' own lifetime.
func WithPrincipalRefusals(inner Authenticator, sink PrincipalRefusalSink, clk clock.Clock) Authenticator {
	return &refusing{inner: inner, sink: sink, clk: clk, seen: map[string]time.Time{}}
}

type refusing struct {
	inner Authenticator
	sink  PrincipalRefusalSink
	clk   clock.Clock

	mu   sync.Mutex
	seen map[string]time.Time // session reference to the instant its token ends
}

func (r *refusing) Authenticate(ctx context.Context, credential string) (Principal, error) {
	p, err := r.inner.Authenticate(ctx, credential)
	var pf *PrincipalFormError
	switch {
	case err != nil && errors.As(err, &pf):
		ref := pf.PrincipalRefusal
		r.record(ctx, ref)
		return Principal{}, err
	case err != nil:
		return Principal{}, err
	case strings.Contains(p.ID, ":"):
		r.record(ctx, PrincipalRefusal{TenantID: p.Tenant, AuthnRef: p.AuthnRef, Reason: PrincipalRefusalColon, IDDigest: digestOf(p.ID), Expires: p.ExpiresAt})
		return Principal{}, invalid("principal")
	}
	return p, nil
}

// record sends the refusal to the sink once for the session. The session is marked before the call, so concurrent requests make one event, and unmarked if the Record did not take it, so the next request tries again.
func (r *refusing) record(ctx context.Context, ref PrincipalRefusal) {
	if r.sink == nil || ref.TenantID == "" || ref.AuthnRef == "" {
		return
	}
	now := r.clk.Now()
	r.mu.Lock()
	for k, end := range r.seen {
		if !end.After(now) {
			delete(r.seen, k)
		}
	}
	if _, dup := r.seen[ref.AuthnRef]; dup {
		r.mu.Unlock()
		return
	}
	r.seen[ref.AuthnRef] = ref.Expires
	r.mu.Unlock()
	ref.CorrelationID = CorrelationFromContext(ctx)
	if err := r.sink.PrincipalRefused(ctx, ref); err != nil {
		r.mu.Lock()
		delete(r.seen, ref.AuthnRef)
		r.mu.Unlock()
	}
}

func digestOf(id string) string { return principalid.Digest(id) }
