package intake

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// reasonNoRunnable is the core reason code of a first evaluation with no runnable capability (A531).
const reasonNoRunnable = "NO_RUNNABLE_CAPABILITY"

// reasonUnverifiedWrite is the reason of the ESCALATE of a write that was acknowledged and whose postcondition is not verified (PERD 30.2, A1549 D-2). The closed list of core reasons has no
// code of its own for it, and adding one is a contract change (AGENT-15); this one states the truth without claiming more: what is on the Record does not establish the effect. The Record's
// VERDICT and RECOVERY_REQUESTED events of the correlation carry the exact reason, POSTCONDITION_UNVERIFIED.
const reasonUnverifiedWrite = "INSUFFICIENT_EVIDENCE"

// Errors of T10 to T12. None is a decision: the evaluation turns each into UNKNOWN INTERNAL_ERROR at the step (INV-16).
var (
	errNotReady   = errors.New("intake: the step ran before the evaluation held what it needs")
	errNoSnapshot = errors.New("intake: there is no sealed evidence snapshot to reconcile")
	errNoMapping  = errors.New("intake: the target is frozen for this capability and the pack maps nothing to escalate with")
	errAnswer     = errors.New("intake: a port gave an answer the step cannot use")
	// the two refusals of a continuation (TRU-14): not decisions, so they end the evaluation in UNKNOWN INTERNAL_ERROR like any other step failure (INV-16)
	errStepNotWrite   = errors.New("intake: a continuation was asked for an intent that leads to no write")
	errStepNotAllowed = errors.New("intake: the continuation's capability is not authorized and runnable now")
	errNoHandoff      = errors.New("intake: no authorized capability is runnable and the pack routes no handoff for it")
)

// packReason makes the reason code `<vertical>.reason.<name>` a pack gave (T10 and T12 take nothing else from a pack, and core codes are never a pack's to give).
func packReason(code string) (decide.ReasonCode, error) {
	vertical, _, _ := strings.Cut(code, ".")
	return decide.Pack(vertical, code)
}

// ruleReason makes the reason code of a policy rule, which is a core code or a pack code.
func ruleReason(code string) (decide.ReasonCode, error) {
	if r, err := decide.Core(code); err == nil {
		return r, nil
	}
	return packReason(code)
}

// layers are the authority layers of a decision made after the technical layer (T6) and the business checks (T8, T10) passed.
func layers(policyResult decide.LayerResult) decide.Authority {
	return decide.Authority{Technical: decide.Pass, Policy: policyResult, Business: decide.Pass}
}

// t10: reconcile the sealed snapshot; escalate with the pack's reason code when the pack maps the classification to ESCALATE (a contradiction, an unknown outcome),
// and when the target is frozen for the requested capability (REQ-RES-002).
func (e *evaluation) t10(ctx context.Context) decide.StepResult {
	r, err := e.resolved()
	if err != nil {
		return decide.FailStep(err)
	}
	if e.snapshotID == "" {
		return decide.FailStep(errNoSnapshot)
	}
	rec, err := e.svc.Ports.Reconciler.Reconcile(ctx, e.req.Session.TenantID, e.snapshotID)
	if err != nil {
		return decide.FailStep(err)
	}
	if rec.Classification == "" {
		return decide.FailStep(errAnswer)
	}
	e.classification = rec.Classification
	if rec.Classification == reconcile.InsufficientEvidence { // the record is unclear: a handoff says so and names no target (A2044)
		e.targetConfirmed = false
	}
	e.original = clonePlanMagnitude(rec.OriginalMagnitude)
	e.sealedFacts = cloneStrings(rec.SealedFacts)
	if rec.FactStatus != "" { // an adapter that names no fact status gives the Record nothing to say, so no event is made up
		e.reconciliation = &RecordReconciliation{Classification: string(rec.Classification), FactStatus: rec.FactStatus, Source: rec.Source}
	}
	if err := e.keepFreeze(rec); err != nil {
		return decide.FailStep(err)
	}
	rec.Frozen, rec.AllowedUnderFreeze = reconcile.WriteFreeze(rec.Classification, rec.Frozen, rec.AllowedUnderFreeze) // a confirmed compensation freezes the target and allows no write (A789, A1965)
	e.frozen, e.allowedUnderFreeze = rec.Frozen, append([]string(nil), rec.AllowedUnderFreeze...)                      // T14 checks the plan's capabilities against the freeze
	if rec.WaitUntil != 0 {
		// REQ-RES-005 (interim, relayed): every disagreement is still inside its convergence window, so the answer waits: no write and no verdict until the end of the window. A waiting answer is
		// neither a verdict nor a freeze (INV-20), so one that names a settled classification, a freeze or an end that is not in the future is a defect and fails closed (INV-16). PERD 23.3 lets
		// only T11 end an evaluation in WAIT, so T10 goes on with the end of the window and T11 ends in WAIT before it asks the policy anything.
		if rec.WaitUntil <= e.now || rec.Frozen || rec.Classification != reconcile.InsufficientEvidence {
			return decide.FailStep(errAnswer)
		}
		e.waitUntil = rec.WaitUntil
		return decide.Continue()
	}
	if rec.EscalateReason == "" {
		// Nothing maps this classification to an escalation. A frozen target: reads of a settled state continue, and a write the freeze blocks is refused, as a typed refusal and not an internal
		// error (A225, A254: TARGET_FROZEN); an intent that names no capability asks for no write (the plan's capabilities are checked against the freeze again at T14). Any other
		// target goes on only on a settled classification.
		if rec.Frozen {
			if e.capability != nil && freezeBlocks(rec, e.capability) {
				if late, err := e.lateAcceptOverCompensation(ctx, rec); err != nil {
					return decide.FailStep(err)
				} else if late {
					return decide.Continue() // to T13, which refuses it
				}
				return escalateCore(r, "TARGET_FROZEN", decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.Pass})
			}
			if e.capability == nil && unclear(rec.Classification) {
				return escalateCore(r, "INSUFFICIENT_EVIDENCE", decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.Pass}) // A1974: no answer is given on a contradiction
			}
			return decide.Continue()
		}
		if unclear(rec.Classification) {
			return escalateCore(r, "INSUFFICIENT_EVIDENCE", decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.Pass})
		}
		if !goesOnUnmapped(rec.Classification) {
			return decide.FailStep(errNoMapping)
		}
		return decide.Continue()
	}
	if pass, err := e.disposedUnderA1256(ctx, rec); err != nil {
		return decide.FailStep(err)
	} else if pass {
		return decide.Continue()
	}
	return escalate(r, rec.EscalateReason, decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.Pass})
}

// inHandoffPlan says whether the pack's escalation plan (A562) holds the capability; without a plan it holds none.
func (e *evaluation) inHandoffPlan(capabilityID string) bool {
	plan := e.svc.Escalation
	return plan != nil && plan.Contains(capabilityID)
}

// evaluationFailedReason is the core reason code of the decision about a failed evaluation (A2315; decide.EvaluateFailed).
const evaluationFailedReason = "EVALUATION_FAILED"

// disposedUnderA1256 reports that a continuation passes T10's escalate branch (A1256, interim): the step is in the pack's escalation plan (A562); the target is not frozen, or the
// pack lists the step's capability for a frozen target (A1965: never after a confirmed compensation, for which WriteFreeze leaves no list), and a contradiction is always frozen; and the disposition the step names is, in the Record and as the session's tenant, an ESCALATE decision of this very
// intent and correlation whose reason codes hold the reason T10 finds now. The snapshot is not compared: the route step re-reads after the create. Anything else escalates as before; a Record
// that cannot be read is an error and the step fails closed. The first evaluation (no step) never passes. T11 and everything after it still apply to the step.
func (e *evaluation) disposedUnderA1256(ctx context.Context, rec Reconciliation) (bool, error) {
	if e.step == nil || e.step.disposition == "" || e.intent == nil || e.svc.Dispositions == nil || !e.inHandoffPlan(e.step.capabilityID) || (rec.Frozen && !slices.Contains(rec.AllowedUnderFreeze, e.step.capabilityID)) ||
		(rec.Classification == reconcile.ContradictoryState && !rec.Frozen) {
		return false, nil
	}
	d, err := e.verifiedDisposition(ctx)
	if err != nil || d == nil {
		return false, err
	}
	// A2315 (OD-P-326, over A1256): a decision about a failed evaluation read nothing, so no reason of a fresh read is compared with it; the handoff follows it. Every guard above still applies.
	return slices.Contains(d.ReasonCodes, rec.EscalateReason) || slices.Contains(d.ReasonCodes, evaluationFailedReason), nil
}

// goesOnUnmapped reports whether a classification the pack maps to nothing lets the evaluation go on. Only the classifications that name a settled, understood state do;
// a contradiction, an unknown outcome, a possible duplicate, an uncertain event order, insufficient evidence and a value that is not a classification at all stop it, so
// the pack may add escalations and is never the only thing between a contradiction and an ALLOW (INV-16, REQ-RES-001; the Security Reviewer's blocking finding on
// noema#570). The split of the twelve into these two sets is accepted by ruling A218, refined by A225: a Partial classification is unsettled and fails closed (both relayed: not on `docs` main yet).
func goesOnUnmapped(c reconcile.Classification) bool {
	switch c {
	case reconcile.SuccessConfirmed, reconcile.RejectedConfirmed, reconcile.CompensationConfirmed, reconcile.OriginAppliedCounterpartUnconfirmed,
		reconcile.FinalityPending, reconcile.CompensationPending:
		return true
	}
	return false
}

// freezeBlocks reports that the target is frozen and the pack does not allow the requested capability under the freeze. It needs a capability: the caller refuses a frozen
// target that names none.
func freezeBlocks(rec Reconciliation, c *Capability) bool {
	if !rec.Frozen || c == nil {
		return false
	}
	_, err := reconcile.NewFreezeGate(rec.AllowedUnderFreeze).Permit(rec.Frozen, c.ID)
	return err != nil
}

// escalateCore is the ESCALATE with one core reason code that Trust itself gives when the pack routes nothing (A225) or the dispatch budget is spent (A224).
func escalateCore(r decide.ResolvedIntent, code string, a decide.Authority) decide.StepResult {
	reason, err := decide.Core(code)
	if err != nil {
		return decide.FailStep(err)
	}
	d, err := r.Escalate(a, reason)
	if err != nil {
		return decide.FailStep(err)
	}
	return decide.Stop(d)
}

// escalateEvidence is the one ESCALATE of T9. Ownership passed at T8 but the business layer is not finished, so only the technical layer is PASS.
func (e *evaluation) escalateEvidence(r decide.ResolvedIntent, code string) decide.StepResult {
	reason, err := decide.Core(code)
	if err != nil {
		return decide.FailStep(err)
	}
	return stopWith(r.Escalate(decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.NotEvaluated}, reason))
}

// escalate is the ESCALATE that a pack reason code asks for.
func escalate(r decide.ResolvedIntent, packCode string, a decide.Authority) decide.StepResult {
	code, err := packReason(packCode)
	if err != nil {
		return decide.FailStep(err)
	}
	d, err := r.Escalate(a, code)
	if err != nil {
		return decide.FailStep(err)
	}
	return decide.Stop(d)
}

// t11: evaluate the tenant's active policy set for every capability a plan may use now, and combine the answers into the one outcome (A306; policy_combine.go). The rules that
// decided are recorded in the basis once, whatever the effect; each effect is its own outcome; no permitting rule is REJECT NO_PERMITTING_RULE (default deny, PERD 23.4); a CONFIRM
// stands only with a PERMIT matched for every capability (INV-03). The Policies port stays the one place policy is evaluated: the intake asks it once for each capability.
func (e *evaluation) t11(ctx context.Context) decide.StepResult {
	r, err := e.resolved()
	if err != nil {
		return decide.FailStep(err)
	}
	if e.bb == nil {
		return decide.FailStep(errNotReady)
	}
	if e.waitUntil != 0 {
		// The reconciliation answer waits inside a convergence window (T10): nothing is asked of the policy and nothing is permitted. The decision is WAIT until the end of the window (REQ-RES-005).
		reason, err := decide.Core("INSUFFICIENT_EVIDENCE")
		if err != nil {
			return decide.FailStep(err)
		}
		d, err := r.Wait(layers(decide.NotEvaluated), e.waitUntil, reason)
		if err != nil {
			return decide.FailStep(err)
		}
		return decide.Stop(d)
	}
	ids, err := e.policyCapabilities(ctx)
	if err != nil {
		return decide.FailStep(err)
	}
	over, err := e.overRate(ctx, ids)
	if err != nil {
		return decide.FailStep(err)
	}
	if ids, err = e.askedCapabilities(ctx, ids); err != nil {
		return decide.FailStep(err)
	}
	answers := make([]PolicyEvaluation, 0, len(ids))
	params := map[string]map[string]string{}
	for _, id := range ids {
		res, err := e.svc.Ports.Policies.Evaluate(ctx, PolicyQuery{TenantID: e.req.Session.TenantID, IntentID: e.intentID, IntentVersion: e.version, IntentNode: e.intent.IntentNode,
			CapabilityID: id, SnapshotID: e.snapshotID, Now: e.now, Facts: e.stepFacts()})
		if err != nil {
			return decide.FailStep(err)
		}
		for _, rule := range res.Rules {
			if rule.RuleID == "" || rule.PolicyID == "" || rule.Version == "" {
				return decide.FailStep(errAnswer)
			}
		}
		for _, v := range res.Versions {
			if v.PolicyID == "" || v.Version == "" {
				return decide.FailStep(errAnswer)
			}
		}
		answers = append(answers, res)
		if res.PermitMatched && len(res.PermitParams) > 0 {
			params[id] = cloneStrings(res.PermitParams) // the winning PERMIT rule's params, for the plan request (TRU-14)
		}
	}
	res, err := combinePolicies(answers)
	if err != nil {
		return decide.FailStep(err)
	}
	d, goOn, err := e.policyOutcome(r, res)
	if err != nil {
		return decide.FailStep(err)
	}
	if err := e.bb.RecordPolicy(res.Rules, res.Versions...); err != nil {
		return decide.FailStep(err)
	}
	e.policyVersions = append([]decide.PolicyVersionRef(nil), res.Versions...)
	if len(params) > 0 {
		e.policyParams = params
	}
	if e.lateAccept != nil && (goOn || d.Outcome() == decide.Reject) { // T13 refuses the late acceptance by name whether or not the policy also rejects, so no gate of a write that could run is asked
		if e.lateLayers = passed(); !goOn {
			e.lateLayers = d.Authority()
		}
		return decide.Continue()
	}
	if goOn {
		e.late.noPolicyConfirm = res.Effect == policy.Permit
		if res.Effect == policy.Confirm {
			e.late.policyConfirmReason = res.ReasonCode // the CONFIRM T13 records says why (A1573)
		}
		if gd, stop, err := e.governedGate(ctx, r); err != nil {
			return decide.FailStep(err)
		} else if stop {
			return decide.Stop(gd)
		}
		// A2320: a clock or the dispatch budget that hands the matter to a person ends the evaluation at T12 with no step, so a capability with no mode setting is not asked about first: a
		// REJECT here would raise nothing (A225, A2121). T12 only reads (clocks, routing, the dispatch count), so it is asked here as it is at step 12; a T12 that fails closed is not a hand-over.
		handsOver := false
		if e.svc.Modes != nil && e.late.needsWrite && e.intent != nil {
			t12 := e.t12(ctx)
			handsOver = !t12.GoesOn() && t12.Err() == nil
		}
		if !handsOver {
			if md, stop, err := e.modeGate(ctx, r); err != nil {
				return decide.FailStep(err)
			} else if stop {
				return decide.Stop(md)
			}
		}
		if over && !e.endsAtT12(ctx) {
			return e.rateLimited(r)
		}
		return decide.Continue()
	}
	if d.Outcome() == decide.Confirm {
		if over {
			return e.rateLimited(r)
		}
		if d, err = e.bb.Attach(d); err != nil {
			return decide.FailStep(err)
		}
	}
	return decide.Stop(d)
}

// policyCapabilities is the capability IDs a write may use: any capability of the authorized set (T14 refuses the rest), sorted. The hourly limit is read for each of them and the policy is asked
// about those that can run now (askedCapabilities); the set is read here once for the evaluation and T12 and T14 reuse it. A read has an empty plan, so only the intent's own capability is asked about, as the
// intent names it (empty when it names none); so does a write whose set is empty, which has nothing but the intent node to be judged by.
func (e *evaluation) policyCapabilities(ctx context.Context) ([]string, error) {
	own := ""
	if e.capability != nil {
		own = e.capability.ID
	}
	if !e.late.needsWrite {
		return []string{own}, nil
	}
	set, err := e.authorizedCapabilities(ctx)
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		return []string{own}, nil
	}
	return set, nil
}

// recordsPolicyConfirm is whether the Confirmations port says it records a policy CONFIRM and creates its request at T13 (A1565); a port that does not say so keeps the CONFIRM terminal at T11.
func (e *evaluation) recordsPolicyConfirm() bool {
	s, ok := e.svc.Ports.Confirmations.(interface{ ServesPolicyConfirm() bool })
	return ok && s.ServesPolicyConfirm()
}

// policyOutcome turns the winning effect into a decision, or reports that the evaluation goes on (a PERMIT that names the rule that permits).
func (e *evaluation) policyOutcome(r decide.ResolvedIntent, res PolicyEvaluation) (d decide.Decision, goOn bool, err error) {
	denied := func() (decide.Decision, bool, error) {
		code, err := decide.Core(policy.NoPermittingRule)
		if err != nil {
			return decide.Decision{}, false, err
		}
		d, err := r.Reject(layers(decide.Fail), code)
		return d, false, err
	}
	var reasons []decide.ReasonCode
	if res.ReasonCode != "" {
		code, err := ruleReason(res.ReasonCode)
		if err != nil {
			return decide.Decision{}, false, err
		}
		reasons = append(reasons, code)
	}
	switch res.Effect {
	case policy.Permit:
		if len(res.Rules) == 0 {
			return denied()
		}
		return decide.Decision{}, true, nil
	case policy.Reject:
		if len(reasons) == 0 {
			return denied()
		}
		d, err := r.Reject(layers(decide.Fail), reasons...)
		return d, false, err
	case policy.Escalate:
		d, err := r.Escalate(layers(decide.Fail), reasons...)
		return d, false, err
	case policy.Confirm:
		if !res.PermitMatched {
			return denied()
		}
		if e.recordsPolicyConfirm() {
			// A1565: the evaluation goes on and T13 records the CONFIRM and creates its request; a CONFIRM stopped here is returned with nothing recorded (EC-E16).
			return decide.Decision{}, true, nil
		}
		d, err := r.Confirm(layers(decide.Pass), reasons...)
		return d, false, err
	case policy.Wait:
		if res.ReevaluateAt <= e.now {
			return decide.Decision{}, false, errAnswer
		}
		d, err := r.Wait(layers(decide.NotEvaluated), res.ReevaluateAt, reasons...)
		return d, false, err
	}
	return decide.Decision{}, false, errAnswer
}

// t12: evaluate every clock that applies at the evaluation's clock reading, with the at-risk fraction the port gave, and ask the pack's routing whether to escalate.
// An input a clock cannot be evaluated from (clocks.ErrInvalid) is never guessed. Nothing about a clock is recorded in the basis;
// each clock's evaluation goes to the Recorder with the decision (TRU-06).
func (e *evaluation) t12(ctx context.Context) decide.StepResult {
	r, err := e.resolved()
	if err != nil {
		return decide.FailStep(err)
	}
	q := ClockQuery{TenantID: e.req.Session.TenantID, IntentNode: e.intent.IntentNode, SnapshotID: e.snapshotID}
	set, err := e.svc.Ports.Clocks.Applicable(ctx, q)
	if err != nil {
		return decide.FailStep(err)
	}
	statuses := make([]clocks.Status, 0, len(set.Clocks))
	for _, c := range set.Clocks {
		st, err := clocks.Evaluate(c.Clock, c.Anchor, e.now, set.AtRisk)
		if err != nil {
			return decide.FailStep(err)
		}
		statuses = append(statuses, st)
	}
	if err := checkPhases(statuses); err != nil {
		return decide.FailStep(err)
	}
	e.slaPhase = mostSevere(statuses)
	if len(statuses) == 0 {
		return e.afterClocks(ctx, r)
	}
	e.slaEvaluations = statuses
	routing, err := e.svc.Ports.Clocks.Route(ctx, q, statuses)
	if err != nil {
		return decide.FailStep(err)
	}
	if !routing.Escalate {
		// A225: a breached clock the pack's routing does not route is not a clock to ignore; T12 escalates by itself, with the core code.
		for _, st := range statuses {
			if st.Phase == clocks.Breached {
				return escalateCore(r, "CLOCK_BREACHED_UNROUTED", passed())
			}
		}
		return e.afterClocks(ctx, r)
	}
	return escalate(r, routing.ReasonCode, decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
}

// afterClocks is what T12 asks once the clocks are done, in this order: is anything runnable (A531), then the dispatch budget (A224), then the effect slot (EXE-05). Each may end the evaluation in ESCALATE, which T14
// may not (PERD 23.3).
func (e *evaluation) afterClocks(ctx context.Context, r decide.ResolvedIntent) decide.StepResult {
	if res, stop := e.noRunnable(ctx, r); stop {
		return res
	}
	if res := e.dispatchBudget(ctx, r); !res.GoesOn() {
		return res
	}
	return e.heldSlot(ctx, r)
}

// noRunnable is the end of a first evaluation of a write when no authorized capability is runnable now (A531, interim, relayed, not yet committed): neither PLAN_INVALID nor a WAIT but
// the explicit result NO_RUNNABLE_CAPABILITY, and never a grant. The disposition stays ESCALATE when the pack routes that reason to a handoff (the orchestrator raises the ops alert on
// the reason; Trust has no alert port); with no handoff routed, no port, or a port that fails, it is UNKNOWN. stop is false when something is runnable, and for a read, a continuation
// and a service with no Runnable port, which ask nothing here.
func (e *evaluation) noRunnable(ctx context.Context, r decide.ResolvedIntent) (res decide.StepResult, stop bool) {
	ok, err := e.firstCapabilities(ctx)
	switch {
	case err != nil:
		return decide.FailStep(err), true
	case ok:
		return decide.Continue(), false
	}
	if e.svc.Handoffs == nil {
		return decide.FailStep(errNoHandoff), true
	}
	routed, err := e.svc.Handoffs.Routed(ctx, HandoffQuery{TenantID: e.intent.TenantID, IntentNode: e.intent.IntentNode, ReasonCode: reasonNoRunnable})
	switch {
	case err != nil:
		return decide.FailStep(err), true
	case !routed:
		return decide.FailStep(errNoHandoff), true
	}
	return escalateCore(r, reasonNoRunnable, passed()), true
}

// dispatchBudget is the last question of T12 for a write: has any capability the intent authorizes used the ledger's dispatch budget on the target (A224, A254; Codex P2 on
// noema#572). Trust itself decides ESCALATE DISPATCH_BUDGET_EXHAUSTED; the runner's refusal is only the backstop. It runs here, where an ESCALATE may end the evaluation (the stop
// sets of PERD 23.3 give T14 none), and asks for every capability of the authorized set, the only ones a plan may use, so no step can receive an ALLOW grant for a capability whose
// budget is spent. It is fail closed and may escalate for a capability the plan would not use. A read asks nothing. The intake holds no limit: the ledger answers both numbers.
// It is also the PERD 30.2 row of a write the target acknowledged and whose effect it does not show (A1549 D-2; REQ-RCV-001): ESCALATE before the budget is looked at.
func (e *evaluation) dispatchBudget(ctx context.Context, r decide.ResolvedIntent) decide.StepResult {
	if e.intent == nil || e.intent.TargetRef == "" || (e.capability == nil && !e.late.needsWrite) {
		return decide.Continue()
	}
	set, err := e.authorizedCapabilities(ctx)
	if err != nil {
		return decide.FailStep(err)
	}
	for _, id := range set {
		c, err := e.svc.Ports.Dispatches.Count(ctx, DispatchKey{TenantID: e.intent.TenantID, CorrelationID: e.intent.CorrelationID, CapabilityID: id, TargetRef: e.intent.TargetRef})
		if err != nil {
			return decide.FailStep(err)
		}
		if c.Limit < 1 || c.Used < 0 {
			return decide.FailStep(errAnswer)
		}
		reason := ""
		switch {
		case c.PostconditionUnverified:
			reason = reasonUnverifiedWrite // PERD 30.2: any retry safety, any number of attempts
		case c.Used >= c.Limit:
			reason = "DISPATCH_BUDGET_EXHAUSTED"
		}
		if reason != "" {
			return e.handOver(r, reason)
		}
	}
	return decide.Continue()
}

// handOver ends T12 with ESCALATE for a write that may not be sent again (dispatchBudget, heldSlot).
func (e *evaluation) handOver(r decide.ResolvedIntent, reason string) decide.StepResult {
	res := escalateCore(r, reason, passed())
	// A1436: the A1405 rule covers every ESCALATE of a governed write, whatever its cause. The governed gate of T11 has said the write is governed, so this ESCALATE is a Record-only
	// handoff as well, and no escalation workflow follows it. The flag is read only for a result that is an ESCALATE (intake.go), so a step that failed is not marked.
	e.late.governedEscalate = e.late.governedWrite
	return res
}

// authorizedCapabilities reads the authorized set once per evaluation, whichever step asks first (T11, T12 or T14): the port's answer and the intent's own capability, without
// repeats, sorted. An error from the port is an error, never an empty set.  T11 reads it only for a write (a request T3 says leads to one); T12 and T14 as they did.
func (e *evaluation) authorizedCapabilities(ctx context.Context) ([]string, error) {
	if e.authorized != nil {
		return e.authorized, nil
	}
	if e.intent == nil {
		return nil, errNoIntent
	}
	var ids []string
	v, err := e.verifiedDisposition(ctx)
	if err != nil {
		return nil, err
	}
	if e.step != nil && v != nil {
		// A1257 (judgement, flagged in the PR): the intent's own graph does not name the steps of the escalation plan; a verified escalation step is authorized by the plan (A562) and by
		// the Record's ESCALATE decision it follows, and by nothing wider. The Runnable port, the policy at T11, the budget at T12 and the one-step plan at T14 still decide it.
		ids = []string{e.step.capabilityID}
	} else if ids, err = e.svc.Ports.Capabilities.Authorized(ctx, *e.intent); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	set := make([]string, 0, len(ids)+1)
	if e.capability != nil && e.capability.ID != "" {
		ids = append(ids, e.capability.ID)
	}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			set = append(set, id)
		}
	}
	sort.Strings(set)
	if e.step != nil {
		if set, err = e.stepSet(ctx, set); err != nil {
			return nil, err
		}
	}
	e.authorized = set
	return set, nil
}

// stepSet limits the authorized set of a continuation to its one capability (TRU-14): the capability must be in the set the intent and the tenant's policy authorize and in the
// set the Runnable port says may run now. The port is asked once, with the facts the caller gave; an error, or a capability outside either set, is never a pass.
func (e *evaluation) stepSet(ctx context.Context, authorized []string) ([]string, error) {
	st := e.step
	if st.runnable == nil || st.capabilityID == "" || !slices.Contains(authorized, st.capabilityID) {
		return nil, errStepNotAllowed
	}
	a := e.intent
	ids, err := st.runnable.Runnable(ctx, RunnableQuery{TenantID: a.TenantID, IntentID: a.IntentID, IntentVersion: a.Version, IntentNode: a.IntentNode, SnapshotID: e.snapshotID, CapabilityID: st.capabilityID, Facts: cloneStrings(st.facts), EvidencePacket: st.packet})
	if err != nil {
		return nil, err
	}
	if !slices.Contains(ids, st.capabilityID) {
		return nil, errStepNotAllowed
	}
	return []string{st.capabilityID}, nil
}

// ratedCapabilities are the ones of ids an hourly limit applies to. It never applies to a handoff (A2037), and what is one is decided by what the write is, never by its name: a continuation the Record verifies as a
// step of an ESCALATE is not limited at all. In a first evaluation the steps of the escalation plan are left out, because it can grant none of them (the recorder refuses such a step with no disposition) and a
// refusal here would keep the person from the handoff itself. A person who asks for such a step in so many words asks for a write and not for a handoff, so every limit applies (REQ-TRU-012). That a matter is one
// handoff for each reason, however often it is evaluated, is held where the Record is read (migration 0205, handoff_one).
func (e *evaluation) ratedCapabilities(ctx context.Context, ids []string) ([]string, error) {
	if e.step != nil {
		if d, err := e.verifiedDisposition(ctx); err != nil || d != nil {
			return nil, err
		}
		return ids, nil
	}
	plan := e.svc.Escalation
	if plan == nil || e.capability != nil && plan.Contains(e.capability.ID) {
		return ids, nil
	}
	return slices.DeleteFunc(slices.Clone(ids), plan.Contains), nil
}

// verifiedDisposition is the Record's ESCALATE decision a continuation of the escalation plan names, when it is one (A1256, A1257): the step is in the pack's escalation plan (A562), the
// decision is read from the Record as the session's tenant, never taken on the caller's word, and it is an ESCALATE of this very intent and correlation. It returns nil for anything else,
// and an error when the Record cannot be read. The answer is read once per evaluation. Only a verified disposition makes a continuation an escalation step.
func (e *evaluation) verifiedDisposition(ctx context.Context) (*RecordedDisposition, error) {
	if e.dispositionRead {
		return e.verified, e.dispositionErr
	}
	e.dispositionRead = true
	if e.step == nil || e.step.disposition == "" || e.intent == nil || e.intent.CorrelationID == "" || e.svc.Dispositions == nil || !e.inHandoffPlan(e.step.capabilityID) {
		return nil, nil
	}
	d, found, err := e.svc.Dispositions.Recorded(ctx, e.req.Session.TenantID, e.step.disposition)
	if err != nil {
		e.dispositionErr = err
		return nil, err
	}
	if !found || d.Outcome != string(decide.Escalate) || d.IntentID != e.intent.IntentID || d.CorrelationID != e.intent.CorrelationID {
		return nil, nil
	}
	e.verified = &d
	return e.verified, nil
}

// severity lists the phases from the least severe to the most severe: a phase's position in it is its rank. A phase not in it ranks below all of them.
var severity = []clocks.Phase{clocks.NotStarted, clocks.Running, clocks.AtRisk, clocks.Breached}

// errUnknownPhase is a clock phase the severity list does not hold: the step stops (UNKNOWN) and never ranks it (A1287, INV-16).
var errUnknownPhase = errors.New("intake: a clock phase the ranking does not know")

// checkPhases refuses a status whose phase is not in the severity list.
func checkPhases(statuses []clocks.Status) error {
	for _, st := range statuses {
		if !slices.Contains(severity, st.Phase) {
			return errUnknownPhase
		}
	}
	return nil
}

// mostSevere is the most severe phase of the statuses (BREACHED, AT_RISK, RUNNING, NOT_STARTED), and empty for none.
func mostSevere(statuses []clocks.Status) string {
	var best clocks.Phase
	bestPos, have := 0, false
	for _, st := range statuses {
		for pos, ph := range severity {
			if ph == st.Phase && (!have || pos > bestPos) {
				best, bestPos, have = ph, pos, true
			}
		}
	}
	return string(best)
}

// stepFacts are the facts of the continuation step under decision, or none for an intent's own decision.
func (e *evaluation) stepFacts() map[string]string {
	if e.step == nil {
		return nil
	}
	return cloneStrings(e.step.facts)
}
