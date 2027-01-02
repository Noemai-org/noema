package orchestrator

import (
	"context"
	"fmt"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// WriteRunner is the Runner plus the write path of US-01 and US-06 (STM-01, A204). The state of an investigation is a projection and the Record is the truth: the
// runner records EXECUTING after Execute returns, asks the Journal what the Record holds for a grant (GRANT_SPENT, DISPATCH_ATTEMPTED), and ResumeWrite continues
// from the stored projection, never from zero. It decides, executes and verifies nothing itself: Trust, the Executor and the Verifier do.
type WriteRunner struct {
	*Runner
	w   WritePorts
	cfg WriteConfig
}

// NewWriteRunner refuses a Runner that does not build and any missing write port.
func NewWriteRunner(m *Machine, p Ports, w WritePorts, cfg WriteConfig) (*WriteRunner, error) {
	r, err := NewRunner(m, p)
	if err != nil {
		return nil, err
	}
	if w.Executor == nil || w.Verifier == nil || w.Journal == nil || w.Bindings == nil {
		return nil, fmt.Errorf("%w: a write port is missing", ErrNotWired)
	}
	if cfg.MaxDispatchesPerKey < 1 {
		return nil, fmt.Errorf("%w: the dispatch limit per key must be at least 1", ErrNotWired)
	}
	return &WriteRunner{Runner: r, w: w, cfg: cfg}, nil
}

// RunWrite runs a turn whose decision may write. It takes the same path as RunRead to EVALUATING; an ALLOW that writes then walks PLANNED, EXECUTING and
// AWAITING_VERIFICATION. A verdict of ACHIEVED explains and completes; PENDING_EXTERNAL waits for the outcome; COMPENSATED is recorded as RECOVERING and the run stops
// with ErrCompensated (a new grant could apply the same write twice, INV-07, A224); any other verdict, UNKNOWN included (A1432), goes to RECOVERING and back to EVALUATING, where Trust decides
// again on a fresh evidence snapshot and issues a new grant (INV-17, AGENT-08). Before Trust is asked again the runner counts the dispatches of the logical key from the Record (the Journal) and stops with
// ErrRecoveryBudgetSpent at the configured limit, PERD's 2 per key (A216); a limit it was not given is no limit at all, so there is none by default. A grant is never dispatched
// twice. Every move is recorded before the run goes on (PERD 32.4, EC-E16).
func (w *WriteRunner) RunWrite(ctx context.Context, s Session, t Turn) (Result, error) {
	if err := w.admit(ctx, s, t); err != nil {
		return Result{}, err
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID) // as RunRead: every port is called under the turn's own correlation (REQ-AUD-004)
	ctx = WithTurnID(ctx, t.RequestID)                    // and under the turn's request ID, which keys an ESCALATE Trust records before the policy was evaluated (A1254, A581)
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: Investigation{ID: t.InvestigationID, State: "RECEIVED"}}, w: w}
	if err := u.move("INTERPRETING"); err != nil {
		return u.result(""), err
	}
	in, err := w.p.Interpreter.Interpret(ctx, s, t)
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: interpret: %w", err)
	}
	switch in.Kind {
	case GateFailed:
		return u.finish("REJECTED_AT_GATE")
	case NeedsClarification:
		return u.askUnresolved(in.IntentRef)
	case Admitted:
	default:
		return u.result(""), fmt.Errorf("%w: interpretation kind %q", ErrBadPortAnswer, in.Kind)
	}
	if err := u.move("EVALUATING"); err != nil {
		return u.result(""), err
	}
	return u.evaluate(in.IntentRef)
}

// admit checks the session, the turn and the recorded INPUT_RECEIVED it names, as RunRead does before it records or runs anything (A161). The checks repeat
// RunRead's; folding them into one function is a refactor for its own PR (debt).
func (w *WriteRunner) admit(ctx context.Context, s Session, t Turn) error {
	return w.admitOn(ctx, s, t, inputReceived)
}

// admitOn is admit on a recorded event of one of the kinds given: the same session, turn and Record checks, whatever the kind. Only a continuation after a confirmation
// takes a PROPOSAL_RECEIVED as well (BEN-39 P6b, A1678, A1684): an agent's proposal was admitted on it, and its investigation keeps that reference.
func (w *WriteRunner) admitOn(ctx context.Context, s Session, t Turn, kinds ...string) error {
	if s.TenantID == "" || s.PrincipalID == "" {
		return ErrNoSession
	}
	if t.Text == "" || !plainID(t.InvestigationID) || !plainID(t.CorrelationID) || !requestID.MatchString(t.RequestID) {
		return ErrBadTurn
	}
	if !recordEventID.MatchString(t.InputReceivedRef) {
		return ErrNoInputReceived
	}
	a, err := w.p.Admissions.Lookup(ctx, s, t.InputReceivedRef)
	if err != nil {
		return fmt.Errorf("%w: lookup: %w", ErrNoInputReceived, err)
	}
	if !slices.Contains(kinds, a.EventType) || a.TenantID != s.TenantID || a.PrincipalID != s.PrincipalID || a.CorrelationID != t.CorrelationID || a.RequestID != t.RequestID {
		return ErrNoInputReceived
	}
	return nil
}

// ResumeWrite continues an investigation from its stored projection after a crash (A204). inv is what the store holds (state and version), d is the recorded
// decision. The recovery count is derived from the Record, so a resume cannot reset it. From PLANNED it asks the Journal: a grant that is not spent is executed, and a grant the
// Record shows as spent is never spent or dispatched again; the run verifies it by key. From EXECUTING and AWAITING_VERIFICATION it verifies by key. From RECOVERING
// and EVALUATING it asks Trust again (A1434) and takes only a handoff or a hold, never executing the recorded grant or a new one. Any other state is ErrNotResumable. A Journal that cannot be read stops the run before anything is dispatched.
func (w *WriteRunner) ResumeWrite(ctx context.Context, s Session, t Turn, inv Investigation, d Decision) (Result, error) {
	return w.resume(ctx, s, t, inv, d, false)
}

// resume is ResumeWrite, and RecoverWrite when recovering is set: a recovery takes only a handoff or a hold from its first question to Trust on, and spends no grant.
func (w *WriteRunner) resume(ctx context.Context, s Session, t Turn, inv Investigation, d Decision, recovering bool) (Result, error) {
	// The caller's inputs are not trusted: the turn must be this tenant's recorded input, the stored projection this turn's investigation, and the decision must name
	// one plain grant and the intent it was made on. Bindings then proves the decision, grant and intent against what Trust recorded.
	if err := w.admit(ctx, s, t); err != nil {
		return Result{}, err
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	ctx = WithTurnID(ctx, t.RequestID)
	if inv.ID != t.InvestigationID {
		return Result{}, ErrBadTurn
	}
	if len(d.GrantIDs) != 1 || !plainID(d.GrantIDs[0]) {
		return Result{}, ErrNoGrant
	}
	if d.IntentRef == "" {
		return Result{}, ErrBadTurn
	}
	// The decision and the grant are the caller's: before anything is read, moved or dispatched, the Trust side proves they are this turn's (Codex P1 on noema#576).
	if err := w.w.Bindings.Bound(ctx, s, Binding{CorrelationID: t.CorrelationID, DecisionID: d.ID, GrantID: d.GrantIDs[0], IntentRef: d.IntentRef}); err != nil {
		return Result{Investigation: inv}, fmt.Errorf("orchestrator: bindings: %w", err)
	}
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: inv}, w: w, holdOnly: recovering}
	switch inv.State {
	case "PLANNED":
		p, err := w.w.Journal.Progress(ctx, s, inv.ID, d.GrantIDs[0])
		if err != nil {
			return u.result(""), fmt.Errorf("orchestrator: journal: %w", err)
		}
		if !p.GrantSpent && !p.DispatchAttempted {
			if recovering {
				return u.result(""), fmt.Errorf("%w: a recovery never spends a grant", ErrNotResumable)
			}
			return u.execute(d)
		}
		if err := u.move("EXECUTING"); err != nil {
			return u.result(""), err
		}
		return u.awaitVerification(d)
	case "EXECUTING":
		return u.awaitVerification(d)
	case "AWAITING_VERIFICATION":
		return u.verify(d)
	case "RECOVERING":
		// A1434 (gap 3): the verdict was stored and RECOVERING recorded, then the run stopped. Unless the verdict is COMPENSATED, the existing arrow RECOVERING to EVALUATING is taken and Trust decides again; the
		// recorded grant is never executed again, and no new write is taken on a resume (holdOnly): a handoff or a hold ends it, anything else stops for a person with the new
		// grant unspent. Its dispatches are counted from the Record (u.lastGrant), so a resume cannot reset the budget.
		// The verdict that put the run in RECOVERING is read again by the grant's key (a read, never a write): COMPENSATED keeps its stop (A1435); any other goes on.
		u.lastGrant, u.holdOnly = d.GrantIDs[0], true
		v, err := u.w.w.Verifier.Verify(u.ctx, u.s, d.ID, d.GrantIDs[0])
		if err != nil {
			return u.result(""), fmt.Errorf("orchestrator: verify: %w", err)
		}
		if v == contracts.EnumsV1VerdictCOMPENSATED {
			return u.result(""), ErrCompensated
		}
		if err := u.move("EVALUATING"); err != nil {
			return u.result(""), err
		}
		return u.evaluate(d.IntentRef)
	case "EVALUATING":
		u.lastGrant, u.holdOnly = d.GrantIDs[0], true
		return u.evaluate(d.IntentRef)
	}
	return u.result(""), fmt.Errorf("%w: %s", ErrNotResumable, inv.State)
}

// ContinueAfterConfirmation takes an investigation that waits for a confirmation to its next fresh evaluation once the Record holds the ACCEPT (STM-01: AWAITING_CONFIRMATION to
// EVALUATING on ACCEPT; INV-25; A186). The runner reads nothing about the answer: it moves, reads the evidence again (a new snapshot) and asks Trust, which finds the stored answer and
// the packet it was given for the new nine-value binding and decides. A grant, if Trust issues one, is a new grant of this decision; the one the first decision never had is not
// reused. Any other state is ErrNotResumable: nothing moves, so a second call for the same answer does nothing. inv is what the store holds (state and version); intentRef is the
// intent the confirmation request recorded. The turn's recorded receipt is a Mode 1 INPUT_RECEIVED or, for an agent's proposal, its PROPOSAL_RECEIVED (BEN-39 P6b, A1678,
// A1684): who may answer is Trust's and the confirmation route's check, made before the ACCEPT is recorded, and nothing here relaxes it.
func (w *WriteRunner) ContinueAfterConfirmation(ctx context.Context, s Session, t Turn, inv Investigation, intentRef string) (Result, error) {
	if err := w.admitOn(ctx, s, t, inputReceived, proposalReceived); err != nil {
		return Result{}, err
	}
	if inv.ID != t.InvestigationID || intentRef == "" {
		return Result{}, ErrBadTurn
	}
	if inv.State != "AWAITING_CONFIRMATION" {
		return Result{Investigation: inv}, fmt.Errorf("%w: %s", ErrNotResumable, inv.State)
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	ctx = WithTurnID(ctx, t.RequestID)
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: inv}, w: w}
	if err := u.move("EVALUATING"); err != nil {
		return u.result(""), err
	}
	return u.evaluate(intentRef)
}

// OverridePrior says what the hold's state on the Record is. ExecutionState is the hold's execution state as the Record holds it (NOT_COMMITTED, NOT_SENT or SENT_RESULT_UNKNOWN); LastGrant is the grant the
// earlier write was made under, from which the run counts its dispatches on the Record. Only a state that PROVES nothing was sent (NOT_COMMITTED, NOT_SENT) lets the run take the ordinary write path; an unknown
// write verdict, an empty state and a state nobody defined all default to holdOnly (R33, AGENT-20: the safer reading).
type OverridePrior struct {
	ExecutionState string
	LastGrant      string
}

func (p OverridePrior) provenUnsent() bool {
	return p.ExecutionState == "NOT_COMMITTED" || p.ExecutionState == "NOT_SENT"
}

// ContinueAfterOverride takes an investigation that Trust could not decide (BLOCKED_UNKNOWN) to a fresh evaluation once the Record holds an operator's override of its hold (R22 and R33, the Architect's rulings of
// 2 Jan 2027; UI-08, O9; REQ-TRU-017; INV-01, INV-03, INV-07, INV-17; AGENT-08). It is the confirmation's twin with two differences: the state is BLOCKED_UNKNOWN and no other (WAITING and ESCALATING are excluded),
// and unless the hold's state on the Record proves that nothing was sent, the run is holdOnly and carries the last grant (R33): Trust may hand off or hold again, a new write is never handed to the Executor, and the unknown outcome stays for a person.
// A second write needs a verified "not applied" result and a new grant, which is another path. The runner reads nothing about the override: it moves, reads the evidence again (a new snapshot) and asks Trust,
// which decides with no model on the path. The move does not use the timer's budget; the override is spent once by trust/held.Release. Any other state is ErrNotResumable: nothing moves. The caller checks the
// release's preconditions before it calls (the hold's state, the intent hash and the hold's age, trust/held.Release), never this method. The turn's receipt is the investigation's own recorded input (A161), and the
// session is the requester's, never the operator's (INV-12).
func (w *WriteRunner) ContinueAfterOverride(ctx context.Context, s Session, t Turn, inv Investigation, intentRef string, prior OverridePrior) (Result, error) {
	if err := w.admitOn(ctx, s, t, inputReceived, proposalReceived); err != nil {
		return Result{}, err
	}
	if inv.ID != t.InvestigationID || intentRef == "" || (prior.ExecutionState == "SENT_RESULT_UNKNOWN" && prior.LastGrant == "") {
		return Result{}, ErrBadTurn
	}
	if inv.State != "BLOCKED_UNKNOWN" {
		return Result{Investigation: inv}, fmt.Errorf("%w: %s", ErrNotResumable, inv.State)
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	ctx = WithTurnID(ctx, t.RequestID)
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: inv}, w: w}
	if !prior.provenUnsent() {
		u.lastGrant, u.holdOnly = prior.LastGrant, true
	}
	if err := u.move("EVALUATING"); err != nil {
		return u.result(""), err
	}
	return u.evaluate(intentRef)
}

// wrun is a run with the write path's budget.
type wrun struct {
	run
	w         *WriteRunner
	lastGrant string // the grant of the round that just ended; the recovery count is derived from the Record by it
	voids     int    // grants voided before they were spent: they leave no GRANT_SPENT on the Record, so this run counts them
	decided   func() // a proposal run's hook, called once when Trust's first decision is recorded (A1727); nil for Mode 1
	// holdOnly is set by an UNKNOWN verdict in this run, by a resume from RECOVERING or EVALUATING (the resumed run does not know the verdict it recovers from, so it takes the
	// safer reading), and by every recovery (A1953): from then on only the decisions of holdOnlyArrow are taken.
	holdOnly bool
}

// holdOnlyArrow is what the runner takes after an UNKNOWN verdict: a handoff (ESCALATE, A1437's governed ESCALATE among them) or a hold (WAIT, UNKNOWN). None of them dispatches or
// closes the investigation on an outcome that is not known (REQ-STM-002, BD-10).
var holdOnlyArrow = map[contracts.EnumsV1DecisionOutcome]bool{
	contracts.EnumsV1DecisionOutcomeESCALATE: true,
	contracts.EnumsV1DecisionOutcomeWAIT:     true,
	contracts.EnumsV1DecisionOutcomeUNKNOWN:  true,
}

// evaluate is EVALUATING: read evidence, ask Trust, take the arrow. Each return here is a fresh evaluation on a fresh snapshot.
func (u *wrun) evaluate(intentRef string) (Result, error) {
	exhausted, err := u.budgetSpent()
	if err != nil {
		return u.result(""), err
	}
	ev, err := u.r.p.Evidence.Read(u.ctx, u.s, intentRef)
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: evidence: %w", err)
	}
	d, err := u.r.p.Trust.Decide(u.ctx, u.s, intentRef, ev)
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: decide: %w", err)
	}
	// The proposal's run hold ends here only when Trust's decision is committed to the Record: the intake appends it before it answers and returns its ID
	// (A1727; A1771 on noema#1589). An outcome Trust did not record (no ID: UNKNOWN, a REJECT before T13, a CLARIFY with no facts) keeps the hold until the
	// run ends, as before A1727.
	if f := u.decided; f != nil && d.ID != "" {
		u.decided = nil
		f()
	}
	if d.IntentRef == "" {
		d.IntentRef = intentRef
	}
	if u.holdOnly && !holdOnlyArrow[d.Outcome] {
		// A1432 with REQ-STM-002 and AGENT-08 (the safer reading, AGENT-20): after an UNKNOWN verdict, or on a resume from RECOVERING or EVALUATING, the earlier write may have taken effect. The runner takes only a handoff or a hold;
		// a new write, a read that would complete, a confirmation or a rejection would apply the write twice or close an unknown outcome. It stops here, with the decision's grant
		// never handed to the Executor (it expires by TTL), and the unknown outcome stays for a person.
		return u.result(""), ErrOutcomeUnknown
	}
	if d.Outcome == contracts.EnumsV1DecisionOutcomeREJECT {
		if res, done, err := u.run.explainReject(d); done {
			return res, err
		}
	}
	if to, ok := decisionArrow[d.Outcome]; ok {
		u.until, u.contra = d.WaitUntil, d.Contradicted
		res, err := u.finish(to)
		if err != nil || d.Outcome != contracts.EnumsV1DecisionOutcomeESCALATE {
			return res, err
		}
		return u.handedOff(intentRef, d)
	}
	if d.Outcome != contracts.EnumsV1DecisionOutcomeALLOW {
		return u.result(""), fmt.Errorf("%w: decision outcome %q", ErrBadPortAnswer, d.Outcome)
	}
	if d.Read {
		if err := u.move("EXPLAINING"); err != nil {
			return u.result(""), err
		}
		return u.explain(d)
	}
	if len(d.GrantIDs) != 1 {
		return u.result(""), ErrNoGrant
	}
	if exhausted {
		// Trust allowed another write although the key's dispatches have reached the limit: PERD REQ-RCV-003 makes ESCALATE the result there. The runner does not
		// execute it and does not decide in Trust's place; the grant that was issued is never spent (a defect of the decision, reported by this error).
		return u.result(""), ErrRecoveryBudgetSpent
	}
	if err := u.move("PLANNED"); err != nil {
		return u.result(""), err
	}
	return u.execute(d)
}

// execute spends and dispatches the decision's one grant. EXECUTING is recorded after Execute returns, so a crash before it leaves PLANNED and the Journal says
// what happened. An error from the Executor stops the run: the write may have been dispatched, and only the Record can say.
func (u *wrun) execute(d Decision) (Result, error) {
	u.lastGrant = d.GrantIDs[0]
	rc, err := u.w.w.Executor.Execute(u.ctx, u.s, d.GrantIDs[0])
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: execute: %w", err)
	}
	if rc.GrantID != d.GrantIDs[0] {
		return u.result(""), fmt.Errorf("%w: a receipt for grant %q, not %q", ErrBadPortAnswer, rc.GrantID, d.GrantIDs[0])
	}
	switch rc.Class {
	case ReceiptVoided, ReceiptBudgetSpent, ReceiptSlotHeld:
		// Voided: the grant was voided before it was spent. Budget spent: the database refused the dispatch because the key's budget is used up (A153, A216). Slot held: an earlier write holds the effect slot (A986). In each nothing was
		// dispatched, so there is nothing to verify, and the grant that was issued is never spent (it expires by TTL). The runner takes the existing arrow PLANNED to EVALUATING
		// and asks Trust again (docs#206 option b, relayed, not yet committed: no new arrow). Trust's own T12 then decides ESCALATE (noema#572), which EVALUATING to ESCALATING
		// follows. All count in u.voids, so the re-evaluations are bounded by MaxDispatchesPerKey; if Trust still allows a write at the limit, evaluate stops with ErrRecoveryBudgetSpent.
		if err := u.move("EVALUATING"); err != nil {
			return u.result(""), err
		}
		u.voids++
		return u.evaluate(d.IntentRef)
	case ReceiptApplied, ReceiptUnknown:
	default:
		return u.result(""), fmt.Errorf("%w: receipt class %q", ErrBadPortAnswer, rc.Class)
	}
	if err := u.move("EXECUTING"); err != nil {
		return u.result(""), err
	}
	return u.awaitVerification(d)
}

// awaitVerification takes EXECUTING to AWAITING_VERIFICATION (any receipt, a lost reply included) and verifies.
func (u *wrun) awaitVerification(d Decision) (Result, error) {
	if err := u.move("AWAITING_VERIFICATION"); err != nil {
		return u.result(""), err
	}
	return u.verify(d)
}

// verify asks the Verifier for the verdict by the grant's key. It never executes.
func (u *wrun) verify(d Decision) (Result, error) {
	u.lastGrant = d.GrantIDs[0]
	v, err := u.w.w.Verifier.Verify(u.ctx, u.s, d.ID, d.GrantIDs[0])
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: verify: %w", err)
	}
	switch v {
	case contracts.EnumsV1VerdictACHIEVED:
		if err := u.move("EXPLAINING"); err != nil {
			return u.result(""), err
		}
		return u.explain(d)
	case contracts.EnumsV1VerdictPENDINGEXTERNAL:
		return u.finish("AWAITING_EXTERNAL_OUTCOME")
	case contracts.EnumsV1VerdictCOMPENSATED:
		// COMPENSATED (A224, relayed): the write happened and was then undone; a new grant could apply it a second time, so the run is recorded as RECOVERING and stops here.
		// The verifier never produces it (A1435): no rule is added for it.
		if err := u.move("RECOVERING"); err != nil {
			return u.result(""), err
		}
		return u.result(""), ErrCompensated
	case contracts.EnumsV1VerdictUNKNOWN, contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictPARTIALLYACHIEVED:
		// A1432: UNKNOWN continues like NOT_ACHIEVED. Trust decides again on a fresh snapshot; the first grant is never executed again (AGENT-08). For a governed write the gate
		// reads the action's effect slot: an earlier dispatch whose outcome is unresolved is "not established", a governed ESCALATE with no new grant (A1437).
		if v == contracts.EnumsV1VerdictUNKNOWN {
			u.holdOnly = true
		}
		if err := u.move("RECOVERING"); err != nil {
			return u.result(""), err
		}
		if err := u.move("EVALUATING"); err != nil {
			return u.result(""), err
		}
		return u.evaluate(d.IntentRef)
	}
	return u.result(""), fmt.Errorf("%w: verdict %q", ErrBadPortAnswer, v)
}

// explain is EXPLAINING: ask for the answer and complete, or end in EXPLAINING_BLOCKED when the validator blocks it.
func (u *wrun) explain(d Decision) (Result, error) {
	ex, err := u.r.p.Explainer.Explain(u.ctx, u.s, d.ID)
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: explain: %w", err)
	}
	if ex.Blocked {
		return u.finish("EXPLAINING_BLOCKED")
	}
	if err := u.move("COMPLETED"); err != nil {
		return u.result(""), err
	}
	return u.result(ex.Text), nil
}

// budgetSpent is the recovery budget of PERD REQ-RCV-003 and ruling A216: at most cfg.MaxDispatchesPerKey dispatches per logical key. The count is derived from the
// Record (GRANT_SPENT events of the last grant's idempotency key, through the Journal), so a crash and a resume cannot reset it. When it is spent the run still asks
// Trust: REQ-RCV-003 makes ESCALATE the result there, taken by the existing arrows (EVALUATING to ESCALATING by that decision, then ESCALATED once the handoff is verified, A1869), and
// the runner never decides it. It only refuses to execute any other allowed write.
func (u *wrun) budgetSpent() (bool, error) {
	if u.voids >= u.w.cfg.MaxDispatchesPerKey {
		return true, nil
	}
	if u.lastGrant == "" {
		return false, nil
	}
	p, err := u.w.w.Journal.Progress(u.ctx, u.s, u.inv.ID, u.lastGrant)
	if err != nil {
		return false, fmt.Errorf("orchestrator: journal: %w", err)
	}
	return p.KeyDispatches >= u.w.cfg.MaxDispatchesPerKey, nil
}
