package trustport_test

// TRU-24 (REQ-TRU-017 (d), REQ-TRU-009; INV-17, INV-03; A1787; SYNTHETIC): the grant path fails closed. A confirmation becomes a grant's ground only when a standing source shows the approver and the
// initiating principal in force; with no source composed it is refused (APPROVER_NOT_ELIGIBLE), never Given.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestWithNoStandingSourceAnApprovedConfirmationIsRefusedNeverGiven(t *testing.T) {
	for _, requirement := range []string{"MAKER_CHECKER", "SELF"} {
		answer := cpAccept("prn_2", "approver")
		if requirement == "SELF" {
			answer = cpAccept("prn_1")
		}
		w := cpBuildStanding(t, requirement, &cpStore{req: cpAnswered(requirement, answer), found: true}, nil)
		got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
		if err != nil || got.Status != intake.ConfirmationRefused || got.EventID != "" || got.RefusalReason != confirm.RefusalApproverNotEligible || got.RequestID != "cfr_1" {
			t.Errorf("%s: got %+v %v, want Refused with %s and no event", requirement, got, err, confirm.RefusalApproverNotEligible)
		}
	}
}

// cpAllInForce is a SYNTHETIC test source that shows every principal in force: the tests that are not about standing compose it, because a path with no source gives no grant ground (A1787).
type cpAllInForce struct{}

func (cpAllInForce) Standing(context.Context, string, string) (confirm.Standing, error) {
	return confirm.StandingActive, nil
}

type slowSource struct{}

func (slowSource) Standing(ctx context.Context, _, _ string) (confirm.Standing, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func TestASlowStandingSourceIsAnErrorAtTheDeadlineAndNeverGiven(t *testing.T) {
	w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, slowSource{})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	got, err := w.path.Status(ctx, cpAdmitted(), cpFresh())
	if !errors.Is(err, confirm.ErrStandingUnavailable) || got != (intake.Confirmation{}) {
		t.Fatalf("got %+v %v", got, err)
	}
}

// A source that answers for another tenant is not a source for this one (REQ-SEC-004).
type otherTenant struct{}

func (otherTenant) Standing(_ context.Context, tenant, _ string) (confirm.Standing, error) {
	if tenant == "ten_other" {
		return confirm.StandingActive, nil
	}
	return confirm.StandingRevoked, nil
}

func TestAStandingSourceForAnotherTenantNeverGives(t *testing.T) {
	w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, otherTenant{})
	got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	if err != nil || got.Status != intake.ConfirmationRefused {
		t.Fatalf("got %+v %v", got, err)
	}
}
