package orchestrator_test

// AMB-02 (REQ-AMB-002, REQ-AMB-004, REQ-AMB-006, REQ-TRU-001, US-02, US-11; STM-01; INV-03, INV-06, INV-12, INV-19, INV-25, EC-E16): an intent that is not resolved goes to Trust with no evidence.
// Only what Trust answers moves the investigation. Every identifier is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// openTrust answers one decision and keeps what it was asked with.
type openTrust struct {
	*fakes
	intent   string
	evidence []orchestrator.EvidenceRef
}

func (o *openTrust) Decide(ctx context.Context, s orchestrator.Session, intentRef string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	o.intent, o.evidence = intentRef, append(o.evidence, e)
	return o.fakes.Decide(ctx, s, intentRef, e)
}

// unresolvedRuns are the runs a person's message can take, over the same ports, each with its escalation port.
func unresolvedRuns(t *testing.T, f *fakes, e *escPort) (map[string]func() (orchestrator.Result, error), *openTrust) {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	f.interp = orchestrator.Interpretation{Kind: orchestrator.NeedsClarification, IntentRef: "int_AA11@1"}
	o := &openTrust{fakes: f}
	ports := orchestrator.Ports{Interpreter: f, Evidence: f, Trust: o, Explainer: f, Recorder: f, Admissions: f}
	m, q := &orchestrator.Machine{Table: tab}, &queuePort{queue: testQueue}
	r, err := orchestrator.NewRunner(m, ports)
	if err != nil {
		t.Fatal(err)
	}
	x := newWfakes() // the write ports: any call to them is seen in x.calls
	w, err := orchestrator.NewWriteRunner(m, ports, orchestrator.WritePorts{Executor: x, Verifier: x, Journal: x, Bindings: x}, orchestrator.WriteConfig{MaxDispatchesPerKey: 2})
	if err != nil {
		t.Fatal(err)
	}
	r.WithEscalation(e).WithEscalationQueues(q)
	w.WithEscalation(e).WithEscalationQueues(q)
	t.Cleanup(func() {
		if len(x.calls) != 0 {
			t.Errorf("the write path was reached: %v", x.calls)
		}
	})
	return map[string]func() (orchestrator.Result, error){
		"read":  func() (orchestrator.Result, error) { return r.RunRead(context.Background(), sess, turn) },
		"write": func() (orchestrator.Result, error) { return w.RunWrite(context.Background(), sess, turn) },
	}, o
}

func TestAnUnresolvedIntentIsPutToTrustWithNoEvidenceAndTakesTheArrowOfItsDecision(t *testing.T) {
	for outcome, c := range map[contracts.EnumsV1DecisionOutcome]struct {
		id    string
		moves []orchestrator.State
	}{
		contracts.EnumsV1DecisionOutcomeCLARIFY:  {"dec_AA11", []orchestrator.State{"INTERPRETING", "AWAITING_CLARIFICATION"}},
		contracts.EnumsV1DecisionOutcomeESCALATE: {"dec_AA11", []orchestrator.State{"INTERPRETING", "EVALUATING", "ESCALATING"}},
		contracts.EnumsV1DecisionOutcomeREJECT:   {"dec_AA11", []orchestrator.State{"INTERPRETING", "EVALUATING", "REJECTED"}},
		contracts.EnumsV1DecisionOutcomeUNKNOWN:  {"", []orchestrator.State{"INTERPRETING", "EVALUATING", "BLOCKED_UNKNOWN"}},
	} {
		for _, kind := range []string{"read", "write"} {
			f, e := happy(), &escPort{}
			f.decision = orchestrator.Decision{ID: c.id, Outcome: outcome}
			e.seen = func() int { return len(f.changes) }
			runs, o := unresolvedRuns(t, f, e)
			res, err := runs[kind]()
			if err != nil || !reflect.DeepEqual(states(f.changes), c.moves) || res.Investigation.State != c.moves[len(c.moves)-1] || res.Answer != "" {
				t.Errorf("%s %s: states %v, %+v, %v; want %v and no answer", kind, outcome, states(f.changes), res.Investigation, err, c.moves)
			}
			if len(f.calls) < 5 || !reflect.DeepEqual(f.calls[:5], []string{"admission", "record:INTERPRETING", "interpret", "decide", "record:" + string(c.moves[1])}) {
				t.Errorf("%s %s: calls %v; want Trust asked straight after the interpretation, before any other move", kind, outcome, f.calls)
			}
			if o.intent != "int_AA11@1" || !reflect.DeepEqual(o.evidence, []orchestrator.EvidenceRef{{}}) || f.session != sess {
				t.Errorf("%s %s: Trust asked about %q on %+v as %+v; want the intent, no evidence and the turn's own session", kind, outcome, o.intent, o.evidence, f.session)
			}
			want := []orchestrator.EscalationRequest(nil)
			if outcome == contracts.EnumsV1DecisionOutcomeESCALATE {
				want = []orchestrator.EscalationRequest{{InvestigationID: turn.InvestigationID, DispositionDecisionID: "dec_AA11", IntentRef: "int_AA11@1", Queue: testQueue}}
			}
			if !reflect.DeepEqual(e.reqs, want) || (want != nil && e.atStart != 3) {
				t.Errorf("%s %s: escalations %+v at %d moves; want %+v after the last move", kind, outcome, e.reqs, e.atStart, want)
			}
		}
	}
}

// INV-03, INV-06: anything an unresolved intent cannot have is an error. Nothing moves, no grant is handed on, and a question nobody recorded is not said to be asked.
func TestAnAnswerAnUnresolvedIntentCannotHaveMovesNothing(t *testing.T) {
	for name, d := range map[string]orchestrator.Decision{
		"an allowed read":               {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, Read: true},
		"an allowed write":              {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{"grt_AA11"}},
		"a confirmation":                {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeCONFIRM},
		"a wait":                        {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeWAIT},
		"no outcome":                    {ID: "dec_AA11"},
		"an outcome of no contract":     {ID: "dec_AA11", Outcome: "MAYBE"},
		"a question with a grant":       {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeCLARIFY, GrantIDs: []string{"grt_AA11"}},
		"a handoff with a grant":        {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, GrantIDs: []string{"grt_AA11"}},
		"a refusal with a grant":        {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeREJECT, GrantIDs: []string{"grt_AA11"}},
		"a question that is a read":     {ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeCLARIFY, Read: true},
		"a question nobody recorded":    {Outcome: contracts.EnumsV1DecisionOutcomeCLARIFY},
		"a handoff nobody recorded":     {Outcome: contracts.EnumsV1DecisionOutcomeESCALATE},
		"a refusal nobody recorded":     {Outcome: contracts.EnumsV1DecisionOutcomeREJECT},
		"a refusal of a malformed one":  {ID: "dec AA11", Outcome: contracts.EnumsV1DecisionOutcomeREJECT},
		"a question of a malformed one": {ID: "dec AA11", Outcome: contracts.EnumsV1DecisionOutcomeCLARIFY},
	} {
		for _, kind := range []string{"read", "write"} {
			f, e := happy(), &escPort{}
			f.decision = d
			runs, _ := unresolvedRuns(t, f, e)
			res, err := runs[kind]()
			if !errors.Is(err, orchestrator.ErrBadPortAnswer) || res.Investigation.State != "INTERPRETING" || len(f.changes) != 1 || len(e.reqs) != 0 || res.Answer != "" || f.calls[len(f.calls)-1] != "decide" {
				t.Errorf("%s, %s: %+v, %v, calls %v; want ErrBadPortAnswer where the run stood", kind, name, res.Investigation, err, f.calls)
			}
		}
	}
}

// A1650, A1655: a refusal of an unresolved intent is explained when the pack says so, as every other refusal.
func TestAnExplainableRefusalOfAnUnresolvedIntentIsExplained(t *testing.T) {
	f := rejected()
	f.interp = orchestrator.Interpretation{Kind: orchestrator.NeedsClarification, IntentRef: "int_AA11@1"}
	res, err := rejectRunner(t, f, &askingFakes{fakes: f, yes: true}).RunRead(context.Background(), sess, turn)
	if want := []orchestrator.State{"INTERPRETING", "EVALUATING", "EXPLAINING", "REJECTED"}; err != nil || !reflect.DeepEqual(states(f.changes), want) || res.Answer != "Here is what we can see." {
		t.Fatalf("states %v, answer %q, %v; want %v and the text", states(f.changes), res.Answer, err, want)
	}
}

// Trust could not answer: the run stops where it stood, as for every port that fails, and says no question was asked.
func TestATrustThatFailsOnAnUnresolvedIntentLeavesTheInvestigationWhereItStood(t *testing.T) {
	boom := errors.New("synthetic: Trust is not reachable")
	for _, kind := range []string{"read", "write"} {
		f := happy()
		f.decideEr = boom
		runs, _ := unresolvedRuns(t, f, &escPort{})
		if res, err := runs[kind](); !errors.Is(err, boom) || res.Investigation.State != "INTERPRETING" || len(f.changes) != 1 {
			t.Errorf("%s: %+v, %v", kind, res.Investigation, err)
		}
	}
}

// EC-E16: a move the Record does not take is not made, and nothing follows it: after the question, before EVALUATING, and before ESCALATING.
func TestAMoveAfterTrustsAnswerThatIsNotRecordedStopsTheRun(t *testing.T) {
	for name, c := range map[string]struct {
		outcome contracts.EnumsV1DecisionOutcome
		failAt  int
		state   orchestrator.State
	}{
		"the question":  {contracts.EnumsV1DecisionOutcomeCLARIFY, 2, "INTERPRETING"},
		"evaluating":    {contracts.EnumsV1DecisionOutcomeESCALATE, 2, "INTERPRETING"},
		"the handoff":   {contracts.EnumsV1DecisionOutcomeESCALATE, 3, "EVALUATING"},
		"the rejection": {contracts.EnumsV1DecisionOutcomeREJECT, 3, "EVALUATING"},
	} {
		f, e := happy(), &escPort{}
		f.decision, f.failAt = orchestrator.Decision{ID: "dec_AA11", Outcome: c.outcome}, c.failAt
		runs, _ := unresolvedRuns(t, f, e)
		if res, err := runs["write"](); !errors.Is(err, orchestrator.ErrRecordFailed) || res.Investigation.State != c.state || len(e.reqs) != 0 {
			t.Errorf("%s: %+v, %v, escalations %v", name, res.Investigation, err, e.reqs)
		}
	}
}

// refusing is an Evidence port that answers as a read of an intent that names no target: it read nothing.
type refusing struct {
	*wfakes
	err   error
	after int // the reads before it that are answered
}

func (r *refusing) Read(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	if len(r.intents) < r.after {
		return r.wfakes.Read(ctx, s, intentRef)
	}
	r.intents = append(r.intents, intentRef)
	return orchestrator.EvidenceRef{}, r.err
}

func continueRefused(t *testing.T, r *refusing) (orchestrator.Result, error) {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	w, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: r, Evidence: r, Trust: r, Explainer: r, Recorder: r, Admissions: r},
		orchestrator.WritePorts{Executor: r, Verifier: r, Journal: r, Bindings: r}, orchestrator.WriteConfig{MaxDispatchesPerKey: 2})
	if err != nil {
		t.Fatal(err)
	}
	return w.ContinueAfterAnswer(context.Background(), sess, turn, answered("AWAITING_CLARIFICATION"), "int_AA11@2")
}

// US-11, PUS-01: an answer that leaves the target open is put to Trust again, on no evidence, from where the answer took the investigation.
func TestAnAnswerThatLeavesTheTargetOpenIsPutToTrustOnNoEvidence(t *testing.T) {
	noTarget := fmt.Errorf("synthetic: %w", orchestrator.ErrNoTarget)
	for outcome, want := range map[contracts.EnumsV1DecisionOutcome]orchestrator.State{
		contracts.EnumsV1DecisionOutcomeCLARIFY: "AWAITING_CLARIFICATION", contracts.EnumsV1DecisionOutcomeESCALATE: "ESCALATING",
		contracts.EnumsV1DecisionOutcomeREJECT: "REJECTED", contracts.EnumsV1DecisionOutcomeUNKNOWN: "BLOCKED_UNKNOWN",
	} {
		r := &refusing{wfakes: newWfakes(), err: noTarget}
		r.decisions = []orchestrator.Decision{{ID: "dec_AA12", Outcome: outcome}}
		res, err := continueRefused(t, r)
		if err != nil || !reflect.DeepEqual(states(r.changes), []orchestrator.State{"INTERPRETING", "EVALUATING", want}) || res.Investigation.State != want {
			t.Errorf("%s: states %v, %v; want %s", outcome, states(r.changes), err, want)
		}
		if !reflect.DeepEqual(r.snapshots, []string{""}) || r.nExec != 0 || r.session != sess {
			t.Errorf("%s: Trust asked on %q, %d executes", outcome, r.snapshots, r.nExec)
		}
	}
	r := &refusing{wfakes: newWfakes(), err: noTarget} // its first decision is an allowed write
	if res, err := continueRefused(t, r); !errors.Is(err, orchestrator.ErrBadPortAnswer) || res.Investigation.State != "EVALUATING" || r.nExec != 0 {
		t.Errorf("an allowed write on an open target: %+v, %v, %d executes; want it refused", res.Investigation, err, r.nExec)
	}
	r = &refusing{wfakes: newWfakes(), err: errors.New("synthetic: a source is down")}
	if res, err := continueRefused(t, r); err == nil || res.Investigation.State != "EVALUATING" || r.nDecide != 0 {
		t.Errorf("another failure of the read: %+v, %v, %d decisions; want the run stopped as before", res.Investigation, err, r.nDecide)
	}
}

// INV-07, AGENT-08: once a grant of the run was used, a read that finds no target is a failure to stop on, never a new question.
func TestAReadThatFindsNoTargetAfterAWriteAsksNothing(t *testing.T) {
	r := &refusing{wfakes: newWfakes(), err: orchestrator.ErrNoTarget, after: 1}
	r.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
	r.decisions = append(r.decisions[:1:1], orchestrator.Decision{ID: "dec_AA12", Outcome: contracts.EnumsV1DecisionOutcomeCLARIFY})
	if res, err := continueRefused(t, r); !errors.Is(err, orchestrator.ErrNoTarget) || res.Investigation.State != "EVALUATING" || r.nExec != 1 || r.nDecide != 1 {
		t.Errorf("%+v, %v, %d executes, %d decisions; want the run stopped after its one write", res.Investigation, err, r.nExec, r.nDecide)
	}
}
