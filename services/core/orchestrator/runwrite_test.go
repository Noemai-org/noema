package orchestrator_test

// G1 write path, US-01 write and US-06 (STM-01 / REQ-STM-001, REQ-EXE-001, REQ-VER-001, INV-03, INV-07, INV-17, AGENT-07, AGENT-08, AGENT-21, PERD 28.2, 32.4,
// EC-E16). Ruling A204 (Founder-approved interim, relayed, not yet committed): the investigation state is a projection and the Record is the truth. The runner
// records EXECUTING after Execute returns, reads GRANT_SPENT and DISPATCH_ATTEMPTED from the Record (the Journal port) and resumes from the Record after a
// crash. Grants are issued with the decision (Decision.GrantIDs), with no planner caller in the POC. Every identifier is SYNTHETIC.
//
// These are the eight tests of the G1 card, written before RunWrite exists, so the package does not compile. The ports here are plain doubles of services built
// elsewhere (Trust, the Execution Controller, the Outcome verifier, the Record journal); the real-stack run against the write target is the separate end-to-end task
// (adapters/outcome_e2e). The doubles are scripted by the answer each port gives; none of them fakes a target fault.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// wfakes adds the three write-path ports to the read-path doubles. Each call to Decide, Execute and Verify takes the next scripted answer (the last one repeats),
// so a test says what each round returns and the call log says what the runner did.
type wfakes struct {
	*fakes
	decisions []orchestrator.Decision
	receipts  []orchestrator.Receipt
	execErr   []error
	verdicts  []contracts.EnumsV1Verdict
	progress  orchestrator.Progress
	journalEr error
	bindErr   error                  // what Bindings answers: nil is "bound"
	bindings  []orchestrator.Binding // every question asked of Bindings, in order

	sessions map[string]orchestrator.Session // the session each write port was called with (the fakes of the read path keep only the last)

	nDecide, nExec, nVerify int
	executed                []string // grant IDs handed to Execute
	spent                   []string // those the Record would show as spent: every one but a voided grant
	snapshots               []string // evidence snapshots Trust decided on
	intents                 []string // the intent reference each evidence read was asked for
}

func pick[T any](xs []T, n int) T {
	if n >= len(xs) {
		return xs[len(xs)-1]
	}
	return xs[n]
}

func (w *wfakes) Decide(_ context.Context, s orchestrator.Session, _ string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	w.calls, w.session = append(w.calls, "decide"), s
	w.snapshots = append(w.snapshots, e.SnapshotID)
	d := pick(w.decisions, w.nDecide)
	w.nDecide++
	return d, nil
}

// Read gives every evaluation its own snapshot: a re-evaluation after a failed attempt must see a new one (INV-17, AGENT-08).
func (w *wfakes) Read(_ context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	w.calls, w.session = append(w.calls, "evidence"), s
	w.intents = append(w.intents, intentRef)
	return orchestrator.EvidenceRef{SnapshotID: "evs_" + string(rune('A'+w.nDecide)) + "A11"}, nil
}

func (w *wfakes) note(port string, s orchestrator.Session) {
	if w.sessions == nil {
		w.sessions = map[string]orchestrator.Session{}
	}
	w.sessions[port] = s
}

func (w *wfakes) Execute(_ context.Context, s orchestrator.Session, grantID string) (orchestrator.Receipt, error) {
	w.note("executor", s)
	w.calls = append(w.calls, "execute:"+grantID)
	w.executed = append(w.executed, grantID)
	var err error
	if len(w.execErr) > 0 {
		err = pick(w.execErr, w.nExec)
	}
	r := pick(w.receipts, w.nExec)
	if r.GrantID == "" {
		r.GrantID = grantID // a receipt names the grant that was executed; a test that wants another says so
	}
	if r.Class != orchestrator.ReceiptVoided && r.Class != orchestrator.ReceiptBudgetSpent && r.Class != orchestrator.ReceiptSlotHeld {
		w.spent = append(w.spent, grantID)
	}
	w.nExec++
	return r, err
}

func (w *wfakes) Verify(_ context.Context, s orchestrator.Session, _, grantID string) (contracts.EnumsV1Verdict, error) {
	w.note("verifier", s)
	w.calls = append(w.calls, "verify:"+grantID)
	v := pick(w.verdicts, w.nVerify)
	w.nVerify++
	return v, nil
}

func (w *wfakes) Progress(_ context.Context, s orchestrator.Session, _, grantID string) (orchestrator.Progress, error) {
	w.note("journal", s)
	w.calls = append(w.calls, "journal:"+grantID)
	p := w.progress
	for _, g := range w.spent { // the Record holds a GRANT_SPENT for every grant this double spent, all on one logical key
		if g == grantID {
			p.GrantSpent, p.DispatchAttempted, p.KeyDispatches = true, true, len(w.spent)
		}
	}
	return p, w.journalEr
}

// Bound plays the Trust adapter's Bindings (A204, Codex P1 on noema#576): it records what it was asked and answers bindErr.
func (w *wfakes) Bound(_ context.Context, s orchestrator.Session, b orchestrator.Binding) error {
	w.note("bindings", s)
	w.bindings = append(w.bindings, b)
	return w.bindErr
}

func writeDecision(grantIDs ...string) orchestrator.Decision {
	return orchestrator.Decision{ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, Read: false, GrantIDs: grantIDs, IntentRef: "int_AA11"}
}

func newWrite(t *testing.T, w *wfakes) *orchestrator.WriteRunner {
	t.Helper()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab},
		orchestrator.Ports{Interpreter: w.fakes, Evidence: w, Trust: w, Explainer: w.fakes, Recorder: w.fakes, Admissions: w.fakes},
		orchestrator.WritePorts{Executor: w, Verifier: w, Journal: w, Bindings: w}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func newWfakes() *wfakes {
	f := happy()
	f.expl = orchestrator.Explanation{Text: "Your complaint has been escalated to the team."}
	return &wfakes{fakes: f,
		decisions: []orchestrator.Decision{writeDecision("grt_AA11")},
		receipts:  []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptApplied}},
		verdicts:  []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED},
	}
}

func count(calls []string, prefix string) int {
	n := 0
	for _, c := range calls {
		if len(c) >= len(prefix) && c[:len(prefix)] == prefix {
			n++
		}
	}
	return n
}

// Test 1 (US-01, write): an allowed write walks PLANNED, EXECUTING, AWAITING_VERIFICATION, EXPLAINING, COMPLETED; EXECUTING is recorded after Execute returns; the
// explanation is asked only after an ACHIEVED verdict (AGENT-21: an HTTP 200 is not an outcome).
func TestAnAllowedWriteExecutesVerifiesAndOnlyThenExplains(t *testing.T) {
	w := newWfakes()
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil {
		t.Fatal(err)
	}
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" || res.Answer == "" {
		t.Fatalf("states %v, final %+v, answer %q; want %v and COMPLETED with an answer", states(w.changes), res.Investigation, res.Answer, want)
	}
	order := []string{"decide", "record:PLANNED", "execute:grt_AA11", "record:EXECUTING", "record:AWAITING_VERIFICATION", "verify:grt_AA11", "record:EXPLAINING", "explain", "record:COMPLETED"}
	if got := tail(w.calls, "decide"); !reflect.DeepEqual(got, order) {
		t.Fatalf("calls %v, want %v", got, order)
	}
	if w.nExec != 1 {
		t.Errorf("Execute ran %d times, want 1", w.nExec)
	}
}

func tail(calls []string, from string) []string {
	for i, c := range calls {
		if c == from {
			return calls[i:]
		}
	}
	return nil
}

// Test 2 (US-06, INV-07, AGENT-07, AGENT-08): the reply is lost. The receipt says OUTCOME_UNKNOWN; the runner verifies by key and never dispatches a second time. A
// verdict that then says ACHIEVED completes; no second Execute, no second grant.
func TestALostReplyIsVerifiedByKeyAndNeverDispatchedASecondTime(t *testing.T) {
	w := newWfakes()
	w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptUnknown}}
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil {
		t.Fatal(err)
	}
	if w.nExec != 1 || w.nVerify != 1 || res.Investigation.State != "COMPLETED" {
		t.Fatalf("executes %d, verifies %d, final %s; want 1, 1, COMPLETED", w.nExec, w.nVerify, res.Investigation.State)
	}
}

// Test 3 (US-06, PERD 28.2): NOT_ACHIEVED and UNKNOWN take AWAITING_VERIFICATION to RECOVERING, then EVALUATING under a fresh evidence snapshot and a fresh
// decision (a new grant). The first grant is never executed again (AGENT-08). PENDING_EXTERNAL waits for the outcome instead.
func TestAVerdictOtherThanAchievedRecoversUnderAFreshSnapshotAndANewGrant(t *testing.T) {
	for _, v := range []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictPARTIALLYACHIEVED} {
		t.Run(string(v), func(t *testing.T) {
			w := newWfakes()
			w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22")}
			w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptApplied}, {GrantID: "grt_BB22", Class: orchestrator.ReceiptApplied}}
			w.verdicts = []contracts.EnumsV1Verdict{v, contracts.EnumsV1VerdictACHIEVED}
			res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(w.executed, []string{"grt_AA11", "grt_BB22"}) || res.Investigation.State != "COMPLETED" {
				t.Fatalf("executed %v, final %s; want each grant once and COMPLETED", w.executed, res.Investigation.State)
			}
			if len(w.snapshots) != 2 || w.snapshots[0] == w.snapshots[1] {
				t.Errorf("snapshots %v: the second decision must be on a fresh snapshot", w.snapshots)
			}
			if !containsInOrder(states(w.changes), "AWAITING_VERIFICATION", "RECOVERING", "EVALUATING", "PLANNED") {
				t.Errorf("states %v: want AWAITING_VERIFICATION, RECOVERING, EVALUATING, PLANNED in that order", states(w.changes))
			}
		})
	}
	t.Run("PENDING_EXTERNAL", func(t *testing.T) {
		w := newWfakes()
		w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictPENDINGEXTERNAL}
		res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
		if err != nil || res.Investigation.State != "AWAITING_EXTERNAL_OUTCOME" || w.nExec != 1 {
			t.Fatalf("final %s, executes %d, err %v; want AWAITING_EXTERNAL_OUTCOME after one execute", res.Investigation.State, w.nExec, err)
		}
	})
}

func containsInOrder(got []orchestrator.State, want ...orchestrator.State) bool {
	i := 0
	for _, g := range got {
		if i < len(want) && g == want[i] {
			i++
		}
	}
	return i == len(want)
}

// Test 4 (INV-03, INV-17): a grant voided before it is spent (the E7 revalidation failed) takes PLANNED back to EVALUATING; the run decides again on a fresh
// snapshot and never dispatches the voided grant.
func TestAVoidedGrantReturnsToEvaluatingAndIsNeverDispatched(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22")}
	w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptVoided}, {GrantID: "grt_BB22", Class: orchestrator.ReceiptApplied}}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil {
		t.Fatal(err)
	}
	if !containsInOrder(states(w.changes), "PLANNED", "EVALUATING", "PLANNED", "EXECUTING") || res.Investigation.State != "COMPLETED" {
		t.Fatalf("states %v, final %s", states(w.changes), res.Investigation.State)
	}
	if count(w.calls, "verify:grt_AA11") != 0 {
		t.Errorf("a voided grant was verified: %v", w.calls)
	}
}

// Test 5 (AGENT-16, REQ-RCV-003, A216): the recovery budget is the PERD's adopted limit, 2 dispatches per logical key (PERD v1.23 §30.2), given to the runner as
// configuration and never per call. The count is derived from the Record through the Journal. When it is spent Trust is still asked, because REQ-RCV-003 makes
// ESCALATE the result there and the existing arrows take it (EVALUATING to ESCALATING); an ALLOW that would write again is refused and nothing is executed.
func TestAnExhaustedRecoveryBudgetNeverExecutesAgainAndEscalatesWhenTrustDoes(t *testing.T) {
	failing := func() *wfakes {
		w := newWfakes()
		w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22"), writeDecision("grt_CC33")}
		w.receipts = []orchestrator.Receipt{{Class: orchestrator.ReceiptApplied}}
		w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
		return w
	}
	t.Run("another allowed write is refused", func(t *testing.T) {
		w := failing()
		res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
		if !errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) || w.nExec != 2 || w.nDecide != 3 || res.Investigation.State != "EVALUATING" {
			t.Fatalf("err %v, executes %d, decisions %d, final %s; want ErrRecoveryBudgetSpent, 2 executes, 3 decisions, EVALUATING", err, w.nExec, w.nDecide, res.Investigation.State)
		}
	})
	t.Run("Trust escalates", func(t *testing.T) {
		w := failing()
		w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22"), {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE}}
		res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
		if err != nil || res.Investigation.State != "ESCALATING" || w.nExec != 2 {
			t.Fatalf("err %v, final %s, executes %d; want ESCALATING after two dispatches", err, res.Investigation.State, w.nExec)
		}
	})
}

// A216: a crash and a resume cannot reset the count. The caller passes no budget; the Record says the logical key has been dispatched up to the limit, so a resume that
// finds the verdict NOT_ACHIEVED asks Trust, executes nothing more if Trust allows a write, and takes ESCALATING if Trust escalates.
func TestAResumeCannotResetTheDispatchCountOfTheKey(t *testing.T) {
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "AWAITING_VERIFICATION", Version: 9}
	spent := orchestrator.Progress{GrantSpent: true, DispatchAttempted: true, KeyDispatches: orchestrator.PERDMaxDispatchesPerKey}
	w := newWfakes()
	w.progress = spent
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
	res, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_BB22"))
	if !errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) || w.nExec != 0 || w.nDecide != 1 || res.Investigation.State != "EVALUATING" {
		t.Fatalf("err %v, executes %d, decisions %d, final %s; want ErrRecoveryBudgetSpent, 0, 1, EVALUATING", err, w.nExec, w.nDecide, res.Investigation.State)
	}
	w1 := newWfakes()
	w1.progress = spent
	w1.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
	w1.decisions = []orchestrator.Decision{{ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE}}
	if res, err := newWrite(t, w1).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_BB22")); err != nil || res.Investigation.State != "ESCALATING" || w1.nExec != 0 {
		t.Fatalf("err %v, final %s, executes %d; want ESCALATING and nothing executed", err, res.Investigation.State, w1.nExec)
	}
	// One dispatch fewer on the Record, and the same resume goes on to a fresh decision and a new dispatch.
	w2 := newWfakes()
	w2.progress = orchestrator.Progress{GrantSpent: true, DispatchAttempted: true, KeyDispatches: orchestrator.PERDMaxDispatchesPerKey - 1}
	w2.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictACHIEVED}
	if res, err := newWrite(t, w2).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_BB22")); err != nil || w2.nDecide != 1 || w2.nExec != 1 || res.Investigation.State != "COMPLETED" {
		t.Fatalf("err %v, decisions %d, executes %d, final %s; want a fresh decision, one dispatch and COMPLETED", err, w2.nDecide, w2.nExec, res.Investigation.State)
	}
}

// A Journal that cannot say how many times the key was dispatched stops the run before Trust is asked again: no count, no further dispatch.
func TestAJournalThatCannotCountStopsTheRecovery(t *testing.T) {
	w := newWfakes()
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "AWAITING_VERIFICATION", Version: 9}
	w.journalEr = errors.New("synthetic journal failure")
	if _, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_BB22")); err == nil || errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) || w.nDecide != 0 || w.nExec != 0 {
		t.Fatalf("err %v, decisions %d, executes %d; want a journal error, no decision, no dispatch", err, w.nDecide, w.nExec)
	}
}

// The limit is configuration with no default in the runner (AGENT-16): a limit under 1 does not build a runner.
func TestAWriteRunnerWithoutADispatchLimitDoesNotBuild(t *testing.T) {
	w := newWfakes()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	ports := orchestrator.Ports{Interpreter: w.fakes, Evidence: w, Trust: w, Explainer: w.fakes, Recorder: w.fakes, Admissions: w.fakes}
	for _, n := range []int{0, -1} {
		if _, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab}, ports, orchestrator.WritePorts{Executor: w, Verifier: w, Journal: w, Bindings: w}, orchestrator.WriteConfig{MaxDispatchesPerKey: n}); !errors.Is(err, orchestrator.ErrNotWired) {
			t.Errorf("limit %d: err %v, want ErrNotWired", n, err)
		}
	}
}

// Test 6 (EC-E16, PERD 32.4): a failed Record append stops the run at that move. No grant is dispatched when PLANNED could not be recorded, and nothing is verified
// when EXECUTING could not be.
func TestAFailedRecordAppendStopsTheWritePathAtThatMove(t *testing.T) {
	cases := []struct {
		name        string
		failAt      int // the nth append fails
		wantExec    int
		wantVerify  int
		wantRecords int
	}{
		{"PLANNED cannot be recorded: no dispatch", 3, 0, 0, 2},
		{"EXECUTING cannot be recorded: no verify", 4, 1, 0, 3},
		{"AWAITING_VERIFICATION cannot be recorded: no verify", 5, 1, 0, 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWfakes()
			w.failAt = c.failAt
			res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
			if !errors.Is(err, orchestrator.ErrRecordFailed) || w.nExec != c.wantExec || w.nVerify != c.wantVerify || len(w.changes) != c.wantRecords || res.Answer != "" {
				t.Fatalf("err %v, executes %d, verifies %d, records %d, answer %q; want ErrRecordFailed, %d, %d, %d, no answer", err, w.nExec, w.nVerify, len(w.changes), res.Answer, c.wantExec, c.wantVerify, c.wantRecords)
			}
		})
	}
}

// Test 7 (A204, INV-07, AGENT-08): a crash at each boundary of the write path resumes from the Record. The Journal says what the Record holds for the grant. A grant
// that is not spent is executed; a grant whose GRANT_SPENT is on the Record is not spent again; a grant whose DISPATCH_ATTEMPTED is on the Record is never
// dispatched again and is verified by key. The investigation that ResumeWrite is given is the stored projection (state and version), not what the runner remembers.
func TestACrashAtEachBoundaryResumesFromTheRecordAndNeverDispatchesTwice(t *testing.T) {
	cases := []struct {
		name         string
		state        orchestrator.State // the stored projection when the process died
		progress     orchestrator.Progress
		wantExecutes int
		wantVerifies int
		verdict      contracts.EnumsV1Verdict // what the verifier finds by key
		wantFinal    orchestrator.State
	}{
		{"planned, nothing spent", "PLANNED", orchestrator.Progress{}, 1, 1, contracts.EnumsV1VerdictACHIEVED, "COMPLETED"},
		// Spent and never dispatched: the grant cannot be used again (AGENT-08); the run verifies by key, finds nothing done and recovers. The Record
		// says the key was dispatched up to the limit, so Trust is not asked again: the run stops in EVALUATING with ErrRecoveryBudgetSpent.
		{"planned, grant spent but not dispatched", "PLANNED", orchestrator.Progress{GrantSpent: true, KeyDispatches: orchestrator.PERDMaxDispatchesPerKey}, 0, 1, contracts.EnumsV1VerdictNOTACHIEVED, "EVALUATING"},
		{"planned, dispatch attempted and the reply lost", "PLANNED", orchestrator.Progress{GrantSpent: true, DispatchAttempted: true}, 0, 1, contracts.EnumsV1VerdictACHIEVED, "COMPLETED"},
		// The Record cannot show an attempt without a spend; if it ever does, the safer reading is that the grant is spent.
		{"planned, dispatch attempted without a spend flag", "PLANNED", orchestrator.Progress{DispatchAttempted: true}, 0, 1, contracts.EnumsV1VerdictACHIEVED, "COMPLETED"},
		{"executing, dispatch attempted", "EXECUTING", orchestrator.Progress{GrantSpent: true, DispatchAttempted: true}, 0, 1, contracts.EnumsV1VerdictACHIEVED, "COMPLETED"},
		{"awaiting verification", "AWAITING_VERIFICATION", orchestrator.Progress{GrantSpent: true, DispatchAttempted: true}, 0, 1, contracts.EnumsV1VerdictACHIEVED, "COMPLETED"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWfakes()
			w.progress = c.progress
			w.verdicts = []contracts.EnumsV1Verdict{c.verdict}
			inv := orchestrator.Investigation{ID: turn.InvestigationID, State: c.state, Version: 5}
			res, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11"))
			if c.wantFinal == "EVALUATING" != errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) || (err != nil && c.wantFinal != "EVALUATING") {
				t.Fatalf("err %v, want ErrRecoveryBudgetSpent only when the run ends in EVALUATING", err)
			}
			if w.nExec != c.wantExecutes || w.nVerify != c.wantVerifies || res.Investigation.State != c.wantFinal {
				t.Fatalf("executes %d, verifies %d, final %s; want %d, %d, %s (calls %v)", w.nExec, w.nVerify, res.Investigation.State, c.wantExecutes, c.wantVerifies, c.wantFinal, w.calls)
			}
			if res.Investigation.Version <= 5 {
				t.Errorf("version %d: a resumed run continues from the stored version, never from zero", res.Investigation.Version)
			}
		})
	}
	t.Run("a Journal that cannot be read does not execute", func(t *testing.T) {
		w := newWfakes()
		w.journalEr = errors.New("synthetic journal failure")
		inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "PLANNED", Version: 5}
		if _, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11")); err == nil || w.nExec != 0 {
			t.Fatalf("err %v, executes %d; want an error and no dispatch", err, w.nExec)
		}
	})
}

// Test 8 (INV-17): a re-evaluation seals a new snapshot. The first and the recovery decisions are made on different snapshots, and the decision never carries the
// grant of an earlier round. This is the read side of Test 3, asserted on its own so a runner that reused a snapshot fails here by name.
func TestAReEvaluationAfterRecoveryReadsEvidenceAgain(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22")}
	w.receipts = []orchestrator.Receipt{{Class: orchestrator.ReceiptApplied}}
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictACHIEVED}
	if _, err := newWrite(t, w).RunWrite(context.Background(), sess, turn); err != nil {
		t.Fatal(err)
	}
	if got := count(w.calls, "evidence"); got != 2 {
		t.Fatalf("evidence read %d times, want 2 (once per evaluation): %v", got, w.calls)
	}
}

// The write path needs every write port, and the read path's tests are untouched by it.
func TestAWriteRunnerWithAMissingWritePortDoesNotBuild(t *testing.T) {
	w := newWfakes()
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	ports := orchestrator.Ports{Interpreter: w.fakes, Evidence: w, Trust: w, Explainer: w.fakes, Recorder: w.fakes, Admissions: w.fakes}
	for name, wp := range map[string]orchestrator.WritePorts{
		"no executor": {Verifier: w, Journal: w, Bindings: w},
		"no verifier": {Executor: w, Journal: w, Bindings: w},
		"no journal":  {Executor: w, Verifier: w, Bindings: w},
		"no bindings": {Executor: w, Verifier: w, Journal: w},
	} {
		if _, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab}, ports, wp, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey}); !errors.Is(err, orchestrator.ErrNotWired) {
			t.Errorf("%s: err %v, want ErrNotWired", name, err)
		}
	}
}

// Mutant guards found by running the runner against its own tests (EL, 14 Nov). A grant that is voided again and again counts against the budget like a failed
// verdict, or Trust could loop the run forever; an allowed write must carry exactly one grant; an Executor that cannot say what happened stops the run, and the
// run records no EXECUTING and verifies nothing (the write may have been dispatched; only the Record can say, and a resume reads it).
func TestAGrantVoidedAgainAndAgainIsStoppedByTheBudget(t *testing.T) {
	w := newWfakes()
	w.receipts = []orchestrator.Receipt{{Class: orchestrator.ReceiptVoided}}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if !errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) || w.nExec != 2 || res.Investigation.State != "EVALUATING" {
		t.Fatalf("err %v, executes %d, final %s; want ErrRecoveryBudgetSpent, 2 executes, EVALUATING", err, w.nExec, res.Investigation.State)
	}
}

func TestAnAllowedWriteWithoutExactlyOneGrantIsRefusedBeforeItIsPlanned(t *testing.T) {
	for name, grants := range map[string][]string{"none": nil, "two": {"grt_AA11", "grt_BB22"}} {
		t.Run(name, func(t *testing.T) {
			w := newWfakes()
			w.decisions = []orchestrator.Decision{writeDecision(grants...)}
			_, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
			if !errors.Is(err, orchestrator.ErrNoGrant) || w.nExec != 0 || count(w.calls, "record:PLANNED") != 0 {
				t.Fatalf("err %v, executes %d; want ErrNoGrant and nothing planned or executed (%v)", err, w.nExec, w.calls)
			}
		})
	}
}

func TestAnExecutorThatCannotSayWhatHappenedStopsTheRunWithoutRecordingExecuting(t *testing.T) {
	w := newWfakes()
	w.execErr = []error{errors.New("synthetic controller failure")}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err == nil || w.nExec != 1 || w.nVerify != 0 || res.Investigation.State != "PLANNED" || count(w.calls, "record:EXECUTING") != 0 {
		t.Fatalf("err %v, executes %d, verifies %d, final %s; want an error, one execute, no verify, PLANNED", err, w.nExec, w.nVerify, res.Investigation.State)
	}
}

// Security Reviewer, blocking 1 on noema#576 (INV-07, AGENT-07, AGENT-08): when the check by key could not tell whether the write happened, a new grant could apply
// the same write twice. An UNKNOWN verdict is recorded as RECOVERING; A1432 then takes it on to EVALUATING, where Trust decides again, but nothing is executed again
// and the caller gets ErrOutcomeUnknown. (A NOT_ACHIEVED verdict is different: the first write is known not to have happened.) A224: COMPENSATED stops the same way.
func TestAnUnknownOrACompensatedVerdictStopsInRecoveringAndNeverDispatchesAgain(t *testing.T) {
	// A224 (relayed): COMPENSATED stops the run like UNKNOWN. The write happened and was then undone, so a new grant could apply it a second time.
	for v, want := range map[contracts.EnumsV1Verdict]error{contracts.EnumsV1VerdictUNKNOWN: orchestrator.ErrOutcomeUnknown, contracts.EnumsV1VerdictCOMPENSATED: orchestrator.ErrCompensated} {
		t.Run(string(v), func(t *testing.T) {
			w := newWfakes()
			w.verdicts = []contracts.EnumsV1Verdict{v}
			res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
			// A1432: UNKNOWN goes on to EVALUATING and Trust decides again (a second decision on a second evidence read); the scripted new write is never executed after it.
			state, decisions := orchestrator.State("RECOVERING"), 1
			if v == contracts.EnumsV1VerdictUNKNOWN {
				state, decisions = "EVALUATING", 2
			}
			if !errors.Is(err, want) || res.Investigation.State != state || w.nExec != 1 || w.nDecide != decisions || count(w.calls, "evidence") != decisions {
				t.Fatalf("err %v, final %s, executes %d, decisions %d, evidence reads %d; want %v, %s, 1, %d, %d", err, res.Investigation.State, w.nExec, w.nDecide, count(w.calls, "evidence"), want, state, decisions, decisions)
			}
			if !containsInOrder(states(w.changes), "AWAITING_VERIFICATION", "RECOVERING") {
				t.Errorf("states %v: want RECOVERING recorded after AWAITING_VERIFICATION", states(w.changes))
			}
		})
	}
}

// Security Reviewer, blocking 2 and note (e): ResumeWrite does not trust the caller. It asks the Record that the turn's INPUT_RECEIVED is this tenant's, principal's
// and correlation's (as RunWrite does), and it refuses a decision with no intent, a grant whose ID is not a plain reference, and a stored projection of another
// investigation. A state the write path cannot resume from is ErrNotResumable.
func TestResumeWriteChecksItsInputsAndTheStateItResumesFrom(t *testing.T) {
	planned := orchestrator.Investigation{ID: turn.InvestigationID, State: "PLANNED", Version: 5}
	d := writeDecision("grt_AA11")
	noIntent := d
	noIntent.IntentRef = ""
	cases := []struct {
		name string
		inv  orchestrator.Investigation
		dec  orchestrator.Decision
		sess orchestrator.Session
		turn orchestrator.Turn
		fix  func(*wfakes)
		want error
	}{
		{"a decision with no intent", planned, noIntent, sess, turn, nil, orchestrator.ErrBadTurn},
		{"a grant that is not a plain reference", planned, writeDecision("grt AA11"), sess, turn, nil, orchestrator.ErrNoGrant},
		{"another investigation's projection", orchestrator.Investigation{ID: "inv_OTHER", State: "PLANNED", Version: 5}, d, sess, turn, nil, orchestrator.ErrBadTurn},
		{"a turn with no recorded input", planned, d, sess, orchestrator.Turn{InvestigationID: turn.InvestigationID, CorrelationID: turn.CorrelationID, Text: turn.Text, RequestID: turn.RequestID}, nil, orchestrator.ErrNoInputReceived},
		{"an input the Record does not confirm", planned, d, sess, turn, func(w *wfakes) { w.admission.PrincipalID = "usr_OTHER" }, orchestrator.ErrNoInputReceived},
		{"a lookup that fails", planned, d, sess, turn, func(w *wfakes) { w.admitEr = errors.New("synthetic lookup failure") }, orchestrator.ErrNoInputReceived},
		{"a session with no tenant", planned, d, orchestrator.Session{PrincipalID: "usr_01"}, turn, nil, orchestrator.ErrNoSession},
		{"a state the write path cannot resume from", orchestrator.Investigation{ID: turn.InvestigationID, State: "WAITING", Version: 5}, d, sess, turn, nil, orchestrator.ErrNotResumable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWfakes()
			if c.fix != nil {
				c.fix(w)
			}
			_, err := newWrite(t, w).ResumeWrite(context.Background(), c.sess, c.turn, c.inv, c.dec)
			if !errors.Is(err, c.want) || w.nExec != 0 || w.nVerify != 0 {
				t.Fatalf("err %v, executes %d, verifies %d; want %v and nothing dispatched or verified", err, w.nExec, w.nVerify, c.want)
			}
		})
	}
}

// Security Reviewer, note (a): a receipt for another grant is not the receipt of this one; and note (e): an answer outside the contract is refused, never guessed.
func TestAReceiptForAnotherGrantOrAnAnswerOutsideTheContractIsRefused(t *testing.T) {
	for name, fix := range map[string]func(*wfakes){
		"a receipt for another grant": func(w *wfakes) {
			w.receipts = []orchestrator.Receipt{{GrantID: "grt_ZZ99", Class: orchestrator.ReceiptApplied}}
		},
		"an unknown receipt class": func(w *wfakes) { w.receipts = []orchestrator.Receipt{{Class: "SUCCEEDED"}} },
		"an unknown verdict":       func(w *wfakes) { w.verdicts = []contracts.EnumsV1Verdict{"SUCCEEDED"} },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWfakes()
			fix(w)
			_, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
			if !errors.Is(err, orchestrator.ErrBadPortAnswer) || w.nExec != 1 || count(w.calls, "record:EXPLAINING") != 0 {
				t.Fatalf("err %v, executes %d; want ErrBadPortAnswer after one execute and no explanation (%v)", err, w.nExec, w.calls)
			}
		})
	}
}

// Security Reviewer, note (e): the Executor, Verifier and Journal receive the session of the run, tenant and principal included.
func TestTheWritePortsReceiveTheSessionOfTheRun(t *testing.T) {
	w := newWfakes()
	if _, err := newWrite(t, w).RunWrite(context.Background(), sess, turn); err != nil {
		t.Fatal(err)
	}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "PLANNED", Version: 5}
	w.progress = orchestrator.Progress{GrantSpent: true, DispatchAttempted: true}
	if _, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11")); err != nil {
		t.Fatal(err)
	}
	for _, port := range []string{"executor", "verifier", "journal"} {
		if got := w.sessions[port]; got != sess {
			t.Errorf("the %s port saw %+v, want %+v", port, got, sess)
		}
	}
}

// Codex P1 on noema#576 (A204, INV-03, INV-12, AGENT-08): ResumeWrite takes the decision from its caller, so before it does anything it asks Bindings whether this decision,
// this grant and this intent belong to this turn: the turn's correlation, the session's tenant and principal. A grant of another same-tenant decision, or a substituted
// decision, never reaches Execute or Verify, and no state move is recorded for it.
func TestAResumeWithADecisionOrGrantNotBoundToTheTurnDoesNothing(t *testing.T) {
	for _, state := range []orchestrator.State{"PLANNED", "EXECUTING", "AWAITING_VERIFICATION"} {
		t.Run(string(state), func(t *testing.T) {
			w := newWfakes()
			w.bindErr = orchestrator.ErrNotBound
			inv := orchestrator.Investigation{ID: turn.InvestigationID, State: state, Version: 5}
			res, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_ZZ99"))
			if !errors.Is(err, orchestrator.ErrNotBound) {
				t.Fatalf("err %v, want ErrNotBound", err)
			}
			if w.nExec != 0 || w.nVerify != 0 || count(w.calls, "journal:grt_ZZ99") != 0 {
				t.Fatalf("calls %v: nothing may be executed, verified or read for an unbound grant", w.calls)
			}
			if res.Investigation.State != state || res.Investigation.Version != 5 {
				t.Errorf("the projection moved to %s v%d for an unbound decision", res.Investigation.State, res.Investigation.Version)
			}
		})
	}
}

// What Bindings is asked: the turn's correlation, the decision's ID, the one grant and the intent reference, as the session. Nothing else is trusted from the caller.
func TestAResumeAsksBindingsWithTheTurnsCorrelationTheDecisionTheGrantAndTheIntent(t *testing.T) {
	w := newWfakes()
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED}
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "AWAITING_VERIFICATION", Version: 5}
	if _, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11")); err != nil {
		t.Fatal(err)
	}
	want := orchestrator.Binding{CorrelationID: turn.CorrelationID, DecisionID: "dec_AA11", GrantID: "grt_AA11", IntentRef: "int_AA11"}
	if len(w.bindings) != 1 || w.bindings[0] != want {
		t.Fatalf("bindings asked %+v, want exactly %+v", w.bindings, want)
	}
	if w.sessions["bindings"] != sess {
		t.Errorf("bindings was asked as %+v, want the session of the run %+v", w.sessions["bindings"], sess)
	}
}

// A Bindings that cannot say (an error that is not a refusal) stops the resume before anything runs: no answer, no action.
func TestAResumeWithBindingsThatCannotAnswerExecutesNothing(t *testing.T) {
	w := newWfakes()
	w.bindErr = errors.New("synthetic bindings failure")
	inv := orchestrator.Investigation{ID: turn.InvestigationID, State: "PLANNED", Version: 5}
	_, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, inv, writeDecision("grt_AA11"))
	if err == nil || errors.Is(err, orchestrator.ErrNotBound) || w.nExec != 0 || w.nVerify != 0 {
		t.Fatalf("err %v, executes %d, verifies %d; want an error that is not ErrNotBound and no action", err, w.nExec, w.nVerify)
	}
}

// C1's read of noema#576 (P2, tests that could not fail; REQ-EXE-001, REQ-EXE-006, INV-03, INV-17, AGENT-08). Each test below was mutated against the line it guards.

// `len(d.GrantIDs) != 1` in ResumeWrite: a resume with two grants is refused before Trust's side is asked and before anything moves or is dispatched (a `< 1` check would bind only
// the first grant and let the second ride).
func TestAResumeWithTwoGrantsAsksNobodyAndDoesNothing(t *testing.T) {
	w := newWfakes()
	planned := orchestrator.Investigation{ID: turn.InvestigationID, State: "PLANNED", Version: 5}
	_, err := newWrite(t, w).ResumeWrite(context.Background(), sess, turn, planned, writeDecision("grt_AA11", "grt_BB22"))
	if !errors.Is(err, orchestrator.ErrNoGrant) || len(w.bindings) != 0 || w.nExec != 0 || w.nVerify != 0 || len(w.changes) != 0 {
		t.Fatalf("err %v, bindings asked %d, executes %d, verifies %d, moves %d; want ErrNoGrant and nothing else", err, len(w.bindings), w.nExec, w.nVerify, len(w.changes))
	}
}

// An ALLOW that is a read (`Read: true`) goes to EXPLAINING and never to a write: no grant is needed, nothing is executed, and the explanation is the answer.
func TestAnAllowedReadGoesToExplainingAndNeverExecutes(t *testing.T) {
	w := newWfakes()
	d := writeDecision()
	d.Read = true
	w.decisions = []orchestrator.Decision{d}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil || w.nExec != 0 || w.nVerify != 0 || !containsInOrder(states(w.changes), "EVALUATING", "EXPLAINING") || res.Investigation.State != "COMPLETED" {
		t.Fatalf("err %v, executes %d, final %s, states %v; want EVALUATING then EXPLAINING, COMPLETED and no write", err, w.nExec, res.Investigation.State, states(w.changes))
	}
}

// A decision that does not name its intent is the intent the evaluation was made on: a recovery re-evaluates that intent, never an empty one.
func TestADecisionWithNoIntentKeepsTheIntentOfTheEvaluation(t *testing.T) {
	w := newWfakes()
	noIntent := func(g string) orchestrator.Decision { d := writeDecision(g); d.IntentRef = ""; return d }
	w.decisions = []orchestrator.Decision{noIntent("grt_AA11"), noIntent("grt_BB22")}
	w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptApplied}, {GrantID: "grt_BB22", Class: orchestrator.ReceiptApplied}}
	w.verdicts = []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictACHIEVED}
	if _, err := newWrite(t, w).RunWrite(context.Background(), sess, turn); err != nil {
		t.Fatal(err)
	}
	if len(w.intents) != 2 || w.intents[0] != "int_AA11" || w.intents[1] != "int_AA11" {
		t.Fatalf("evidence was read for %v; want the interpreter's intent int_AA11 both times", w.intents)
	}
}

// A216, A217, A224, docs#206 option (b) (relayed, not yet committed; INV-03, AGENT-08, REQ-RCV-003): a spent dispatch budget is its own receipt class. Nothing was dispatched, so
// the runner does not verify; it takes the existing arrow PLANNED to EVALUATING (as for a voided grant) and asks Trust again, whose own decision (T12, noema#572) is ESCALATE. This
// replaces the test that pinned the old stop in PLANNED.
func TestASpentDispatchBudgetReEvaluatesAndTrustEscalatesByTheExistingArrows(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), {ID: "dec_ZZ99", Outcome: contracts.EnumsV1DecisionOutcomeESCALATE}}
	w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptBudgetSpent}}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil {
		t.Fatalf("err %v, want nil: Trust's ESCALATE ends the run", err)
	}
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "PLANNED", "EVALUATING", "ESCALATING"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "ESCALATING" {
		t.Fatalf("states %v, final %s; want %v", states(w.changes), res.Investigation.State, want)
	}
	if w.nExec != 1 || w.nVerify != 0 || w.nDecide != 2 || len(w.snapshots) != 2 || w.snapshots[0] == w.snapshots[1] {
		t.Errorf("executes %d, verifies %d, decisions %d, snapshots %v; want 1, 0, 2 and a fresh snapshot: nothing dispatched again, nothing verified, Trust asked again", w.nExec, w.nVerify, w.nDecide, w.snapshots)
	}
}

// The re-evaluation is taken once per spent receipt, and a later write that is applied completes as after a void: the arrow is the void arrow, not a stop.
func TestASpentDispatchBudgetReceiptTakesPlannedToEvaluatingOnce(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22")}
	w.receipts = []orchestrator.Receipt{{GrantID: "grt_AA11", Class: orchestrator.ReceiptBudgetSpent}, {GrantID: "grt_BB22", Class: orchestrator.ReceiptApplied}}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if err != nil {
		t.Fatal(err)
	}
	want := []orchestrator.State{"INTERPRETING", "EVALUATING", "PLANNED", "EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "EXPLAINING", "COMPLETED"}
	if !reflect.DeepEqual(states(w.changes), want) || res.Investigation.State != "COMPLETED" {
		t.Fatalf("states %v, final %s; want %v", states(w.changes), res.Investigation.State, want)
	}
	if count(w.calls, "verify:grt_AA11") != 0 || w.nVerify != 1 {
		t.Errorf("the spent grant was verified or the verifier ran %d times: %v", w.nVerify, w.calls)
	}
}

// Loop guard: the run counts each spent receipt like a void (u.voids), so re-evaluation is bounded by MaxDispatchesPerKey. If Trust still allows a write at the limit (a defect of
// the decision) the run stops with ErrRecoveryBudgetSpent in EVALUATING, executes nothing more, and never verifies.
func TestARepeatedSpentDispatchBudgetDoesNotLoopAndStopsAtTheLimit(t *testing.T) {
	w := newWfakes()
	w.decisions = []orchestrator.Decision{writeDecision("grt_AA11"), writeDecision("grt_BB22"), writeDecision("grt_CC33"), writeDecision("grt_DD44")}
	w.receipts = []orchestrator.Receipt{{Class: orchestrator.ReceiptBudgetSpent}}
	res, err := newWrite(t, w).RunWrite(context.Background(), sess, turn)
	if !errors.Is(err, orchestrator.ErrRecoveryBudgetSpent) {
		t.Fatalf("err %v, want ErrRecoveryBudgetSpent", err)
	}
	if w.nExec != orchestrator.PERDMaxDispatchesPerKey || w.nDecide != orchestrator.PERDMaxDispatchesPerKey+1 || w.nVerify != 0 || res.Investigation.State != "EVALUATING" {
		t.Errorf("executes %d, decisions %d, verifies %d, final %s; want %d, %d, 0, EVALUATING", w.nExec, w.nDecide, w.nVerify, res.Investigation.State, orchestrator.PERDMaxDispatchesPerKey, orchestrator.PERDMaxDispatchesPerKey+1)
	}
}
