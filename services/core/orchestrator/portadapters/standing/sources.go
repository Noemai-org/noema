package standing

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// SyntheticLabel is the label the evidence and the Record carry whenever the synthetic source answered (A1787).
const SyntheticLabel = "revocation not tested against a real source"

// ErrConfig is a missing part. There are no defaults (AGENT-16).
var ErrConfig = errors.New("standing: a missing part")

// ErrRealSourceRequired is the refusal to start: a tenant that is not of the SYNTHETIC class has ASSISTED or GOVERNED set and no real source is composed (A1787).
var ErrRealSourceRequired = errors.New("standing: a real tenant runs ASSISTED or GOVERNED with no real standing source composed")

// Class is the class of a tenant (migration 0106): REAL or SYNTHETIC. Any other value is not a class, and is treated as real.
type Class string

// The two classes.
const (
	ClassReal      Class = "REAL"
	ClassSynthetic Class = "SYNTHETIC"
)

// Suspensions says whether an operator has suspended a principal of a tenant.
type Suspensions interface {
	Suspended(ctx context.Context, tenantID, principalID string) (bool, error)
}

// Classes says the class of a tenant.
type Classes interface {
	ClassOf(ctx context.Context, tenantID string) (Class, error)
}

// Authority is an adapter to the enterprise's identity provider (P6): an Authenticator of the session seam that also answers whether a principal is in force now. It must honour the context's
// deadline and fail closed (an error for anything it cannot show).
type Authority interface {
	session.Authenticator
	InForce(ctx context.Context, tenantID, principalID string) (bool, error)
}

// absent is true for nil and for an interface that holds a nil pointer (a part that was never built), which a plain comparison with nil does not see. It is a nil check and nothing else.
func absent(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

// recovered turns a panic of a part (an adapter's fault) into an error: it shows no one in force.
func recovered(st *confirm.Standing, err *error) {
	if recover() != nil {
		*st, *err = "", errors.New("standing: a part of the source failed")
	}
}

func goodIDs(tenantID, principalID string) bool { return tenantID != "" && principalID != "" }

// Real is the real source.
type Real struct {
	idp  Authority
	susp Suspensions
}

var _ confirm.StandingSource = (*Real)(nil)

// NewReal builds the real source. Both parts are required.
func NewReal(idp Authority, susp Suspensions) (*Real, error) {
	if absent(idp) || absent(susp) {
		return nil, ErrConfig
	}
	return &Real{idp: idp, susp: susp}, nil
}

// Standing implements confirm.StandingSource: ACTIVE only when the principal is not suspended and the identity provider says it is in force. A suspended principal is REVOKED without asking the
// provider. An error from either part is an error, never a pass.
func (r *Real) Standing(ctx context.Context, tenantID, principalID string) (st confirm.Standing, err error) {
	defer recovered(&st, &err)
	if r == nil || !goodIDs(tenantID, principalID) {
		return "", nil
	}
	suspended, err := r.susp.Suspended(ctx, tenantID, principalID)
	if err != nil {
		return "", fmt.Errorf("standing: the suspensions could not be read: %w", err)
	}
	if suspended {
		return confirm.StandingRevoked, nil
	}
	in, err := r.idp.InForce(ctx, tenantID, principalID)
	if err != nil {
		return "", fmt.Errorf("standing: the identity provider could not answer: %w", err)
	}
	if !in {
		return confirm.StandingRevoked, nil
	}
	return confirm.StandingActive, nil
}

// Synthetic is the bench source, for tenants of the SYNTHETIC class only.
type Synthetic struct{ susp Suspensions }

var _ confirm.StandingSource = (*Synthetic)(nil)

// NewSynthetic builds the synthetic source.
func NewSynthetic(susp Suspensions) (*Synthetic, error) {
	if absent(susp) {
		return nil, ErrConfig
	}
	return &Synthetic{susp: susp}, nil
}

// Label is SyntheticLabel.
func (*Synthetic) Label() string { return SyntheticLabel }

// Standing implements confirm.StandingSource: the bench identity provider vouches for every principal it issued a session to (the edge has verified the session of the one asking), so the
// only revocation it can show is an operator's suspension.
func (s *Synthetic) Standing(ctx context.Context, tenantID, principalID string) (st confirm.Standing, err error) {
	defer recovered(&st, &err)
	if s == nil || !goodIDs(tenantID, principalID) {
		return "", nil
	}
	suspended, err := s.susp.Suspended(ctx, tenantID, principalID)
	if err != nil {
		return "", fmt.Errorf("standing: the suspensions could not be read: %w", err)
	}
	if suspended {
		return confirm.StandingRevoked, nil
	}
	return confirm.StandingActive, nil
}

// Router picks the source by the tenant's class.
type Router struct {
	classes   Classes
	real      confirm.StandingSource
	synthetic *Synthetic
}

var _ confirm.StandingSource = (*Router)(nil)

// NewRouter builds the router. The classes are required; either source may be absent, and a tenant whose source is absent is never shown in force.
func NewRouter(c Classes, real confirm.StandingSource, synthetic *Synthetic) (*Router, error) {
	if absent(c) {
		return nil, ErrConfig
	}
	if absent(real) {
		real = nil
	}
	return &Router{classes: c, real: real, synthetic: synthetic}, nil
}

// HasReal says whether a real source is composed.
func (r *Router) HasReal() bool { return r != nil && r.real != nil }

func (r *Router) sourceFor(ctx context.Context, tenantID string) (confirm.StandingSource, bool, error) {
	class, err := r.classes.ClassOf(ctx, tenantID)
	if err != nil {
		return nil, false, fmt.Errorf("standing: the tenant's class could not be read: %w", err)
	}
	switch class {
	case ClassSynthetic:
		if r.synthetic == nil {
			return nil, true, nil
		}
		return r.synthetic, true, nil
	case ClassReal:
		return r.real, false, nil // nil when none is composed
	}
	return nil, false, nil // not a class: nobody's tenant
}

// Standing implements confirm.StandingSource. A source that is absent answers nothing, which is not ACTIVE.
func (r *Router) Standing(ctx context.Context, tenantID, principalID string) (st confirm.Standing, err error) {
	defer recovered(&st, &err)
	if r == nil || !goodIDs(tenantID, principalID) {
		return "", nil
	}
	src, _, err := r.sourceFor(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if src == nil {
		return "", nil
	}
	return src.Standing(ctx, tenantID, principalID)
}

// LabelFor is SyntheticLabel when the synthetic source answers for the tenant, and "" otherwise. The evidence and the Record carry it.
func (r *Router) LabelFor(ctx context.Context, tenantID string) (string, error) {
	if r == nil || tenantID == "" {
		return "", nil
	}
	src, synthetic, err := r.sourceFor(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if src != nil && synthetic {
		return SyntheticLabel, nil
	}
	return "", nil
}

// TenantFacts is what the start-up check reads of a tenant.
type TenantFacts interface {
	Classes
	// WriteModes is how many capabilities of the tenant have ASSISTED or GOVERNED as their newest setting.
	WriteModes(ctx context.Context, tenantID string) (int, error)
}

// CheckStart refuses to start (ErrRealSourceRequired) when a tenant that is not of the SYNTHETIC class (an unknown class is real) has ASSISTED or GOVERNED set and no real source is composed. A class
// or a count that cannot be read is a refusal too: the core never starts on a doubt. The error names the tenants and never a value.
func CheckStart(ctx context.Context, f TenantFacts, tenants []string, realComposed bool) error {
	if absent(f) {
		return ErrConfig
	}
	var offending []string
	for _, tenant := range tenants {
		class, err := f.ClassOf(ctx, tenant)
		if err != nil {
			return fmt.Errorf("standing: the class of tenant %s could not be read: %w", tenant, err)
		}
		n, err := f.WriteModes(ctx, tenant)
		if err != nil {
			return fmt.Errorf("standing: the modes of tenant %s could not be read: %w", tenant, err)
		}
		if class != ClassSynthetic && n > 0 && !realComposed {
			offending = append(offending, tenant)
		}
	}
	if len(offending) > 0 {
		sort.Strings(offending)
		return fmt.Errorf("%w: %s", ErrRealSourceRequired, strings.Join(offending, ", "))
	}
	return nil
}
