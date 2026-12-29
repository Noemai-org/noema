package recorder_test

// TRU-02 (A563, A786, A591; interim, relayed; REQ-AMB-004, REQ-TRU-001, REQ-TRU-008; INV-16, INV-21): the Writer writes a CLARIFY. The decision carries the clarification (clarification.v1)
// the question and the caller's facts make: the writer mints the clr_ ID, the record and the CLARIFICATION_REQUESTED event commit with DECISION_MADE or not at all, and a retry of the
// same input returns the stored decision with the same ID and writes no second event. Real PostgreSQL. All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func unresolved(t *testing.T) decide.UnresolvedIntent {
	t.Helper()
	u, ok := decide.Admit(decide.IntentView{Version: 2, MaterialFlags: []string{"X"}}).Unresolved()
	if !ok {
		t.Fatal("not unresolved")
	}
	return u
}

func optionsQuestion() decide.Clarification {
	return decide.Clarification{Mode: decide.ModeOptions, QuestionKey: "fin.q.which_transaction", AllowNone: true,
		Options: []decide.Option{{ID: "opt_a", Label: "Lunch, card ending 4321", CandidateID: "tx_a"}, {ID: "opt_b", Label: "Taxi, card ending 8765", CandidateID: "tx_b"}}}
}

func clarifyRequest(t *testing.T, q decide.Clarification, facts *recorder.NewClarification) recorder.Request {
	t.Helper()
	reason, err := decide.Core("AMBIGUOUS_COUNTERPARTY")
	if err != nil {
		t.Fatal(err)
	}
	d, err := unresolved(t).Clarify(q, reason)
	if err != nil {
		t.Fatal(err)
	}
	b := evaluated(t)
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	r := request(t, d, b)
	r.Clarification = facts
	return r
}

func slotRequest(t *testing.T, facts *recorder.NewClarification) recorder.Request {
	t.Helper()
	reason, err := decide.Pack("fin", "fin.reason.slot_missing")
	if err != nil {
		t.Fatal(err)
	}
	d, err := unresolved(t).Clarify(decide.Clarification{Mode: decide.ModeSlot, QuestionKey: "fin.q.when_was_it"}, reason)
	if err != nil {
		t.Fatal(err)
	}
	b := evaluated(t)
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	r := request(t, d, b)
	r.Clarification = facts
	return r
}

func optionFacts() *recorder.NewClarification {
	return &recorder.NewClarification{Slot: "subject_resource", CandidateSetID: "cns_01ABC", CandidateSetVersion: 1, ExpiresAt: epoch.Unix() + 300, Round: 1, OfferedRefs: []string{"test.transaction:TX4411", "test.transaction:TX88213"}}
}

func slotFacts() *recorder.NewClarification {
	return &recorder.NewClarification{Slot: "time_window", ExpiresAt: epoch.Unix() + 300, Round: 1}
}

func TestAClarifyIsWrittenWithItsQuestionAndAMintedID(t *testing.T) { // REQ-AMB-004, REQ-TRU-001
	w := newWorld(t)
	res, err := w.write(t, clarifyRequest(t, optionsQuestion(), optionFacts()), true)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	c := res.Record.Clarification
	if res.Record.Outcome != contracts.EnumsV1DecisionOutcomeCLARIFY || c == nil || !strings.HasPrefix(string(c.ClarificationId), "clr_") || res.ClarificationID != string(c.ClarificationId) {
		t.Fatalf("record %+v, id %q: want a CLARIFY with a minted clr_ id", res.Record, res.ClarificationID)
	}
	if string(c.Slot) != "subject_resource" || c.QuestionKey != "fin.q.which_transaction" || c.Round != 1 || c.Options == nil || len(*c.Options) != 2 || c.AllowNone == nil || !*c.AllowNone || c.NoneOptionId == nil ||
		c.CandidateSetId == nil || string(*c.CandidateSetId) != "cns_01ABC" {
		t.Errorf("clarification %+v does not carry the question and the caller's facts", c)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record WHERE outcome = 'CLARIFY' AND json -> 'clarification' ->> 'clarification_id' = '`+res.ClarificationID+`'`); n != 1 {
		t.Errorf("%d stored CLARIFY rows with the id, want 1", n)
	}
	ev := w.events(t)
	if len(ev) != 3 || !strings.HasPrefix(ev[0], "POLICY_EVALUATED:") || !strings.HasPrefix(ev[1], "DECISION_MADE:") || ev[2] != "CLARIFICATION_REQUESTED:"+res.ClarificationID {
		t.Errorf("events %v, want POLICY_EVALUATED, DECISION_MADE then CLARIFICATION_REQUESTED of the id", ev)
	}
}

func TestASlotClarifyAsksForOneSlotAndOffersNothing(t *testing.T) { // A563, A582, A593
	w := newWorld(t)
	res, err := w.write(t, slotRequest(t, slotFacts()), true)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	c := res.Record.Clarification
	if c == nil || c.Mode == nil || *c.Mode != contracts.ClarificationV1ModeSLOT || string(c.Slot) != "time_window" || c.QuestionKey != "fin.q.when_was_it" ||
		(c.Options != nil && len(*c.Options) != 0) || c.AllowNone != nil || c.NoneOptionId != nil || c.CandidateSetId != nil || c.Attribute != nil {
		t.Fatalf("clarification %+v: want SLOT mode, the slot, the template key, no options, no none option, no candidate set", c)
	}
}

func TestAClarifyNeedsItsFactsAndOnlyAClarifyMayCarryThem(t *testing.T) {
	w := newWorld(t)
	past := optionFacts()
	past.ExpiresAt = epoch.Unix() - 1
	round3 := optionFacts()
	round3.Round = 3
	badSlot := optionFacts()
	badSlot.Slot = "Not A Slot"
	noSet := optionFacts()
	noSet.CandidateSetID, noSet.CandidateSetVersion = "", 0
	noRefs, oneRef, badRef := optionFacts(), optionFacts(), optionFacts()
	noRefs.OfferedRefs, oneRef.OfferedRefs, badRef.OfferedRefs = nil, oneRef.OfferedRefs[:1], []string{"test.transaction:TX4411", "TX 88213"}
	slotWithRef := slotFacts()
	slotWithRef.OfferedRefs = []string{"test.transaction:TX4411"}
	slotWithSet := slotFacts()
	slotWithSet.CandidateSetID, slotWithSet.CandidateSetVersion = "cns_01ABC", 1
	for name, r := range map[string]recorder.Request{
		"no facts":                      clarifyRequest(t, optionsQuestion(), nil),
		"an expiry in the past":         clarifyRequest(t, optionsQuestion(), past),
		"a third round":                 clarifyRequest(t, optionsQuestion(), round3),
		"a slot out of shape":           clarifyRequest(t, optionsQuestion(), badSlot),
		"options with no candidate set": clarifyRequest(t, optionsQuestion(), noSet),
		"a slot question with a set":    slotRequest(t, slotWithSet),
		"options with no resource":      clarifyRequest(t, optionsQuestion(), noRefs), // A2318
		"an option with no resource":    clarifyRequest(t, optionsQuestion(), oneRef),
		"an option of no reference":     clarifyRequest(t, optionsQuestion(), badRef),
		"a slot question with a ref":    slotRequest(t, slotWithRef),
		"facts on an ALLOW": func() recorder.Request {
			r := request(t, decision(t, decide.Allow, evaluated(t)), evaluated(t))
			r.Clarification = optionFacts()
			return r
		}(),
	} {
		if _, err := w.write(t, r, true); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: error %v; want ErrRequest", name, err)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record`); n != 0 {
		t.Errorf("%d decision rows after the refusals, want none", n)
	}
}

func TestARetryOfAClarifyReturnsTheStoredQuestionAndWritesNoSecondEvent(t *testing.T) { // A186, INV-21
	w := newWorld(t)
	first, err := w.write(t, clarifyRequest(t, optionsQuestion(), optionFacts()), true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.write(t, clarifyRequest(t, optionsQuestion(), optionFacts()), true)
	if err != nil {
		t.Fatal(err)
	}
	if again.Record.Clarification == nil || again.Record.Clarification.ClarificationId != first.Record.Clarification.ClarificationId || again.ClarificationID != "" {
		t.Errorf("retry %+v: want the stored question with the same id and no new id", again.Record.Clarification)
	}
	if ev := w.events(t); len(ev) != 3 {
		t.Errorf("events %v after a retry; want the three of the first write", ev)
	}
}

func TestAClarifyWriteThatRollsBackLeavesNothing(t *testing.T) { // EC-E16
	w := newWorld(t)
	if _, err := w.write(t, clarifyRequest(t, optionsQuestion(), optionFacts()), false); err != nil {
		t.Fatal(err)
	}
	w.nothingRemains(t, "a rolled back CLARIFY")
}

// A2318 (REQ-AUD-003, REQ-SEC-003, SoT 38.3): the event of a question names the resource behind each option that was shown, masked to its last four digits, and an empty list for a question that shows
// none. The Record's guard is not changed for it: a longer digit run never reaches the event.
func TestAQuestionNamesTheResourcesItShowedMasked(t *testing.T) {
	for want, r := range map[string]recorder.Request{
		`["test.transaction:TX4411", "test.transaction:TX*8213"]`: clarifyRequest(t, optionsQuestion(), optionFacts()),
		`[]`: slotRequest(t, slotFacts()),
	} {
		w := newWorld(t) // each its own: a second write for the same input returns the stored decision (A186)
		res, err := w.write(t, r, true)
		if err != nil {
			t.Fatal(err)
		}
		if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'CLARIFICATION_REQUESTED' AND object_ref = '`+res.ClarificationID+`' AND payload -> 'offered_refs' = '`+want+`'::jsonb`); n != 1 {
			t.Errorf("%d events name %s, want 1", n, want)
		}
	}
}

// CON-03 (A2224(b), A2381; REQ-SEC-003, REQ-AMB-004): the question is checked against clarification.v2, whose option labels hold the shared digit guard: digits of another script, five digits
// across separators and ten digits joined by commas are refused before anything is written, which clarification.v1 let through.
func TestAClarifyWhoseLabelBreaksTheSharedDigitGuardIsRefusedAndNothingIsWritten(t *testing.T) {
	w := newWorld(t)
	for name, label := range map[string]string{
		"digits of another script":  "Lunch, ref \u0662\u0661\u0664\u0664\u0665",
		"five digits across a dash": "Lunch, ref 12-34-5",
		"ten digits and commas":     "Lunch, total 1,234,567,890",
	} {
		q := optionsQuestion()
		q.Options = append([]decide.Option(nil), q.Options...)
		q.Options[0].Label = label
		if _, err := w.write(t, clarifyRequest(t, q, optionFacts()), true); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: error %v; want ErrRequest", name, err)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM decision_record`); n != 0 {
		t.Errorf("%d records written for refused questions; want none", n)
	}
	q := optionsQuestion()
	q.Options = append([]decide.Option(nil), q.Options...)
	q.Options[0].Label = "Lunch, NGN 20,000,000 at 07:12, card ending 4321"
	if _, err := w.write(t, clarifyRequest(t, q, optionFacts()), true); err != nil {
		t.Errorf("a label inside the guard was refused: %v", err)
	}
}
