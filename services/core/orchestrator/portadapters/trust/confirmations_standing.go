package trustport

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// standing is the approval is not permission to dispatch rule of SoT §39 (REQ-TRU-017 (d), INV-17): after the approval and before the grant, the approver's and the initiating principal's
// authority are shown in force now. It is asked only for a confirmation that would otherwise be Given, so a pending, declined, expired or changed confirmation causes no lookup, and the
// approver and the initiator are asked once each (SELF is one person).
//
// refused is true when the source shows either not in force (revoked, unknown, or any value but ACTIVE): the approval is refused, never turned into a request. A source that cannot answer is an
// error (the intake ends in UNKNOWN), never a refusal that blames the person and never a Given. With no source composed the approval is refused (A1787): nothing is asked and nothing is Given.
func (c ConfirmationPath) standing(ctx context.Context, tenantID string, req confirm.Request, approverID string) (refused bool, err error) {
	if c.d.Standing == nil {
		return true, nil // A1787: no source composed is a refusal, never a skip
	}
	who := []string{approverID}
	if req.RequesterID != approverID {
		who = append(who, req.RequesterID)
	}
	switch cerr := confirm.CheckStanding(ctx, c.d.Standing, tenantID, who...); {
	case cerr == nil:
		return false, nil
	case errors.Is(cerr, confirm.ErrStandingUnavailable):
		return false, fmt.Errorf("trustport: show the approver's and the initiator's authority in force: %w", cerr)
	}
	return true, nil
}
