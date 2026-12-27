package main

// EXE-18 (A2119; REQ-RES-002, REQ-TRU-010; INV-20): on a frozen target the pack may allow only the steps of its own handoff, and the pack load holds it to that. The first pack's handoff has no step, so it allows
// nothing: a write asked for on a frozen target ends in an ESCALATE with no grant, and the matter reaches a person through the console. SYNTHETIC.

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// governedWrites are the three writes of the shipped pack.
var governedWrites = []string{firstPackID("cap.reverse_failed_debit"), firstPackID("cap.refund_unmatched_charge"), firstPackID("cap.place_dispute_hold")}

func allowedOf(t *testing.T, v packload.Pack) []string {
	t.Helper()
	_, doc, err := trustLimitsOf(v)
	if err != nil {
		t.Fatal(err)
	}
	if doc.AllowedUnderFreeze == nil {
		return nil
	}
	return *doc.AllowedUnderFreeze
}

func TestA2119ThePackLoadRefusesAFreezeAllowanceThatIsNoStepOfTheHandoff(t *testing.T) {
	t.Parallel()
	if got := allowedOf(t, tiVerified(t)); len(got) != 0 {
		t.Errorf("the first pack allows %v on a frozen target; its handoff has no step", got)
	}
	for _, id := range append([]string{firstPackID("cap.lookup_transaction"), firstPackID("cap.made_up")}, governedWrites...) {
		v := ckWith(t, func(m map[string][]byte, path string) {
			m[path] = ckEdit(t, m[path], func(d map[string]any) { d["allowed_under_freeze"] = []any{id} })
		})
		if _, _, err := trustLimitsOf(v); err == nil || !strings.Contains(err.Error(), "freeze") {
			t.Errorf("%s: %v; want the load refused for its freeze allowance", id, err)
		}
	}
}

// frozenTrust is asked for one write itself on a target frozen for a contradiction, with the allowance and the reason of the committed pack.
type frozenTrust struct {
	*handoffTrust
	asks    string
	allowed []string
	reason  string
}

func (f *frozenTrust) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{f.asks}, nil
}

func (f *frozenTrust) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{ID: f.asks, Registered: true}, true, nil
}

func (f *frozenTrust) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	return intake.Reconciliation{Classification: reconcile.ContradictoryState, Frozen: true, AllowedUnderFreeze: f.allowed, EscalateReason: f.reason}, nil
}

func TestA2119AWriteOnAFrozenTargetIsRefusedAndAPersonGetsTheMatter(t *testing.T) {
	t.Parallel()
	v := tiVerified(t)
	_, doc, err := trustLimitsOf(v)
	if err != nil || doc.EscalationReasons == nil {
		t.Fatalf("the pack's limits: %v", err)
	}
	allowed := allowedOf(t, v)
	for name, reason := range map[string]string{"the pack routes the contradiction": (*doc.EscalationReasons)[0].ReasonCode, "nothing routes it": ""} {
		for _, id := range governedWrites {
			t.Run(name+"/"+id, func(t *testing.T) {
				w, trust, adm := newHandoffWorld(t)
				trust.direct = true
				frozen := &frozenTrust{handoffTrust: trust, asks: id, allowed: allowed, reason: reason}
				w.svc.Ports.Policies, w.svc.Ports.Capabilities, w.svc.Ports.Reconciler = frozen, frozen, frozen
				w.seal("AA1", us18Pack.Before)
				res, err := w.run.RunWrite(deadline(t), us18Session, us18Turn)
				if err != nil || res.Investigation.State != "ESCALATING" {
					t.Fatalf("%+v, %v; want ESCALATING", res, err)
				}
				want := reason
				if want == "" {
					want = "TARGET_FROZEN"
				}
				if n := w.count(`SELECT count(*) FROM decision_grant`) + w.count(`SELECT count(*) FROM record_event WHERE event_type IN ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT')`); n != 0 {
					t.Errorf("%d grants and write events, want none", n)
				}
				rows := handoffs(t, w, adm)
				if len(rows) != 1 || !rows[0].Waiting || rows[0].Reason != want {
					t.Fatalf("%+v; want one handoff for %s, waiting", rows, want)
				}
				w.openRef(adm, rows[0].Ref)
				w.arrivals()(1)
				if s := w.stateOf(); s != "ESCALATED" {
					t.Errorf("the investigation is %s, want ESCALATED", s)
				}
				if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'VERDICT' AND written_by = 'core-outcome' AND object_ref = '` + rows[0].Ref + `'`); n != 1 {
					t.Errorf("%d verdicts of the handoff on the Record, want 1", n)
				}
			})
		}
	}
}
