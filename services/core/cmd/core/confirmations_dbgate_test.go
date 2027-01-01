package main

// The approval-evidence gate for the route tests that run over the real store (TRU-23, merged on TRU-15's base, A1810: an approver's ACCEPT needs a gate). SYNTHETIC: the verifier accepts the token
// "sub:<approver>" that confPost sends and returns the approval that is right for the request the real store holds, so these tests keep judging standing, self-approval, concurrency and
// continuation. The gate is not weakened: CheckEvidence runs unchanged over the binding, decision, packet, login time and factors. Nothing here is shipped.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lookupBackdated reads the request from the real store and changes two fields. RequestedAt is a fixed time before the tests' login time: the database's own clock is the real one, while the
// route's clock is the manual test clock, so the request would otherwise be "made after" the login. The binding's PacketHash is the hash of the packet the real approval_packet table holds
// (these rigs insert the request with no bound packet hash, as before TRU-15). Every other field is the store's.
type lookupBackdated struct {
	ConfirmationRequests
	admin *pgxpool.Pool
}

// RequesterKind is the wrapped store's (A1678): the route reads the requester's kind from the stored intent, as compose_confirmations.go wires it; a store that cannot say it answers nothing.
func (l lookupBackdated) RequesterKind(ctx context.Context, tenantID, requestID string) (string, error) {
	k, ok := l.ConfirmationRequests.(requesterKinds)
	if !ok {
		return "", errRequesterKind
	}
	return k.RequesterKind(ctx, tenantID, requestID)
}

func (l lookupBackdated) Lookup(ctx context.Context, tenant, requestID string) (confirm.StoredRequest, bool, error) {
	s, found, err := l.ConfirmationRequests.Lookup(ctx, tenant, requestID)
	if err != nil || !found {
		return s, found, err
	}
	s.RequestedAt = apiEpoch.Add(-time.Minute)
	if s.Request.Binding.PacketHash == "" {
		if err := l.admin.QueryRow(ctx, `SELECT packet_hash FROM approval_packet WHERE tenant_id = $1 AND confirmation_request_id = $2`, tenant, requestID).Scan(&s.Request.Binding.PacketHash); err != nil {
			return confirm.StoredRequest{}, false, err
		}
	}
	return s, found, nil
}

// dbEvidenceGate returns the requests the route reads and the gate it asks, both over the real store.
func dbEvidenceGate(stores ConfirmationRequests, admin *pgxpool.Pool) (ConfirmationRequests, *ApprovalEvidence) {
	backdated := lookupBackdated{stores, admin}
	return backdated, &ApprovalEvidence{
		Policy: confirm.EvidencePolicy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}, Channel: "synthetic_channel"},
		Verify: func(token string) (confirm.VerifiedApproval, error) {
			sub, ok := strings.CutPrefix(token, "sub:")
			if !ok {
				return confirm.VerifiedApproval{}, errors.New("synthetic: not a test token")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s, found, err := backdated.Lookup(ctx, confTenant, confRequestID)
			if err != nil || !found {
				return confirm.VerifiedApproval{}, errors.New("synthetic: the request is not in the store")
			}
			h, err := confirm.BindingHash(s.Request.Binding)
			if err != nil {
				return confirm.VerifiedApproval{}, err
			}
			return confirm.VerifiedApproval{BindingHash: h, TenantID: confTenant, SubjectID: sub, DecisionID: s.DecisionID, PacketHash: s.Request.Binding.PacketHash, AuthTime: apiEpoch.Add(-30 * time.Second), AMR: []string{"hwk"}, JTI: "jti_" + sub}, nil
		}}
}
