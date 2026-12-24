package main

// EXE-18 (REQ-EXE-006, REQ-TRU-010; INV-03, INV-30, AGENT-08; A1861, A1883): what a second start may do. A delivery is driven by the Record and not by a workflow, so nothing of it is lost or repeated when the
// workflow engine has forgotten the first run. What a second run of the same investigation can still do is decide again: this is that case. SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// escalateFor plants another ESCALATE of Trust for an investigation that is there already, as a run started anew after the engine's retention would, and returns its handoff's reference.
func (w *whdWorld) escalateFor(t *testing.T, corr, suffix string) string {
	t.Helper()
	in := w.trust.intents[corr]
	if _, err := w.trust.pool.Exec(endCtx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, $3::jsonb || '{"outcome":"ESCALATE","reason_codes":["INSUFFICIENT_EVIDENCE"]}', 'ESCALATE', $4, '[]', 'k1', 'aa')`, "dec_"+suffix, endTenant,
		testpg.DecisionDocJSON("dec_"+suffix, endTenant, in.hash, whdPolicy+"@1.0", corr), in.hash); err != nil {
		t.Fatalf("store the disposition: %v", err)
	}
	return w.decide(t, corr, suffix, toChannel, map[string]any{"mode": "GOVERNED"})
}

func TestASecondRunOfTheSameInvestigationSendsNoSecondMessage(t *testing.T) {
	whdRotated(t, []string{"after the first is proven", "before the first is sent", "while the first is not known"}, func(t *testing.T, name string, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		w.handOff(t, whdInv, "whd0001")
		want := 1
		switch name {
		case "after the first is proven":
			w.rounds(t, 6)
			w.mustBe(t, whdInv, "ESCALATED", 1)
			whdArrived(t, d, 1)
		case "while the first is not known":
			if err := d.Vanish("hof_whd0001"); err != nil {
				t.Fatal(err)
			}
			w.rounds(t, 6)
			w.mustBe(t, whdInv, "ESCALATING", 0)
			want = 0 // it was lost for good: only another send would show
			whdArrived(t, d, want)
		}
		ref := w.escalateFor(t, endCorrelation, "whd0002")
		for i := range 6 {
			w.boot(t)
			w.rounds(t, 1)
			if got, err := d.Arrived(); err != nil || len(got) > want {
				t.Fatalf("round %d: %d messages (%v), want %d: the investigation has one handoff for its reason", i, len(got), err, want)
			}
		}
		whdArrived(t, d, want)
		if n := w.events(t, "GRANT_SPENT"); n != 1 {
			t.Errorf("%d grants spent, want one", n)
		}
		if name == "while the first is not known" {
			// Trust allows it, and Execution refuses it: the key is the first one's. The matter stays with a person, and both handoffs say so.
			w.mustBe(t, whdInv, "ESCALATING", 0)
			if w.trust.n != 2 || w.events(t, "GRANT_VOIDED") != 1 || w.alert(t, ref) != "FAILED" || w.alert(t, "hof_whd0001") != "UNKNOWN" {
				t.Errorf("%d grants asked, %d voided, alerts %q and %q", w.trust.n, w.events(t, "GRANT_VOIDED"), w.alert(t, "hof_whd0001"), w.alert(t, ref))
			}
		}
	})
}

func TestANewInvestigationSendsItsOwn(t *testing.T) { // A1883: the first one's message never stands for another's
	whdRotated(t, []string{"the same target and reason"}, func(t *testing.T, _ string, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		w.handOff(t, whdInv, "whd0001")
		w.rounds(t, 6)
		whdArrived(t, d, 1)
		const corr, inv = "corr_whdnew01", "inv_whd0002"
		w.admit(t, corr, "int_synth02")
		w.seed(t, inv, corr, "ESCALATING")
		ref := w.escalateFor(t, corr, "whd0002")
		w.rounds(t, 6)
		if msgs := whdArrived(t, d, 2); !strings.Contains(strings.Join(msgs, " "), ref) {
			t.Errorf("no message names %s: %v", ref, msgs)
		}
		w.mustBe(t, inv, "ESCALATED", 1)
	})
}

// The delivery has a mode of its own. In ASSISTED each action needs its named approver (REQ-TRU-017), and nobody has approved this one: Trust grants nothing, and someone is told.
func TestADeliveryWhoseOwnModeIsAssistedIsNotSentWithoutItsApprover(t *testing.T) {
	whdRotated(t, []string{"ASSISTED", "SHADOW"}, func(t *testing.T, mode string, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		w.whrSeal(t, "the source did not answer")
		w.realTrust(t, "usr_01")
		w.mode(t, 1, mode)
		ref := w.handOff(t, whdInv, "whr0004")
		w.rounds(t, 4)
		whdArrived(t, d, 0)
		w.mustBe(t, whdInv, "ESCALATING", 0)
		if a, n := w.alert(t, ref), w.events(t, "GRANT_ISSUED"); a != "FAILED" || n != 0 {
			t.Errorf("alert %q and %d grants; want FAILED and none", a, n)
		}
	})
}
