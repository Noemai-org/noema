package recovery

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"
)

const errPrefix = "recovery: "

var reasonRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// Request is a RecoveryRequest (recovery-request.v1): a verdict other than ACHIEVED, or a voided grant, addressed to Trust.
// Exactly one of VerdictID and GrantID is set.
type Request struct {
	TenantID, CorrelationID, RecoveryRequestID string
	Reason                                     string // an upper-case code such as POSTCONDITION_UNVERIFIED
	VerdictID, GrantID                         string
	EvidenceRefs                               []string
	AttemptCount                               int64
}

func (r Request) validate() error {
	switch {
	case r.TenantID == "" || r.CorrelationID == "" || r.RecoveryRequestID == "":
		return errors.New(errPrefix + "tenant, correlation and recovery request IDs are required")
	case !reasonRe.MatchString(r.Reason):
		return fmt.Errorf("%sreason %q is not an upper-case code", errPrefix, r.Reason)
	case (r.VerdictID == "") == (r.GrantID == ""):
		return errors.New(errPrefix + "exactly one of verdict_id and grant_id is required")
	case r.AttemptCount < 0:
		return errors.New(errPrefix + "attempt_count is negative")
	}
	return nil
}

// Decision is what Trust answers: the ID of the Decision Record it wrote and its outcome (the seven outcomes of REQ-TRU-001).
type Decision struct{ DecisionID, Outcome string }

// Trust is the Trust evaluation of a RecoveryRequest, a fresh evaluation that re-reads evidence, reconciles, checks policy and decides
// with the recovery table (PERD 30.2). The production implementation is the Temporal recovery activity that calls Trust; this package
// never imports Trust or Outcome (INV-15). It has no method that dispatches.
type Trust interface {
	Evaluate(ctx context.Context, r Request) (Decision, error)
}

// Alert is an ops alert raised because Trust could not decide, or allowed a retry with no authoritative absence on record or no declared retry safety. It carries identifiers and codes only, never evidence.
type Alert struct {
	TenantID, CorrelationID, RecoveryRequestID string
	Reason                                     string
	Cause                                      string // TRUST_FAILED, TRUST_UNKNOWN, TRUST_UNRECOGNISED, ABSENCE_NOT_PROVEN or RETRY_NOT_ALLOWED
}

// Alerts delivers an ops alert. Where it goes in the POC is an open question for the Ops Lead.
type Alerts interface {
	OpsAlert(ctx context.Context, a Alert) error
}

// AbsentAuthoritative is the one find_effect answer (PERD 39.5) after which a write may be retried (INV-37).
const AbsentAuthoritative = "ABSENT_AUTHORITATIVE"

// Finding is the latest find_effect answer on record for the write a request is about.
type Finding struct {
	Ref            string    // the Record reference of the answer
	Answer         string    // FOUND, ABSENT_AUTHORITATIVE or NOT_YET_KNOWN
	AsOf           time.Time // the instant of the read
	LastDispatchAt time.Time // the latest dispatch of that write on record
	// InFlightHorizonSeconds is how long after a dispatch the effect may still appear: absence_conditions.in_flight_horizon_seconds of the
	// connector's qualification record (A923, A945). nil is not declared, which is no proof.
	InFlightHorizonSeconds *int64
	// Capability is the capability of the write the answer is about (the latest dispatch of the request's correlation); empty when the Record names none.
	Capability string
}

// Findings reads, from the Record and for the request's tenant, the latest find_effect answer of the write the request is about. It
// never takes the answer from the caller and never calls the target. Outcome records ABSENT_AUTHORITATIVE only for an absence it
// believed (effectverify Decision.AbsenceProven; ruling A888). No answer on record is a zero Finding or an error.
type Findings interface {
	Latest(ctx context.Context, r Request) (Finding, error)
}

// RetrySafety answers the retry_safety a capability's descriptor declares, for the tenant's pack (INV-24, A2297). It is a lookup in data: it never calls the
// target and never starts a write. An error, an unregistered capability or an empty answer is no permission.
type RetrySafety interface {
	RetrySafety(ctx context.Context, tenantID, capability string) (string, error)
}

// retrySafe are the declared values that explicitly allow a retry: the target dedupes by the key (NATIVE_IDEMPOTENT) or can be asked by the key (QUERYABLE_BY_KEY).
// NONE and every other value deny it (INV-24, A2297).
var retrySafe = map[string]bool{"NATIVE_IDEMPOTENT": true, "QUERYABLE_BY_KEY": true}

// Action is what recovery tells its caller to do next. Recovery starts no write: a RetryAuthorised result is only Trust's ALLOW, and
// the caller still needs a new grant for it (REQ-EXE-006, AGENT-08).
type Action string

const (
	RetryAuthorised Action = "RETRY_AUTHORISED"
	Escalate        Action = "ESCALATE"
)

// Result is the outcome of one recovery evaluation.
type Result struct {
	Action     Action
	DecisionID string // Trust's Decision Record; empty when Trust gave none that can be relied on
}

// Handler evaluates RecoveryRequests through Trust. With no Findings, or with no RetrySafety, it never authorises a retry (INV-24, A2297).
type Handler struct {
	Trust       Trust
	Alerts      Alerts
	Findings    Findings
	RetrySafety RetrySafety
}

// Handle asks Trust to evaluate r afresh. RetryAuthorised needs Trust's ALLOW and an authoritative absence on record (REQ-VER-008,
// INV-37): the same finding before Trust is asked, so that the decision is newer than it (ruling A888), and after the ALLOW, so that no
// later answer has superseded it. It also needs the declared retry_safety of the write's capability to allow a retry explicitly (INV-24, A2297;
// the retry still needs a new grant, AGENT-08). An ALLOW without that is ESCALATE with an ops alert. A Trust error, panic, UNKNOWN, an
// outcome that is not one of the seven, or an ALLOW with no decision is UNKNOWN: ESCALATE with an ops alert (REQ-RCV-001, PERD 30.2).
// Any other Trust outcome goes to a person without an alert, because Trust recorded why. If the alert cannot be delivered the result is still
// the same and the delivery error is returned. ctx needs a deadline.
func (h Handler) Handle(ctx context.Context, r Request) (res Result, err error) {
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, errors.New(errPrefix + "the context needs a deadline")
	}
	if h.Trust == nil || h.Alerts == nil {
		return Result{}, errors.New(errPrefix + "Trust and Alerts are required")
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	before := h.absence(ctx, r)
	d, cause := h.evaluate(ctx, r)
	switch {
	case cause != "":
		return h.escalateWithAlert(ctx, r, cause)
	case d.Outcome == "ALLOW":
		after := h.absence(ctx, r)
		denied := ""
		if before.ref == "" || after != before {
			denied = "ABSENCE_NOT_PROVEN"
		} else if !h.retryAllowed(ctx, r, after.capability) {
			denied = "RETRY_NOT_ALLOWED"
		}
		if denied != "" {
			return h.escalateWithAlert(ctx, r, denied)
		}
		return Result{Action: RetryAuthorised, DecisionID: d.DecisionID}, nil
	default:
		return Result{Action: Escalate, DecisionID: d.DecisionID}, nil
	}
}

// known are the seven decision outcomes of REQ-TRU-001.
var known = map[string]bool{"ALLOW": true, "CONFIRM": true, "CLARIFY": true, "WAIT": true, "REJECT": true, "ESCALATE": true, "UNKNOWN": true}

// evaluate calls Trust and returns its decision, or the cause of UNKNOWN: a failure, a panic, UNKNOWN itself, or an answer that cannot be trusted.
func (h Handler) evaluate(ctx context.Context, r Request) (d Decision, cause string) {
	defer func() {
		if recover() != nil {
			d, cause = Decision{}, "TRUST_FAILED"
		}
	}()
	d, err := h.Trust.Evaluate(ctx, r)
	switch {
	case err != nil:
		return Decision{}, "TRUST_FAILED"
	case d.Outcome == "UNKNOWN":
		return Decision{}, "TRUST_UNKNOWN"
	case !known[d.Outcome] || d.DecisionID == "":
		return Decision{}, "TRUST_UNRECOGNISED"
	}
	return d, ""
}

// proven is an authoritative absence: its Record reference and the capability of the write it is about. The zero value is no absence.
type proven struct{ ref, capability string }

// retryAllowed is whether the descriptor of the capability declares a retry_safety that explicitly allows a retry (INV-24, A2297). A capability the finding does not name, no
// registry, a failed or panicking lookup, a context that has ended, and every value but the two that allow it are a denial.
func (h Handler) retryAllowed(ctx context.Context, r Request, capability string) (ok bool) {
	if h.RetrySafety == nil || capability == "" {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	declared, err := h.RetrySafety.RetrySafety(ctx, r.TenantID, capability)
	return err == nil && ctx.Err() == nil && retrySafe[declared]
}

// absence returns the authoritative absence that stands for r's write, or the zero value when there is none. Everything else is
// none (INV-07, AGENT-07): another answer, a failed read, a panic, silence until the deadline, an answer after it, and an answer that
// is not strictly later than the latest dispatch plus the declared in-flight horizon (A923, A945).
func (h Handler) absence(ctx context.Context, r Request) (p proven) {
	if h.Findings == nil {
		return proven{}
	}
	defer func() {
		if recover() != nil {
			p = proven{}
		}
	}()
	f, err := h.Findings.Latest(ctx, r)
	if err != nil || ctx.Err() != nil || f.Answer != AbsentAuthoritative || f.LastDispatchAt.IsZero() || !pastHorizon(f) {
		return proven{}
	}
	return proven{ref: f.Ref, capability: f.Capability}
}

// pastHorizon is whether the read is strictly after the dispatch plus a declared horizon. It compares whole seconds and the remainder, so no
// horizon can overflow: one the read has not passed, however large, is no proof. The contract's range is checked where the record is read.
func pastHorizon(f Finding) bool {
	h := f.InFlightHorizonSeconds
	if h == nil || *h < 0 {
		return false
	}
	elapsed := f.AsOf.Sub(f.LastDispatchAt)
	whole, rest := int64(elapsed/time.Second), elapsed%time.Second
	return whole > *h || (whole == *h && rest > 0)
}

func (h Handler) escalateWithAlert(ctx context.Context, r Request, cause string) (Result, error) {
	res := Result{Action: Escalate}
	if err := h.Alerts.OpsAlert(ctx, Alert{TenantID: r.TenantID, CorrelationID: r.CorrelationID, RecoveryRequestID: r.RecoveryRequestID, Reason: r.Reason, Cause: cause}); err != nil {
		return res, fmt.Errorf("%sthe ops alert for %s was not delivered: %w", errPrefix, r.RecoveryRequestID, err)
	}
	return res, nil
}
