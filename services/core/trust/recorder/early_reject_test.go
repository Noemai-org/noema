package recorder_test

// TRU-10 (A680, A574, A581, A590; interim, relayed; REQ-TRU-001, REQ-TRU-002, REQ-TRU-007; INV-03, INV-16, INV-21, INV-25): a refusal at T1 to T9 is a REJECT reached before the evidence and the
// policy were evaluated, so its basis is incomplete. The Writer records it in the null-basis form, with no step and no grant, keyed by the turn and the verified principal like an early
// ESCALATE. Any other early outcome with a turn is still refused. Real PostgreSQL. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// earlyGate is the decision a failed gate step produces (T4: a prohibited capability is a REJECT; T3: writes disabled is an UNKNOWN) over a builder that has read nothing.
func earlyGate(t *testing.T, step decide.GateStep) (decide.Decision, *decide.BasisBuilder) {
	t.Helper()
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	d, err := decide.FailAtGate(step, 2)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	return d, b
}

func gateRequest(t *testing.T, step decide.GateStep, turn, principal string) recorder.Request {
	t.Helper()
	d, b := earlyGate(t, step)
	r := request(t, d, b)
	r.TurnID, r.TurnPrincipalID = turn, principal
	return r
}

func (w *world) rejectRows(t *testing.T) int {
	return w.count(t, `SELECT count(*) FROM decision_record WHERE outcome = 'REJECT' AND jsonb_typeof(json -> 'evidence_snapshot_id') = 'null'
		AND jsonb_typeof(json -> 'policy_version') = 'null' AND jsonb_typeof(json -> 'evidence_freshness') = 'null'`)
}

func TestAnEarlyRejectIsRecordedWithTheBasisNullAndNoGrant(t *testing.T) {
	w := newWorld(t)
	res, err := w.write(t, gateRequest(t, decide.T4Capability, turnA, principalA), true)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	rec := res.Record
	if rec.Outcome != contracts.EnumsV1DecisionOutcomeREJECT || rec.EvidenceSnapshotId != nil || rec.PolicyVersion != nil || rec.EvidenceFreshness != nil || len(res.Grants) != 0 {
		t.Fatalf("record %+v grants %d: want a REJECT with the three basis members null and no grant", rec, len(res.Grants))
	}
	if n := w.rejectRows(t); n != 1 {
		t.Errorf("%d stored null-basis REJECT rows, want 1", n)
	}
	if got, dec := w.events(t), string(rec.DecisionId); len(got) != 2 || got[0] != "DECISION_MADE:"+dec || got[1] != "TRUST_REFUSED:"+dec { // TRU-14: the refusal's own event joins the decision's
		t.Errorf("events %v, want one DECISION_MADE and its TRUST_REFUSED", got)
	}
}

func TestAReplayOfTheSameRefusalReturnsTheStoredRecordAndANewTurnRecordsAnother(t *testing.T) {
	w := newWorld(t)
	first, err := w.write(t, gateRequest(t, decide.T4Capability, turnA, principalA), true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.write(t, gateRequest(t, decide.T4Capability, turnA, principalA), true)
	if err != nil || again.Record.DecisionId != first.Record.DecisionId {
		t.Fatalf("the replay: %v %s, want the stored %s", err, again.Record.DecisionId, first.Record.DecisionId)
	}
	other, err := w.write(t, gateRequest(t, decide.T4Capability, turnB, principalA), true)
	if err != nil || other.Record.DecisionId == first.Record.DecisionId {
		t.Fatalf("a new turn: %v %s, want a new record", err, other.Record.DecisionId)
	}
	if n := w.rejectRows(t); n != 2 {
		t.Errorf("%d rows, want 2", n)
	}
}

func TestAnEarlyRejectNeedsItsTurnAndPrincipal(t *testing.T) {
	w := newWorld(t)
	for name, r := range map[string]recorder.Request{
		"no turn":      gateRequest(t, decide.T4Capability, "", ""),
		"no principal": gateRequest(t, decide.T4Capability, turnA, ""),
		"bad turn":     gateRequest(t, decide.T4Capability, "TURN-1", principalA),
	} {
		if _, err := w.write(t, r, true); err == nil {
			t.Errorf("%s: a null-basis REJECT was stored", name)
		}
	}
	if n := w.rejectRows(t); n != 0 {
		t.Errorf("%d rows, want none", n)
	}
}

// unknownWith is an early UNKNOWN that is not the kill switch's: a step that failed.
func unknownWith(t *testing.T, turn string) recorder.Request {
	t.Helper()
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	d, err := b.Attach(decide.InternalError(2))
	if err != nil {
		t.Fatal(err)
	}
	r := request(t, d, b)
	r.TurnID, r.TurnPrincipalID = turn, principalA
	return r
}

// An UNKNOWN with a turn is still refused. A2161 (Interim) makes one exception, which this test held as its example before: an UNKNOWN whose one reason is the kill switch (T3).
func TestAnEarlyUnknownWithATurnIsStillRefused(t *testing.T) {
	w := newWorld(t)
	for _, turn := range []string{turnA, ""} {
		_, err := w.write(t, unknownWith(t, turn), true)
		if !errors.Is(err, recorder.ErrNoEvaluatedBasis) && !errors.Is(err, recorder.ErrRequest) {
			t.Fatalf("got %v, want a refusal", err)
		}
	}
	w.nothingWritten(t, "an UNKNOWN that is not the kill switch's")
}

// A2161 (Interim; REQ-OPS-002, REQ-AUD-001; INV-03): the DECISION_MADE of an UNKNOWN that the kill switch made names it. There is no TRUST_REFUSED, which is for a REJECT, and no grant; the same turn again is the same decision.
func TestA2161TheKillSwitchsUnknownIsOneDecisionThatNamesItAndNoRefusal(t *testing.T) {
	w := newWorld(t)
	w.setSwitch(t, "ten_aa", true) // what T3 read
	var id string
	for range 2 {
		res, err := w.write(t, gateRequest(t, decide.T3WritesEnabled, turnA, principalA), true)
		if err != nil {
			t.Fatal(err)
		}
		if id != "" && id != string(res.Record.DecisionId) || res.Record.Outcome != contracts.EnumsV1DecisionOutcomeUNKNOWN || len(res.Grants)+len(res.GrantsV2) != 0 {
			t.Errorf("decision %s after %q, outcome %s, %d grants", res.Record.DecisionId, id, res.Record.Outcome, len(res.Grants))
		}
		id = string(res.Record.DecisionId)
	}
	if got := w.events(t); len(got) != 1 || got[0] != "DECISION_MADE:"+id {
		t.Fatalf("events %v, want one DECISION_MADE", got)
	}
	p := payloadOf(t, w.eventsOf(t, "DECISION_MADE")[0])
	if codes, ok := p["reason_codes"].([]any); !ok || len(codes) != 1 || codes[0] != "WRITES_DISABLED" || p["decision_outcome"] != "UNKNOWN" {
		t.Errorf("DECISION_MADE holds %v, want UNKNOWN for WRITES_DISABLED alone", p)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant`); n != 0 {
		t.Errorf("%d grants", n)
	}
	for name, r := range map[string]recorder.Request{"no turn": gateRequest(t, decide.T3WritesEnabled, "", ""), "no principal": gateRequest(t, decide.T3WritesEnabled, turnB, "")} {
		if _, err := w.write(t, r, true); err == nil {
			t.Errorf("%s: stored", name)
		}
	}
}
