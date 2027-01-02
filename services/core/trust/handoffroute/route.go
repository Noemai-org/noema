// Package handoffroute is the O5 guard (TRU-14; R29 of 2 Jan 2027; REQ-TRU-010, REQ-TRU-017; INV-01, INV-12): a handoff is made only when somebody is authorised to take it. An authorised recipient
// exists when the tenant's pack names a role for that handoff and at least one active principal of the tenant holds that role. If not, the result is a REFUSE with NO_AUTHORITY_ROUTE: the handoff is
// never parked for nobody. The check is deterministic, calls no model, and is a port over the pack and the tenant's principals, so no pack id and no industry term is in core (INV-14).
package handoffroute

import (
	"context"
	"errors"
	"fmt"
)

// ReasonNoAuthorityRoute is the core reason code of enums.v8 for a handoff with no authorised recipient.
const ReasonNoAuthorityRoute = "NO_AUTHORITY_ROUTE"

// ErrRequest is returned for a request that names no tenant or no handoff.
var ErrRequest = errors.New("handoffroute: the request is not valid")

// Directory answers the two questions, for the tenant's own pack and principals. An answer it cannot give is an error, never "none".
type Directory interface {
	// RoleFor is the role the tenant's pack names for the handoff; named is false when the pack names none.
	RoleFor(ctx context.Context, tenantID, handoff string) (role string, named bool, err error)
	// ActiveHolders is the number of active principals of the tenant that hold the role.
	ActiveHolders(ctx context.Context, tenantID, role string) (int, error)
}

// Result is the answer. When Authorised is false, Reason is NO_AUTHORITY_ROUTE and the outcome is REFUSE.
type Result struct {
	Authorised bool
	Role       string
	Reason     string
}

// Check says whether the handoff has an authorised recipient.
func Check(ctx context.Context, d Directory, tenantID, handoff string) (Result, error) {
	if tenantID == "" || handoff == "" || d == nil {
		return Result{}, ErrRequest
	}
	role, named, err := d.RoleFor(ctx, tenantID, handoff)
	if err != nil {
		return Result{}, fmt.Errorf("handoffroute: the role of the handoff: %w", err)
	}
	if !named || role == "" {
		return Result{Reason: ReasonNoAuthorityRoute}, nil
	}
	n, err := d.ActiveHolders(ctx, tenantID, role)
	if err != nil {
		return Result{}, fmt.Errorf("handoffroute: the holders of the role: %w", err)
	}
	if n < 1 {
		return Result{Role: role, Reason: ReasonNoAuthorityRoute}, nil
	}
	return Result{Authorised: true, Role: role}, nil
}
