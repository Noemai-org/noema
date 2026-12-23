package main

// TRU-24 (REQ-TRU-017 (b), REQ-TRU-009; INV-17, INV-03, INV-12; A1787, A1788, A1789; SYNTHETIC): the approval route fails closed. Every answer is judged against a standing source; with no source composed the
// answer is refused (APPROVER_NOT_ELIGIBLE, the one refusal of the route) and nothing is stored or continued; a source that is slow, down, wrong for the tenant or revoked refuses too.

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// inForce is a SYNTHETIC test source that shows every principal in force: the tests that are not about standing compose it, because a route with no source answers no one (A1787).
type inForce struct{}

func (inForce) Standing(context.Context, string, string) (confirm.Standing, error) {
	return confirm.StandingActive, nil
}

// With no source composed (the old default) nothing is answered: an ACCEPT and a DECLINE, for every kind of request.
func TestWithNoStandingSourceNoAnswerIsRecorded(t *testing.T) { // A1787: a nil source is a refusal, never a skip
	for _, requirement := range []string{"MAKER_CHECKER", "ROLE:approver"} {
		for _, response := range []string{"ACCEPT", "DECLINE"} {
			r := newStRig(t, requirement, nil)
			code, body := r.answer(session.RoleApprover, "prn_apr", response)
			if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" {
				t.Fatalf("%s %s with no source: %d %s", requirement, response, code, body)
			}
			if r.rc.calls != 0 || len(r.continued) != 0 {
				t.Fatalf("%s %s: the store was called %d times and %d continuations ran with no source", requirement, response, r.rc.calls, len(r.continued))
			}
		}
	}
}

// A SELF request answered by its own requester needs the source as much as any other.
func TestASelfAnswerWithNoStandingSourceIsRefused(t *testing.T) { // A1787
	r := newStRig(t, "SELF", nil)
	code, body := r.answer(session.RoleEndUser, confRequester, "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" || r.rc.calls != 0 {
		t.Fatalf("%d %s (store calls %d)", code, body, r.rc.calls)
	}
}

// slowSource answers only when its context ends: the route's own deadline must cut it, and the answer is 503, never a pass.
type slowSource struct{}

func (slowSource) Standing(ctx context.Context, _, _ string) (confirm.Standing, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func TestASlowStandingSourceIsCutByTheDeadlineAndNeverAPass(t *testing.T) { // REQ-TRU-017, INV-17
	r2 := newStRigSource(t, "MAKER_CHECKER", slowSource{})
	start := time.Now()
	code, body := r2.answer(session.RoleApprover, "prn_apr", "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusServiceUnavailable || e != "DEPENDENCY_UNAVAILABLE" || r2.rc.calls != 0 || len(r2.continued) != 0 {
		t.Fatalf("%d %s (store calls %d)", code, body, r2.rc.calls)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("the slow source held the answer for %v", time.Since(start))
	}
}

// tenantSource says ACTIVE only for the tenant it is told, so a session of another tenant is not shown in force.
type tenantSource struct{ tenant string }

func (s tenantSource) Standing(_ context.Context, tenant, _ string) (confirm.Standing, error) {
	if tenant == s.tenant {
		return confirm.StandingActive, nil
	}
	return confirm.StandingRevoked, nil
}

func TestAStandingSourceForAnotherTenantRefuses(t *testing.T) { // REQ-SEC-004, INV-12: the question carries the session's tenant
	r := newStRigSource(t, "MAKER_CHECKER", tenantSource{tenant: "ten_other"})
	code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT")
	if e, _ := errBodyOf(t, body); code != http.StatusForbidden || e != "APPROVER_NOT_ELIGIBLE" || r.rc.calls != 0 {
		t.Fatalf("%d %s", code, body)
	}
	ok := newStRigSource(t, "MAKER_CHECKER", tenantSource{tenant: confTenant})
	if code, body := ok.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("the right tenant: %d %s", code, body)
	}
}

// A1788: an approver revoked after approving is refused for good: the request is not reopened for another approver by the route (the first answer stands) and a replay is judged again.
func TestAnApproverRevokedAfterApprovingIsRefusedForGoodAndTheRequestIsNotReopened(t *testing.T) {
	src := activeFor("prn_apr", "prn_apr2")
	r := newStRig(t, "MAKER_CHECKER", src)
	if code, body := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	src.set("prn_apr", confirm.StandingRevoked)
	if code, _ := r.answer(session.RoleApprover, "prn_apr", "ACCEPT"); code != http.StatusForbidden {
		t.Fatalf("the revoked approver's replay: %d", code)
	}
	if code, body := r.answer(session.RoleApprover, "prn_apr2", "ACCEPT"); code == http.StatusAccepted || strings.Contains(body, "received") {
		t.Fatalf("another approver reopened the request: %d %s", code, body)
	}
	if len(r.continued) != 1 {
		t.Fatalf("%d continuations: the revoked approver's accept must not start another", len(r.continued))
	}
}
