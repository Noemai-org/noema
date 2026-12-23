package confirm

import (
	"context"
	"errors"
	"fmt"
)

// Standing: whether a principal's authority is still in force (REQ-TRU-017, REQ-TRU-009; SoT §39 approval invariants (b) and (d); INV-17, INV-12; AGENT-16).
//
// An approver's authority is shown at the time of the answer, in case it was revoked while the request waited (invariant (b)). After the approval and before the grant, Trust shows it again for
// the approver and for the initiating principal (invariant (d): "the revocation status of the approver and of the initiating principal's key"). Both questions are the same one: is this
// principal's authority in force now. This package asks a port and judges the answer. It holds no list, no clock and no default: a missing source, a failed read, an unknown principal and any
// value but ACTIVE are the same refusal, because "not shown to be in force" is not "in force".

// Standing is the answer of a source about one principal.
type Standing string

// The two standings a source may report. Anything else, and any error, is not a standing.
const (
	StandingActive  Standing = "ACTIVE"
	StandingRevoked Standing = "REVOKED"
)

// StandingSource says whether a principal's authority is still in force now. It reads the authority's own record (the identity provider's revocation or the tenant's), never the answer, the
// request or the session token. An implementation returns StandingRevoked for a revoked principal, StandingActive only when it can show the principal is in force, and an error otherwise.
type StandingSource interface {
	Standing(ctx context.Context, tenantID, principalID string) (Standing, error)
}

// ErrStanding is the one refusal of CheckStanding. Its cause is never shown to a caller (A828.2): the route and the intake map it to their single refusal.
var ErrStanding = errors.New("confirm: a principal's authority could not be shown to be in force")

// ErrStandingUnavailable is the refusal when the source could not answer (it also is ErrStanding): the person is neither shown to be revoked nor to be in force, so nothing proceeds, and a caller
// may tell the difference between "refused" and "try again".
var ErrStandingUnavailable = errors.New("confirm: the source of a principal's standing could not answer")

// CheckStanding is nil only when the source reports StandingActive for every one of principalIDs in the tenant. It asks about every principal in order and stops at the first that is not. It
// refuses (ErrStanding) with no source (A1787: a missing source is a refusal, never a skip), with a source that panics, with no tenant, with no principal or an empty one, with a context that is over or has no deadline, with a source that fails, and with any value but
// ACTIVE, compared exactly (no case folding).
func CheckStanding(ctx context.Context, src StandingSource, tenantID string, principalIDs ...string) (err error) {
	// A source that panics (a nil pointer inside the interface, a fault in an adapter) is not a source that shows anyone in force: the refusal is the same as for no source (A1787).
	defer func() {
		if recover() != nil {
			err = ErrStanding
		}
	}()
	if src == nil || tenantID == "" || len(principalIDs) == 0 {
		return ErrStanding
	}
	if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
		return ErrStanding
	}
	for _, id := range principalIDs {
		if id == "" {
			return ErrStanding
		}
		s, err := src.Standing(ctx, tenantID, id)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrStanding, ErrStandingUnavailable)
		}
		if s != StandingActive {
			return ErrStanding
		}
	}
	return nil
}
