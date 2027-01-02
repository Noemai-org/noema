package intake

import (
	"context"
	"errors"
	"regexp"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// evaluation holds what one Evaluate call learns as it goes: the admitted intent T1 read, the capability T4 saw, the evaluation's one clock reading (Unix
// seconds) and the basis builder. It is private to the call and never shared.
type evaluation struct {
	svc        *Service
	req        Request
	intentID   string
	version    int
	intent     *AdmittedIntent
	capability *Capability
	snapshotID string
	// askedSlot is the slot a SLOT question of T7 names (A1971); empty for a question about candidates.
	askedSlot string
	// candidateSetID is the candidate set the Candidates adapter recorded for the question T7 asked (A803 item 2); empty when T7 asked none or the adapter recorded none.
	candidateSetID string
	// candidateRefs is the resource of each candidate of that read, by candidate ID, for what the question's event says it showed (A2318).
	candidateRefs map[string]string
	// resolution and reconciliation are what T7 and T10 made, kept for the events the Recorder writes with the decision (A1290). nil while the step has not run in this evaluation.
	resolution     *RecordResolution
	reconciliation *RecordReconciliation
	freeze         *reconcile.FreezeSet // the freeze row T10 asks for (freeze_set.go); nil when it asks for none
	classification reconcile.Classification
	sealedFacts    map[string]string // the facts the pack declares from sealed evidence (A1377); nil when the reconciliation gave none
	original       *PlanMagnitude    // the sealed original's magnitude (GW1); nil when the reconciliation gave none // T10: the classification the reconciliation derived, for the governed gate of T11
	now            int64
	bb             *decide.BasisBuilder
	// policyVersions are the policy versions T11 used, kept for the Decision Input (REQ-TRU-007).
	policyVersions []decide.PolicyVersionRef
	// confirmationBindingEvidenceHash is the content hash (A365) of the sealed snapshot T9 read, kept for the binding T13 passes to the Confirmations port (INV-25). Empty when the Evidence port gave none.
	confirmationBindingEvidenceHash string
	// failedBecause is the name of the intake error that failed a step, from a fixed vocabulary (never error text), for the caller's report.
	failedBecause string
	// failedErr is the error behind failedBecause, for the caller to describe by its type and static wrapper text only, never by its message (A1310).
	failedErr error
	// slaPhase is the most severe phase of the clocks T12 evaluated (empty when none applied), kept for the plan inputs the decision stores (A1009).
	slaPhase string
	// slaEvaluations is what T12 made of each clock, kept for the SLA_EVALUATED events of the decision (TRU-06). nil while T12 has evaluated none.
	slaEvaluations []clocks.Status
	// notTheirs is what T7 read about a resource the person named by its reference (AMB-01): it is not theirs, or there is none. T8 then refuses.
	notTheirs bool
	late      lateState // what T3 and T13 to T15 learn

	// targetConfirmed is that the principal owns the target (T8) and its evidence was read (T9), both in this evaluation, and that the record is not unclear about it (T10): only then may a handoff name it (A2044).
	targetConfirmed bool
	// frozen and allowedUnderFreeze are what T10 saw: the target carries a contradiction freeze, and the capabilities the pack allows on it. T14 checks the plan against them.
	frozen bool
	// waitUntil is the end of the convergence window T10 saw (REQ-RES-005): zero when the answer does not wait; T11 then ends in WAIT.
	waitUntil          int64
	allowedUnderFreeze []string
	// lateAccept is the refusal T10 found owed to a person who accepted this write before a confirmed compensation froze its target (US-18); T13 gives it, with the layers
	// the policy left. Nil on every other path.
	lateAccept *Confirmation
	lateLayers decide.Authority
	// authorized is the capabilities the intent and the tenant's policy authorize (Capabilities.Authorized plus the intent's own capability), sorted, read once per evaluation
	// by the first step that needs it (T11 for a write): T11 asks the policy about each (A306), T12 asks the dispatch budget for each, T14 refuses a plan step outside it
	// (Codex P1 and P2 on noema#572). nil until first read.
	authorized []string
	// step is set only by a continuation evaluation (EvaluateStep): the one capability it decides. nil for Evaluate.
	step *stepScope
	// policyParams are the winning PERMIT rule's params T11 read, per capability (TRU-14); passed to the Planner.
	policyParams map[string]map[string]string
	// first is the capabilities a first evaluation of a write plans (A511: authorized and runnable, sorted), valid once firstRead is true. Read once, by firstCapabilities.
	first     []string
	firstRead bool
	// firstWhy names which side of an empty first set was empty (A1390), a fixed vocabulary: none_authorized, none_runnable or none_both. For the reader of the stop only; it changes no decision.
	firstWhy string
	// switchOff is set by T3 when the tenant's kill switch is on for a write (A2381). T6 ends the evaluation with WRITES_DISABLED when nothing at T4 to T6 refused.
	switchOff bool
	// provenSignal is set by T3 when a deterministic detector proved a security signal (A2411): T4, the first gate that may refuse, refuses it.
	provenSignal bool
	// signalHold is set by T3 when a detector left a signal unresolved (A2411): a hold, unless T4 to T6 refuse (A2507); T6 stops it when nothing did.
	signalHold bool
}

func (e *evaluation) steps() decide.Steps {
	return e.noting(decide.Steps{
		decide.T1AdmittedIntent - 1:     e.t1,
		decide.T2Session - 1:            e.t2,
		decide.T3WritesEnabled - 1:      e.t3,
		decide.T4Capability - 1:         e.t4,
		decide.T5Scope - 1:              e.t5,
		decide.T6TechnicalAuthority - 1: e.t6,
		decide.T7TargetResolution - 1:   e.t7,
		decide.T8BusinessOwnership - 1:  e.t8,
		decide.T9Evidence - 1:           e.t9,
		decide.T10Reconciliation - 1:    e.t10,
		decide.T11Policy - 1:            e.t11,
		decide.T12Clocks - 1:            e.t12,
		decide.T13Confirmation - 1:      e.t13,
		decide.T14Plan - 1:              e.t14,
		decide.T15DecisionRecorded - 1:  e.t15,
	})
}

// refuse is the one decision a failed gate step produces (decide.FailAtGate fixes the outcome and the core reason code of each step, PERD 23.3).
func (e *evaluation) refuse(step decide.GateStep) decide.StepResult {
	d, err := decide.FailAtGate(step, e.version)
	if err != nil {
		return decide.FailStep(err)
	}
	return decide.Stop(d)
}

// t1: the admitted Intent Object exists for the session's tenant at the version asked for, that version is the latest, and it still verifies. An unknown intent and another
// tenant's are the same answer. Without a tenant and a principal in the session nothing is read: the step passes and T2 refuses.
func (e *evaluation) t1(ctx context.Context) decide.StepResult {
	s := e.req.Session
	if s.TenantID == "" || s.PrincipalID == "" {
		return decide.Continue()
	}
	a, err := e.svc.Ports.Intents.Get(ctx, s.TenantID, e.intentID, e.version)
	switch {
	case errors.Is(err, ErrNotFound):
		return e.refuse(decide.T1AdmittedIntent)
	case err != nil:
		return decide.FailStep(err)
	}
	if a.TenantID != s.TenantID || a.IntentID != e.intentID || a.Version != e.version {
		return e.refuse(decide.T1AdmittedIntent)
	}
	// The intent was admitted under one correlation; a request under another is not this intent's request (A226). An empty correlation never matches.
	if e.req.CorrelationID == "" || a.CorrelationID != e.req.CorrelationID {
		return e.refuse(decide.T1AdmittedIntent)
	}
	latest, err := e.svc.Ports.Intents.LatestVersion(ctx, s.TenantID, e.intentID)
	if err != nil {
		return decide.FailStep(err)
	}
	switch err := e.svc.Ports.Intents.Verify(ctx, a); {
	case errors.Is(err, ErrInvalid):
		return e.refuse(decide.T1AdmittedIntent)
	case err != nil:
		return decide.FailStep(err)
	}
	e.intent = &a
	if latest != e.version {
		return e.refuse(decide.T1AdmittedIntent) // it verifies, so the REJECT can name it and is recorded (A1955)
	}
	return decide.Continue()
}

// t2: the session names a tenant and a principal, and the intent's principal is the session's (INV-12: identity comes from the session and from nothing else).
func (e *evaluation) t2(context.Context) decide.StepResult {
	s := e.req.Session
	if s.TenantID == "" || s.PrincipalID == "" || e.intent == nil || e.intent.PrincipalID != s.PrincipalID {
		return e.refuse(decide.T2Session)
	}
	return decide.Continue()
}

// t3: the tenant's kill switch and the pack: UNKNOWN WRITES_DISABLED for a request that leads to a write; reads continue.
func (e *evaluation) t3(ctx context.Context) decide.StepResult {
	switch state, err := e.signalState(ctx); {
	case err != nil:
		return decide.FailStep(err)
	case state == SignalProven:
		e.provenSignal = true // T3 accepts only UNKNOWN, so T4 refuses it: a refusal outranks the kill switch and every hold (A2381, A2507)
		return decide.Continue()
	case state == SignalUnresolved:
		e.signalHold = true
	}
	r := e.t3Writes(ctx)
	if !e.signalHold || !r.GoesOn() || e.switchOff {
		return r // the switch's own stop, a failure, or a path T4 to T6 are to refuse: as before
	}
	// An unresolved signal is a hold, and a refusal outranks it (A2507): the same check as the kill switch's. With nothing to refuse, or an unclear answer, the hold stands; should T4 to T6 then
	// not refuse after all, T6 stops it (signalHold), so an unresolved signal never lets a request through.
	if e.refusalApplies(ctx) {
		return decide.Continue()
	}
	return e.holdOnSignal()
}

// t3Writes is T3's own question: the tenant's kill switch and the pack.
func (e *evaluation) t3Writes(ctx context.Context) decide.StepResult {
	needs, err := e.svc.Ports.Writes.NeedsWrite(ctx, *e.intent)
	if err != nil {
		return decide.FailStep(err)
	}
	e.late.needsWrite = needs
	if !needs {
		if e.step != nil {
			return decide.FailStep(errStepNotWrite) // a continuation decides a write step; an intent that leads to none has no next step
		}
		return decide.Continue()
	}
	enabled, err := e.svc.Ports.Writes.Enabled(ctx, e.req.Session.TenantID)
	if err != nil {
		return decide.FailStep(err)
	}
	if !enabled {
		// A2381: a refusal outranks a hold. The same three questions T4 to T6 ask are asked here, and when one of them would refuse, T3 passes and that step refuses, so the action is recorded as the
		// REJECT it is. With nothing to refuse, or when the answer cannot be read (an unclear case is a hold), the kill switch stops the write here as before. Should T4 to T6 then not refuse after
		// all, T6 stops it (switchOff), so the switch never lets a write through.
		e.switchOff = true
		if e.refusalApplies(ctx) {
			return decide.Continue()
		}
		return e.refuse(decide.T3WritesEnabled)
	}
	return decide.Continue()
}

// refusalApplies asks T4, T5 and T6 whether one of them would refuse this request (A2381). A port that is not wired, an intent that is not loaded and a question that cannot be answered are
// "no": an unclear case is a hold, and the kill switch stops the write.
func (e *evaluation) refusalApplies(ctx context.Context) bool {
	p := e.svc.Ports
	if e.intent == nil || p.Capabilities == nil || p.Scope == nil || p.Authority == nil {
		return false
	}
	for _, gate := range []func(context.Context) decide.StepResult{e.t4, e.t5, e.t6} {
		if r := gate(ctx); !r.GoesOn() {
			return r.Err() == nil // a refusal: yes; a step that could not run: no
		}
	}
	return false
}

// t4: a capability the intent asks for must be registered and not prohibited. A capability the registry does not know has no adapter and is refused the same way.
func (e *evaluation) t4(ctx context.Context) decide.StepResult {
	if e.provenSignal {
		return e.refuseOnSignal()
	}
	c, present, err := e.svc.Ports.Capabilities.Requested(ctx, *e.intent)
	if err != nil {
		return decide.FailStep(err)
	}
	if present && (!c.Registered || c.Prohibited) {
		return e.refuse(decide.T4Capability)
	}
	if present {
		e.capability = &c
	}
	return decide.Continue()
}

// t5: the intent node is in scope for the tenant.
func (e *evaluation) t5(ctx context.Context) decide.StepResult {
	ok, err := e.svc.Ports.Scope.InScope(ctx, e.req.Session.TenantID, e.intent.IntentNode)
	if err != nil {
		return decide.FailStep(err)
	}
	if !ok {
		return e.refuse(decide.T5Scope)
	}
	return decide.Continue()
}

// t6: the session's role is allowed by the node's trust profile. A session with no role is refused without asking.
func (e *evaluation) t6(ctx context.Context) decide.StepResult {
	role := e.req.Session.Role
	if role == "" {
		return e.refuse(decide.T6TechnicalAuthority)
	}
	ok, err := e.svc.Ports.Authority.RoleAllowed(ctx, e.req.Session.TenantID, e.intent.IntentNode, role)
	if err != nil {
		return decide.FailStep(err)
	}
	if !ok {
		return e.refuse(decide.T6TechnicalAuthority)
	}
	if e.switchOff {
		return e.refuse(decide.T3WritesEnabled) // nothing at T4 to T6 refused, so the kill switch holds the write (A2381)
	}
	if e.signalHold {
		return e.holdOnSignal() // nothing at T4 to T6 refused, so the unresolved signal holds the request (A2411, A2507)
	}
	return decide.Continue()
}

// noting wraps each step so that the name of an error that fails it is kept (a fixed vocabulary, never error text): the evaluation turns the error into UNKNOWN INTERNAL_ERROR and the
// caller otherwise cannot tell which defect it was.
func (e *evaluation) noting(steps decide.Steps) decide.Steps {
	for i, f := range steps {
		f := f
		steps[i] = func(ctx context.Context) decide.StepResult {
			r := f(ctx)
			if err := r.Err(); err != nil && e.failedBecause == "" {
				e.failedBecause, e.failedErr = failureName(err), err
			}
			return r
		}
	}
	return steps
}

var failureClassRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,40}$`)

// failureName names the intake error an error is, or OTHER.
func failureName(err error) string {
	var c interface{ FailureClass() string }
	if errors.As(err, &c) && failureClassRe.MatchString(c.FailureClass()) {
		return c.FailureClass() // a port's own class, from its fixed vocabulary (never error text)
	}
	for name, target := range map[string]error{"NOT_READY": errNotReady, "NO_SNAPSHOT": errNoSnapshot, "NO_MAPPING": errNoMapping, "ANSWER": errAnswer, "STEP_NOT_WRITE": errStepNotWrite,
		"STEP_NOT_ALLOWED": errStepNotAllowed, "NO_HANDOFF": errNoHandoff, "NO_INTENT": errNoIntent, "NOT_BUILT": ErrNotBuilt} {
		if errors.Is(err, target) {
			return name
		}
	}
	return "OTHER"
}

// record hands a decision to the Recorder with the events of the steps this evaluation ran (A1290): the ranking T7 made, the reconciliation T10 made with its freeze row, and the clocks T12 evaluated, each only when its step ran, so a
// decision reached before a step carries no event for it.
func (e *evaluation) record(ctx context.Context, r RecordRequest) (RecordResult, error) {
	r.Resolution, r.Reconciliation, r.SLAEvaluations, r.Freeze = e.resolution, e.reconciliation, e.slaEvaluations, e.freeze
	res, err := e.svc.Ports.Recorder.Record(ctx, r)
	if err != nil && e.failedErr == nil {
		if e.failedBecause == "" {
			e.failedBecause = "RECORD"
		}
		e.failedErr = err // so the caller's report names where the append failed, by type and static text only (A1310)
	}
	return res, err
}
