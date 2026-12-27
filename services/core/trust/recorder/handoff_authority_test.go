package recorder_test

// REQ-TRU-010, INV-25, INV-03 (TRU-10; A2309): no decision rests on a handoff. An ESCALATE has no step and no grant, a decision made after one stands on its own basis, and nothing written now
// links to one. Real PostgreSQL. A refused request writes nothing, so these tests COMMIT after a refusal: a leftover row or event would survive and be counted. All data is SYNTHETIC.

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

const capOther = "x.cap.some_other_write"

func stepFor(t *testing.T, capabilityID string, planStep int) grants.Step {
	t.Helper()
	s := step(t)
	p, err := recordPermit(capabilityID)
	if err != nil {
		t.Fatal(err)
	}
	s.CapabilityID, s.Permission, s.PlanStep = capabilityID, p, int64(planStep)
	return s
}

// seq makes each action request a distinct input (A186: one decision per full input tuple).
var seq atomic.Int64

// h2 is a distinct intent hash for each n, so that two requests are two inputs (A186).
func h2(n int) contracts.CommonV1Hash { return contracts.CommonV1Hash(fmt.Sprintf("sha256:%064x", n)) }

func recordPermit(capabilityID string) (reconcile.Permission, error) {
	return reconcile.NewFreezeGate(nil).PermitTarget(false, capabilityID, target)
}

type counts struct{ records, grants, events, spends int }

func (w *world) counts(t testing.TB) counts {
	t.Helper()
	q := func(s string) int {
		var n int
		if err := w.admin.QueryRow(ctx(t), s).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	return counts{q(`SELECT count(*) FROM decision_record`), q(`SELECT count(*) FROM decision_grant`), q(`SELECT count(*) FROM record_event`), q(`SELECT count(*) FROM confirmation_spend`)}
}

// writeAndCommit commits whatever the Write left, also after a refusal: a refusal must have written nothing, so there is nothing to lose by committing it.
func (w *world) writeAndCommit(t testing.TB, r recorder.Request) (recorder.Result, error) {
	t.Helper()
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	res, werr := w.w.Write(ctx(t), tx, r)
	if cerr := tx.Commit(ctx(t)); cerr != nil && werr == nil {
		t.Fatal(cerr)
	}
	return res, werr
}

// handoff writes an ESCALATE decision (no steps) for the intent hash n and returns its decision ID.
func (w *world) handoff(t *testing.T, n int) string {
	t.Helper()
	b := evaluated(t)
	r := request(t, decision(t, decide.Escalate, b), b)
	r.IntentHash = h2(n)
	res, err := w.writeAndCommit(t, r)
	if err != nil || res.Record.Outcome != "ESCALATE" {
		t.Fatalf("the handoff: %+v %v", res, err)
	}
	return string(res.Record.DecisionId)
}

// intentOf is the intent hash and the intent ID of a stored decision. The administrator reads the row, whatever tenant it is in.
func (w *world) intentOf(t *testing.T, decisionID string) (contracts.CommonV1Hash, string, bool) {
	t.Helper()
	var hash, intent string
	err := w.admin.QueryRow(ctx(t), `SELECT intent_hash, json ->> 'intent_id' FROM decision_record WHERE decision_id = $1`, decisionID).Scan(&hash, &intent)
	if err != nil {
		return "", "", false
	}
	return contracts.CommonV1Hash(hash), intent, true
}

// action is a decision on an input of its own (A186): its own intent hash and its own sealed snapshot.
func (w *world) action(t *testing.T, o decide.Outcome, capabilities ...string) recorder.Request {
	t.Helper()
	n := int(seq.Add(1))
	b := evaluatedWith(t, fmt.Sprintf("evs_%d", 1000+n), "3.1")
	var steps []grants.Step
	for i, c := range capabilities {
		steps = append(steps, stepFor(t, c, i+1))
	}
	r := request(t, decision(t, o, b), b, steps...)
	r.IntentHash = h2(n + 1000)
	return r
}

// after is the same for the intent of a stored decision: the intent evaluated again, against another sealed snapshot.
func (w *world) after(t *testing.T, decisionID string, o decide.Outcome, capabilities ...string) recorder.Request {
	t.Helper()
	r := w.action(t, o, capabilities...)
	hash, intent, ok := w.intentOf(t, decisionID)
	if !ok {
		t.Fatalf("no stored decision %s", decisionID)
	}
	r.IntentHash, r.IntentID = hash, intent
	return r
}

func (w *world) storedDisposition(t *testing.T, decisionID string) (string, bool) {
	t.Helper()
	var d *string
	if err := w.admin.QueryRow(ctx(t), `SELECT disposition_decision_id FROM decision_record WHERE decision_id = $1`, decisionID).Scan(&d); err != nil {
		t.Fatal(err)
	}
	if d == nil {
		return "", false
	}
	return *d, true
}

// A decision made after a handoff, on the same intent, is a decision of its own: it is written on its own basis, and neither the row, the signed record nor the event names the handoff.
func TestADecisionAfterAHandoffStandsOnItsOwnBasis(t *testing.T) {
	w := newWorld(t)
	handoff := w.handoff(t, 1)
	for _, c := range []struct {
		o    decide.Outcome
		caps []string
	}{{decide.Allow, []string{capability}}, {decide.Allow, nil}, {decide.Reject, nil}, {decide.Wait, nil}} {
		res, err := w.writeAndCommit(t, w.after(t, handoff, c.o, c.caps...))
		if err != nil || len(res.Grants) != len(c.caps) {
			t.Fatalf("%s %v: %+v %v; want it written with a grant for each step", c.o, c.caps, res, err)
		}
		if got, linked := w.storedDisposition(t, string(res.Record.DecisionId)); linked || res.Record.DispositionDecisionId.Set {
			t.Errorf("%s: the decision names %q as its handoff", c.o, got)
		}
	}
	for _, e := range w.eventsOf(t, "DECISION_MADE") {
		if p := payloadOf(t, e); p["disposition_decision_id"] != nil {
			t.Errorf("a DECISION_MADE names a handoff: %v", p)
		}
	}
}

// A stored record that names a handoff was written before A2309. It is history: the same input asked now is not answered with it, and nothing is written.
func TestAStoredDecisionThatFollowedAHandoffAnswersNoNewRequest(t *testing.T) {
	w := newWorld(t)
	handoff := w.handoff(t, 1)
	r := w.after(t, handoff, decide.Allow, capability)
	res, err := w.writeAndCommit(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := w.writeAndCommit(t, r); err != nil || again.Record.DecisionId != res.Record.DecisionId {
		t.Fatalf("a repeat of the decision: %+v %v; want the stored one", again, err)
	}
	if _, err := w.admin.Exec(ctx(t), `ALTER TABLE decision_record DISABLE TRIGGER ALL`); err != nil { // an earlier build wrote it so; the row is immutable
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE decision_record SET disposition_decision_id = $2, json = jsonb_set(json, '{disposition_decision_id}', to_jsonb($2::text)) WHERE decision_id = $1`, string(res.Record.DecisionId), handoff); err != nil {
		t.Fatal(err)
	}
	before := w.counts(t)
	if _, err := w.writeAndCommit(t, r); !errors.Is(err, recorder.ErrDecisionConflict) {
		t.Fatalf("got %v, want ErrDecisionConflict", err)
	}
	if after := w.counts(t); after != before {
		t.Errorf("the refusal changed the rows from %+v to %+v", before, after)
	}
}

// Over generated requests, before and after a handoff of the intent: only an ALLOW has grants, one for each step; every other outcome that carries a step is refused and writes nothing; and no
// row that is written names a handoff.
func TestPropertyOnlyAnAllowHasGrantsAndNoDecisionNamesAHandoff(t *testing.T) {
	w := newWorld(t)
	handoff := w.handoff(t, 1)
	rapid.Check(t, func(rt *rapid.T) {
		o := rapid.SampledFrom([]decide.Outcome{decide.Allow, decide.Reject, decide.Escalate, decide.Wait}).Draw(rt, "outcome")
		caps := rapid.SliceOfNDistinct(rapid.SampledFrom([]string{capability, capOther}), 0, 2, rapid.ID[string]).Draw(rt, "steps")
		r := w.action(t, o, caps...)
		if rapid.Bool().Draw(rt, "after the handoff") {
			r = w.after(t, handoff, o, caps...)
		}
		before := w.counts(t)
		res, err := w.writeAndCommit(t, r)
		after := w.counts(t)
		if o != decide.Allow && len(caps) > 0 {
			if !errors.Is(err, recorder.ErrGrantsNeedAllow) || after != before {
				rt.Fatalf("%s with %v: %v, rows from %+v to %+v; want ErrGrantsNeedAllow and nothing written", o, caps, err, before, after)
			}
			return
		}
		if err != nil || len(res.Grants) != len(caps) || after.records != before.records+1 || after.grants != before.grants+len(caps) {
			rt.Fatalf("%s with %v: %+v %v, rows from %+v to %+v", o, caps, res, err, before, after)
		}
		if _, linked := w.storedDisposition(t, string(res.Record.DecisionId)); linked {
			rt.Fatalf("%s with %v names a handoff", o, caps)
		}
	})
}
