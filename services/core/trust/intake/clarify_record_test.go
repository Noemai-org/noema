package intake

// A803 items 2 to 5 (interim, relayed; A795, A786, A563; REQ-AMB-004, REQ-AMB-006, REQ-TRU-001; INV-12, INV-16, INV-21, EC-E16): a CLARIFY the evaluation accepted is recorded through the
// Recorder, early (before the evidence and the policy), with the facts of its question taken from the Record and the pack: the round is the number of earlier CLARIFICATION_REQUESTED for the
// same intent and slot plus one and never above the ceiling, the candidate set and its version come from the set the Candidates adapter recorded, the slot is the first missing required slot
// in the pack's declaration order, and the expiry is the pack's. A fact it cannot get ends in UNKNOWN and records nothing. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

const (
	clTurn   = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b50"
	clSet    = "cns_synth0001"
	clCorr   = "corr_synth0001"
	clNow    = int64(1_700_000_100)
	clExpiry = 72 * time.Hour
)

type clarRecorder struct {
	reqs []RecordRequest
	res  RecordResult
	err  error
}

func (r *clarRecorder) Record(_ context.Context, q RecordRequest) (RecordResult, error) {
	r.reqs = append(r.reqs, q)
	return r.res, r.err
}

type clarFacts struct {
	asked      int
	version    int64
	expiry     time.Duration
	askedErr   error
	versionErr error
	expiryErr  error
	askedArgs  []string
	setArgs    []string
	setCalls   int
	next       int64 // the version of a set this decision records (AMB-02)
	nextErr    error
	nextArgs   []string
}

func (c *clarFacts) Asked(_ context.Context, tenantID, correlationID, slot string) (int, error) {
	c.askedArgs = append(c.askedArgs, tenantID+"/"+correlationID+"/"+slot)
	return c.asked, c.askedErr
}

func (c *clarFacts) SetVersion(_ context.Context, tenantID, correlationID, setID string) (int64, error) {
	c.setCalls++
	c.setArgs = append(c.setArgs, tenantID+"/"+correlationID+"/"+setID)
	return c.version, c.versionErr
}

func (c *clarFacts) Expiry(context.Context, string, string) (time.Duration, error) {
	return c.expiry, c.expiryErr
}

func newClarFacts() *clarFacts { return &clarFacts{version: 2, expiry: clExpiry} }

// clarEval is an evaluation of an intent whose counterparty slot is ambiguous, with two candidates above the floor, a Recorder that answers a decision ID and the facts given.
func clarEval(t *testing.T, cf *clarFacts, order []string) (*evaluation, *clarRecorder) {
	t.Helper()
	f := newFake()
	f.cands.SetID = clSet
	e := newEval(t, ambiguousView(), f, nil)
	rec := &clarRecorder{res: RecordResult{DecisionID: "dec_synth0009"}}
	e.svc.Ports.Recorder = rec
	e.svc.Clarifications = cf
	e.intent.CorrelationID, e.intent.IntentHash, e.intent.SlotOrder = clCorr, tHash, order
	e.now, e.req.TurnID = clNow, clTurn
	return e, rec
}

func runT7(t *testing.T, e *evaluation) Result {
	t.Helper()
	var steps decide.Steps
	for i := range steps {
		steps[i] = func(context.Context) decide.StepResult { return decide.Continue() }
	}
	steps[decide.T7TargetResolution-1] = e.t7
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return e.run(c, steps)
}

func unknownAndUnrecorded(t *testing.T, name string, res Result, rec *clarRecorder) {
	t.Helper()
	if res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" || len(rec.reqs) != 0 {
		t.Errorf("%s: %s, ID %q, Record called %d times; want UNKNOWN, no ID and nothing recorded", name, res.Decision.Outcome(), res.DecisionID, len(rec.reqs))
	}
}

func TestA803ACandidateSetClarifyIsRecordedEarlyWithTheFactsOfItsQuestion(t *testing.T) { // A803 items 2 to 4, REQ-AMB-004, EC-E16
	cf := newClarFacts()
	e, rec := clarEval(t, cf, []string{"amount", "counterparty"})
	res := runT7(t, e)
	if res.Decision.Outcome() != decide.Clarify || res.DecisionID != "dec_synth0009" || len(res.GrantIDs) != 0 {
		t.Fatalf("%s ID %q, want the recorded CLARIFY and no grant", res.Decision.Outcome(), res.DecisionID)
	}
	if len(rec.reqs) != 1 {
		t.Fatalf("Record called %d times, want once", len(rec.reqs))
	}
	r := rec.reqs[0]
	want := NewClarification{Slot: "counterparty", CandidateSetID: clSet, CandidateSetVersion: 2, ExpiresAt: clNow + int64(clExpiry/time.Second), Round: 1,
		OfferedRefs: []string{"syn.thing:TX4411", "syn.thing:TX88213"}} // A2318: the resource behind each option, in the order shown
	if r.Clarification == nil || !reflect.DeepEqual(*r.Clarification, want) {
		t.Errorf("clarification %+v, want %+v", r.Clarification, want)
	}
	if r.TurnID != clTurn || r.PrincipalID != tPrincipal || len(r.Steps) != 0 || r.PlanHash != "" || r.ConfirmationRequest != nil {
		t.Errorf("record request %+v: want the turn, the principal, no step, no plan and no request", r)
	}
	if cf.askedArgs[0] != t7Tenant+"/"+clCorr+"/counterparty" || cf.setArgs[0] != t7Tenant+"/"+clCorr+"/"+clSet {
		t.Errorf("history asked %v %v, want the session's tenant, the intent's correlation, the slot and the set", cf.askedArgs, cf.setArgs)
	}
}

func TestA803TheRoundIsOnePlusTheEarlierQuestionsOfTheSlotAndNeverAboveTheCeiling(t *testing.T) { // A803 item 3, A795
	for asked, round := range map[int]int{0: 1, 1: 2} {
		cf := newClarFacts()
		cf.asked = asked
		e, rec := clarEval(t, cf, []string{"counterparty"})
		res := runT7(t, e)
		if res.Decision.Outcome() != decide.Clarify || len(rec.reqs) != 1 || rec.reqs[0].Clarification.Round != round {
			t.Errorf("asked %d: %s, %d records; want a CLARIFY of round %d", asked, res.Decision.Outcome(), len(rec.reqs), round)
		}
	}
}

// A814 item 2 (interim, relayed; PERD 18: "maximum 2 rounds per slot reached: ESCALATE (handoff)"): a slot asked about the most times it may be is not asked again. The evaluation reaches an
// ESCALATE with the core reason ROUNDS_EXHAUSTED before the round check, and records it like every early ESCALATE (null basis, keyed by the turn and the principal, no clarification facts).
func TestA814ASlotAskedTheMostTimesIsEscalatedWithRoundsExhaustedAndRecorded(t *testing.T) {
	cf := newClarFacts()
	cf.asked = ceilings.MaxClarificationRounds
	e, rec := clarEval(t, cf, []string{"counterparty"})
	res := runT7(t, e)
	if res.Decision.Outcome() != decide.Escalate || res.DecisionID != "dec_synth0009" {
		t.Fatalf("%s ID %q; want the recorded ESCALATE", res.Decision.Outcome(), res.DecisionID)
	}
	if codes := res.Decision.Reasons(); len(codes) != 1 || codes[0].String() != "ROUNDS_EXHAUSTED" {
		t.Errorf("reason codes %v; want ROUNDS_EXHAUSTED alone", codes)
	}
	if len(rec.reqs) != 1 || rec.reqs[0].Clarification != nil || rec.reqs[0].TurnID != clTurn || rec.reqs[0].Decision.Outcome() != decide.Escalate {
		t.Errorf("record requests %+v; want one early ESCALATE keyed by the turn and carrying no clarification", rec.reqs)
	}
}

func TestA814AnEscalateThatTheRecorderRefusesIsUnknownAndUnrecorded(t *testing.T) { // EC-E16: never an ESCALATE nobody recorded
	cf := newClarFacts()
	cf.asked = ceilings.MaxClarificationRounds
	e, rec := clarEval(t, cf, []string{"counterparty"})
	rec.err = errors.New("synthetic")
	res := runT7(t, e)
	if res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
		t.Errorf("%s ID %q; want UNKNOWN and no ID", res.Decision.Outcome(), res.DecisionID)
	}
}

func TestA803TheSlotIsTheFirstMissingRequiredSlotInDeclarationOrderNotAlphabetical(t *testing.T) { // A803 item 4
	f := newFake()
	f.cands.SetID = clSet
	v := ambiguousView()
	v.RequiredSlots["zeta"], v.RequiredSlots["alpha"] = decide.SlotAbsent, decide.SlotUnresolved
	e := newEval(t, v, f, nil)
	rec := &clarRecorder{res: RecordResult{DecisionID: "dec_synth0009"}}
	e.svc.Ports.Recorder, e.svc.Clarifications = rec, newClarFacts()
	e.intent.CorrelationID, e.intent.IntentHash, e.intent.SlotOrder = clCorr, tHash, []string{"amount", "zeta", "alpha", "counterparty"}
	e.now, e.req.TurnID = clNow, clTurn
	runT7(t, e)
	if len(rec.reqs) != 1 || rec.reqs[0].Clarification.Slot != "zeta" {
		t.Fatalf("records %+v, want the question about zeta, the first unresolved slot of the declared order (amount is resolved)", rec.reqs)
	}
}

func TestA803ACandidateSetClarifyWithNoSlotOrderOrNoSetOrNoTurnIsUnknownAndUnrecorded(t *testing.T) {
	e, rec := clarEval(t, newClarFacts(), nil)
	unknownAndUnrecorded(t, "no declared slot order", runT7(t, e), rec)

	e, rec = clarEval(t, newClarFacts(), []string{"amount"})
	unknownAndUnrecorded(t, "every declared slot resolved", runT7(t, e), rec)

	e, rec = clarEval(t, newClarFacts(), []string{"counterparty"})
	f := newFake() // the Candidates adapter recorded no set
	e.svc.Ports.Candidates = f
	unknownAndUnrecorded(t, "no candidate set", runT7(t, e), rec)

	e, rec = clarEval(t, newClarFacts(), []string{"counterparty"})
	e.req.TurnID = ""
	unknownAndUnrecorded(t, "no turn", runT7(t, e), rec)
}

func TestA803AFactThatCannotBeReadOrIsNotUsableIsUnknownAndUnrecorded(t *testing.T) { // INV-16, A803
	for name, tweak := range map[string]func(*clarFacts){
		"the history cannot be read":     func(c *clarFacts) { c.askedErr = errFake },
		"the set version cannot be read": func(c *clarFacts) { c.versionErr = errFake },
		"a set version below one":        func(c *clarFacts) { c.version = 0 },
		"the expiry cannot be read":      func(c *clarFacts) { c.expiryErr = errFake },
		"a zero expiry":                  func(c *clarFacts) { c.expiry = 0 },
		"a negative asked count":         func(c *clarFacts) { c.asked = -1 },
	} {
		cf := newClarFacts()
		tweak(cf)
		e, rec := clarEval(t, cf, []string{"counterparty"})
		unknownAndUnrecorded(t, name, runT7(t, e), rec)
	}
}

func TestA803ARecorderThatFailsOrAnswersWhatAClarifyCannotBeIsUnknown(t *testing.T) {
	e, rec := clarEval(t, newClarFacts(), []string{"counterparty"})
	rec.err = errFake
	if res := runT7(t, e); res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
		t.Errorf("a Record failure: %s ID %q, want UNKNOWN and no ID", res.Decision.Outcome(), res.DecisionID)
	}
	for name, ans := range map[string]RecordResult{"no ID": {}, "a grant": {DecisionID: "dec_synth0009", GrantIDs: []string{"grt_synth0001"}}, "a request": {DecisionID: "dec_synth0009", ConfirmationRequestID: "cfr_synth0001"}} {
		e, rec := clarEval(t, newClarFacts(), []string{"counterparty"})
		rec.res = ans
		if res := runT7(t, e); res.Decision.Outcome() != decide.Unknown || res.DecisionID != "" {
			t.Errorf("%s: %s ID %q, want UNKNOWN and no ID", name, res.Decision.Outcome(), res.DecisionID)
		}
	}
}

func TestA803AServiceWithNoClarificationFactsReturnsTheClarifyUnrecordedAsBefore(t *testing.T) {
	e, rec := clarEval(t, nil, []string{"counterparty"})
	e.svc.Clarifications = nil
	res := runT7(t, e)
	if res.Decision.Outcome() != decide.Clarify || res.DecisionID != "" || len(rec.reqs) != 0 {
		t.Errorf("%s ID %q, %d records; want the CLARIFY returned and nothing recorded", res.Decision.Outcome(), res.DecisionID, len(rec.reqs))
	}
}

func TestA803ASlotClarifyCarriesNeitherASetNorAVersion(t *testing.T) { // A803 item 2
	cf := newClarFacts()
	e, rec := clarEval(t, cf, []string{"amount", "counterparty"})
	var steps decide.Steps
	for i := range steps {
		steps[i] = func(context.Context) decide.StepResult { return decide.Continue() }
	}
	steps[decide.T7TargetResolution-1] = func(context.Context) decide.StepResult {
		adm, err := e.admit()
		if err != nil {
			return decide.FailStep(err)
		}
		u, _ := adm.Unresolved()
		reason, err := decide.Pack("fin", "fin.reason.slot_missing")
		if err != nil {
			return decide.FailStep(err)
		}
		return stopWith(u.Clarify(decide.Clarification{Mode: decide.ModeSlot, QuestionKey: "fin.q.when_was_it"}, reason))
	}
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	res := e.run(c, steps)
	if res.Decision.Outcome() != decide.Clarify || len(rec.reqs) != 1 {
		t.Fatalf("%s, %d records; want one recorded SLOT CLARIFY", res.Decision.Outcome(), len(rec.reqs))
	}
	want := NewClarification{Slot: "counterparty", ExpiresAt: clNow + int64(clExpiry/time.Second), Round: 1}
	if got := rec.reqs[0].Clarification; got == nil || !reflect.DeepEqual(*got, want) || cf.setCalls != 0 {
		t.Errorf("clarification %+v, set version read %d times; want %+v and no set read", got, cf.setCalls, want)
	}
}

// A2318 (REQ-AUD-003, SoT 38.3): a question whose option has no known resource is not asked, because the Record could not say what it showed. It is UNKNOWN and never a question that disclosed nothing.
func TestA2318AQuestionWithAnOptionOfNoKnownResourceIsUnknownAndUnrecorded(t *testing.T) {
	for name, refs := range map[string]map[string]string{"no references": nil, "one is missing": {"cand_a": "syn.thing:TX4411"}, "one is empty": {"cand_a": "syn.thing:TX4411", "cand_b": ""}} {
		e, rec := clarEval(t, newClarFacts(), []string{"counterparty"})
		f := newFake()
		f.cands.SetID, f.cands.Refs = clSet, refs
		e.svc.Ports.Candidates = f
		res := runT7(t, e)
		unknownAndUnrecorded(t, name, res, rec)
		if res.FailedBecause != "CLARIFY_FACTS" {
			t.Errorf("%s: failed because %q", name, res.FailedBecause)
		}
	}
}

// A2318: a candidate below the floor is not shown, so its resource is not named.
func TestA2318OnlyTheResourcesOfTheOptionsAreNamed(t *testing.T) {
	e, rec := clarEval(t, newClarFacts(), []string{"counterparty"})
	f := newFake()
	f.cands.SetID = clSet
	f.cands.Ranked = append(f.cands.Ranked, cand("cand_c", 10, "Transfer C", "10:00"))
	f.cands.Refs["cand_c"] = "syn.thing:TX9999"
	e.svc.Ports.Candidates = f
	if res := runT7(t, e); res.Decision.Outcome() != decide.Clarify || len(rec.reqs) != 1 {
		t.Fatalf("%s, %d records", res.Decision.Outcome(), len(rec.reqs))
	}
	if got := rec.reqs[0].Clarification.OfferedRefs; !reflect.DeepEqual(got, []string{"syn.thing:TX4411", "syn.thing:TX88213"}) {
		t.Errorf("offered %v", got)
	}
}
