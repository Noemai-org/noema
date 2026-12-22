package main

// TRU-23 (REQ-TRU-017 (a), REQ-TRU-009; INV-25, INV-12; SYNTHETIC): if the store's own check refuses an answer by the requester (the second line, behind the route's eligibility), the route says
// APPROVER_NOT_ELIGIBLE and records nothing; it is never a 503 that invites a retry.

import (
	"errors"
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

func TestTheStoresSelfApprovalRefusalIsMappedToTheRoutesError(t *testing.T) {
	if err := mapConfirmationError(trustpg2.ErrSelfApproval); !errors.Is(err, ErrConfirmationSelfApproval) {
		t.Fatalf("mapped to %v", err)
	}
}

func TestAStoreRefusalOfSelfApprovalIsNotEligibleAndNeverAnOutage(t *testing.T) {
	h, iss, _, _, rc := confSetup(t, "MAKER_CHECKER")
	rc.err = ErrConfirmationSelfApproval
	rec := confPost(h, confToken(iss, session.RoleApprover, "prn_apr"), confPath, confAnswer(confRequestID, "ACCEPT"))
	if code, _ := errBody(t, rec); rec.Code != http.StatusForbidden || code != "APPROVER_NOT_ELIGIBLE" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
