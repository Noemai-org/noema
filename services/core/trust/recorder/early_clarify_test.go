package recorder_test

// A803, A795 (interim, relayed; A581, A590; REQ-AMB-004, REQ-TRU-001; INV-03, INV-21, EC-E16): a CLARIFY reached before the evidence and the policy were evaluated (T7) has an incomplete
// basis. The Writer records it in the null-basis form keyed by the turn and the verified principal, as an early ESCALATE or REJECT, together with its clarification and its
// CLARIFICATION_REQUESTED event, with no step and no grant. A replay of the same turn returns the stored decision and writes no second event. Real PostgreSQL (migration 0045 holds the key's
// CHECK). All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func earlyClarifyRequest(t *testing.T, turn, principal string, facts *recorder.NewClarification) recorder.Request {
	t.Helper()
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	reason, err := decide.Core("AMBIGUOUS_COUNTERPARTY")
	if err != nil {
		t.Fatal(err)
	}
	d, err := unresolved(t).Clarify(optionsQuestion(), reason)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	r := request(t, d, b)
	r.TurnID, r.TurnPrincipalID, r.Clarification = turn, principal, facts
	return r
}

func (w *world) earlyClarifyRows(t *testing.T) int {
	return w.count(t, `SELECT count(*) FROM decision_record WHERE outcome = 'CLARIFY' AND jsonb_typeof(json -> 'evidence_snapshot_id') = 'null'
		AND jsonb_typeof(json -> 'policy_version') = 'null' AND jsonb_typeof(json -> 'evidence_freshness') = 'null'`)
}

func TestAnEarlyClarifyIsRecordedWithTheBasisNullTheTurnAndItsQuestion(t *testing.T) { // A803, A795, EC-E16, INV-03
	w := newWorld(t)
	res, err := w.write(t, earlyClarifyRequest(t, turnA, principalA, optionFacts()), true)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	rec := res.Record
	if rec.Outcome != contracts.EnumsV1DecisionOutcomeCLARIFY || rec.EvidenceSnapshotId != nil || rec.PolicyVersion != nil || rec.EvidenceFreshness != nil || rec.Clarification == nil || len(res.Grants) != 0 {
		t.Fatalf("record %+v grants %d: want a CLARIFY with the basis null, its clarification and no grant", rec, len(res.Grants))
	}
	if n := w.earlyClarifyRows(t); n != 1 {
		t.Errorf("%d stored early CLARIFY rows, want 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record WHERE turn_id = '`+turnA+`' AND principal_id = '`+principalA+`' AND outcome = 'CLARIFY'`); n != 1 {
		t.Errorf("%d rows name the turn and the principal, want 1", n)
	}
	ev := w.events(t)
	if len(ev) != 2 || !strings.HasPrefix(ev[0], "DECISION_MADE:") || ev[1] != "CLARIFICATION_REQUESTED:"+res.ClarificationID {
		t.Errorf("events %v, want DECISION_MADE then CLARIFICATION_REQUESTED of the id", ev)
	}
}

func TestAReplayOfTheSameTurnReturnsTheStoredEarlyClarifyAndWritesNoSecondQuestion(t *testing.T) { // A186, INV-21
	w := newWorld(t)
	first, err := w.write(t, earlyClarifyRequest(t, turnA, principalA, optionFacts()), true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.write(t, earlyClarifyRequest(t, turnA, principalA, optionFacts()), true)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if again.Record.DecisionId != first.Record.DecisionId || again.ClarificationID != "" {
		t.Errorf("the replay returned %s with clarification %q, want the stored %s and no new question", again.Record.DecisionId, again.ClarificationID, first.Record.DecisionId)
	}
	if n, ev := w.earlyClarifyRows(t), w.events(t); n != 1 || len(ev) != 2 {
		t.Errorf("%d rows and events %v after a replay, want 1 and the two of the first write", n, ev)
	}
}

func TestAnEarlyClarifyWithoutItsFactsOrItsKeyIsRefusedAndWritesNothing(t *testing.T) { // A795, A581, A590
	for name, r := range map[string]recorder.Request{
		"no facts":              earlyClarifyRequest(t, turnA, principalA, nil),
		"no turn":               earlyClarifyRequest(t, "", principalA, optionFacts()),
		"an upper-case turn":    earlyClarifyRequest(t, strings.ToUpper(turnA), principalA, optionFacts()),
		"no principal":          earlyClarifyRequest(t, turnA, "", optionFacts()),
		"a malformed principal": earlyClarifyRequest(t, turnA, "88213", optionFacts()),
	} {
		w := newWorld(t)
		if _, err := w.write(t, r, true); err == nil {
			t.Errorf("%s: no error", name)
		}
		w.nothingRemains(t, name)
	}
}

// REQ-AMB-006, INV-21 (migration 0085): a second turn that read the history before the first was written asks the same round of the slot. It is refused and nothing of it is left; the next round is taken.
func TestTheSameRoundOfASlotIsAskedOnceInAConversation(t *testing.T) {
	w := newWorld(t)
	if _, err := w.write(t, earlyClarifyRequest(t, turnA, principalA, optionFacts()), true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.write(t, earlyClarifyRequest(t, turnB, principalA, optionFacts()), true); !errors.Is(err, recorder.ErrRoundAsked) {
		t.Errorf("the same round again: %v, want ErrRoundAsked", err)
	}
	if n, ev := w.earlyClarifyRows(t), w.events(t); n != 1 || len(ev) != 2 {
		t.Errorf("%d rows and events %v, want the first question's only", n, ev)
	}
	next := optionFacts()
	next.Round = 2
	if _, err := w.write(t, earlyClarifyRequest(t, turnB, principalA, next), true); err != nil {
		t.Errorf("the next round: %v", err)
	}
}
