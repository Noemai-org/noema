package confirm

import (
	"context"
	"errors"
)

// Standing is whether a principal's authority is still in force (REQ-TRU-017, SoT §39 approval invariants (b) and (d); INV-17). RED STUB: the check below is not built.
type Standing string

// The two standings a source may report. Anything else, and any error, is not a standing.
const (
	StandingActive  Standing = "ACTIVE"
	StandingRevoked Standing = "REVOKED"
)

// StandingSource says whether a principal's authority is still in force now.
type StandingSource interface {
	Standing(ctx context.Context, tenantID, principalID string) (Standing, error)
}

// ErrStanding is the refusal of CheckStanding.
var ErrStanding = errors.New("confirm: a principal's authority could not be shown to be in force")

// CheckStanding is not built.
func CheckStanding(_ context.Context, _ StandingSource, _ string, _ ...string) error { return nil }
