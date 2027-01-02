package oidcidp_test

// TRU-RELEASE-2b (A2029; REQ-TRU-017 (b) and (d); INV-17; A1787): the adapter is an Authority of the standing source (orchestrator/portadapters/standing). An approver no longer active at the provider is REVOKED, a provider that
// cannot answer is an error and never ACTIVE, and the suspension of Noema's own stays first. Asked at the approval and again at the grant. SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

var _ standing.Authority = (*oidcAuthority)(nil)

type suspensions map[string]bool

func (s suspensions) Suspended(_ context.Context, tenantID, principalID string) (bool, error) {
	return s[tenantID+"/"+principalID], nil
}

func realSource(t *testing.T, r *rig, susp suspensions) confirm.StandingSource {
	t.Helper()
	src, err := standing.NewReal(r.a, susp)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestAnApproverWhoIsNoLongerActiveAtTheProviderIsRevokedAtTheApprovalAndAtTheGrant(t *testing.T) {
	r := newRig(t, options{})
	src := realSource(t, r, suspensions{})
	r.p.SetActive(tenantA, "usr-approver", true)
	if st, err := src.Standing(context.Background(), tenantA, "usr-approver"); err != nil || st != confirm.StandingActive { // the approval
		t.Fatalf("at the approval: %v %v", st, err)
	}
	r.p.SetActive(tenantA, "usr-approver", false)                                                                            // left the enterprise while the request waited
	if st, err := src.Standing(context.Background(), tenantA, "usr-approver"); err != nil || st != confirm.StandingRevoked { // the grant
		t.Errorf("at the grant: %v %v, want REVOKED", st, err)
	}
}

func TestAProviderThatCannotAnswerNeverShowsAnApproverActive(t *testing.T) {
	r := newRig(t, options{})
	src := realSource(t, r, suspensions{})
	r.p.SetActive(tenantA, "usr-approver", true)
	for name, f := range map[string]idptest.Fault{"a server fault": idptest.FaultStatus500, "silence": idptest.FaultHang, "junk": idptest.FaultJunk, "a lie about who": idptest.FaultWrongSubject} {
		r.p.SetFault(f)
		st, err := src.Standing(context.Background(), tenantA, "usr-approver")
		if st == confirm.StandingActive || err == nil {
			t.Errorf("%s: %v %v", name, st, err)
		}
	}
}

func TestANoemaSuspensionIsFirstAndTheProviderIsNotAsked(t *testing.T) {
	r := newRig(t, options{})
	src := realSource(t, r, suspensions{tenantA + "/usr-approver": true})
	r.p.SetActive(tenantA, "usr-approver", true)
	if st, err := src.Standing(context.Background(), tenantA, "usr-approver"); err != nil || st != confirm.StandingRevoked || len(r.p.Questions()) != 0 {
		t.Errorf("%v %v questions %v", st, err, r.p.Questions())
	}
}

// With a bound, the grant of a person who was deactivated within the bound still rests on the earlier answer; past the bound it does not. The bound is the enterprise's and has no default.
func TestTheBoundDecidesHowLongAnApprovalsStandingIsRelied(t *testing.T) {
	r := newRig(t, options{maxAnswerAge: 2 * time.Minute})
	src := realSource(t, r, suspensions{})
	r.p.SetActive(tenantA, "usr-approver", true)
	if st, _ := src.Standing(context.Background(), tenantA, "usr-approver"); st != confirm.StandingActive {
		t.Fatal("not active")
	}
	r.p.SetActive(tenantA, "usr-approver", false)
	r.clk.Advance(2*time.Minute + time.Second)
	if st, err := src.Standing(context.Background(), tenantA, "usr-approver"); err != nil || st != confirm.StandingRevoked {
		t.Errorf("past the bound: %v %v", st, err)
	}
}
