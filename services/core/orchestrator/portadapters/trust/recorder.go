package trustport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// Errors of the Recorder adapter (TRU-12). Callers compare with errors.Is.
var (
	// ErrRecordRequest is returned for a request the adapter cannot map: a missing tenant, principal, builder or plan hash, or facts that do not fit the steps. Nothing is written.
	ErrRecordRequest = errors.New("trustport: the record request cannot be honoured")
	// ErrRecordConflict is returned when the same input (intent, intent hash, evidence snapshot, policy) is already stored with other content (A186, INV-21). Nothing is written.
	ErrRecordConflict = errors.New("trustport: the stored decision for this input does not agree with the new request")
	// ErrBasisDigest is returned when the digest the intake names is not the digest of the builder it passes (TRU-13). Nothing is written.
	ErrBasisDigest = errors.New("trustport: the basis digest is not the builder's")
	// ErrPlanHash is returned when the confirmation was given for another plan than the one being recorded, or a plan hash and a confirmation event do not come together (A230,
	// INV-17). Nothing is written.
	ErrPlanHash = errors.New("trustport: the confirmation was given for another plan")
	// ErrNoDeadline is returned when the context of a call has no deadline (AGENTS section 7: a context deadline on every call). Nothing is written and no transaction is opened.
	ErrNoDeadline = errors.New("trustport: the context has no deadline")
	// ErrCommit wraps a failure of the commit itself. The commit may or may not have reached the database, so this is the one error that does not say "nothing was written":
	// a retry of the same request returns the stored ALLOW with its grants (A186), and writes nothing twice.
	ErrCommit = errors.New("trustport: the commit failed; a retry returns the stored decision")
)

// rollbackBound is how long a rollback may take once the request's own context has ended. The rollback runs on a context that keeps the request's values and not its
// cancellation, so that a cancelled request still releases its transaction. commitBound is the same for the commit: once the adapter has decided to commit, the commit is
// finished, not abandoned halfway by a cancellation that arrives in the window (that would leave the outcome unknown for no reason); it is still bounded.
const (
	rollbackBound = 5 * time.Second
	commitBound   = 5 * time.Second
)

var (
	recDecisionRe   = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
	recHashRe       = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
	recRequestRe    = regexp.MustCompile(`\Acfr_[0-9A-Za-z]{2,32}\z`)
	recDelegationRe = regexp.MustCompile(`\Adlg_[0-9A-Za-z]{2,32}\z`)                                        // common.v2 DelegationId (BEN-39 P5b)
	recTurnRe       = regexp.MustCompile(`\A[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\z`) // the client's request ID of the turn (A581): a lower-case UUID
)

// TxBeginner opens a transaction as the tenant's own database login (the composition holds one pool per tenant, as noema#535 does). The adapter commits or rolls it back.
type TxBeginner interface {
	Begin(ctx context.Context, tenantID string) (pgx.Tx, error)
}

// RecordWriter is trust/recorder.Writer: it never commits or rolls back.
type RecordWriter interface {
	Write(ctx context.Context, tx pgx.Tx, r recorder.Request) (recorder.Result, error)
}

// RecordStepFacts is what the composition knows about one write step beyond the plan: the target versions the evidence was read at and the freeze permission for the capability on
// that target (REQ-RES-002). The Permission can only come from reconcile.FreezeGate.
type RecordStepFacts struct {
	TargetVersions []contracts.DecisionGrantV1TargetVersionsItem
	Permission     reconcile.Permission
	// Slot is set only for a governed write (A1116, A1086): the composition's own fact, from the pack's capability descriptor. nil for any other step, which is then issued a v1 grant.
	Slot *SlotFacts
}

// SlotFacts is what the composition knows about the effect slot of a governed step: the slot family its capability's descriptor declares (`governed_write.slot_key.family`) and the epoch
// the grant is issued for. The slot's subject is the step's own target, resolved against the sealed evidence; it is never a member of the request (INV-12, AGENT-09).
type SlotFacts struct {
	Family string
	Epoch  int64
}

// RecordFacts is what the composition adds to a RecordRequest: the policy the record and the grants bind, the hash of the evidence set, the content digest a confirmation binds (one per
// request, A459; set only for a request that follows a confirmation, and never the request's own value, A435), and one RecordStepFacts per write step, in
// step order. The stores behind it (T9 to T11) belong to other lanes.
type RecordFacts struct {
	PolicyID                        string
	EvidenceSetHash                 string
	ConfirmationBindingEvidenceHash string
	Steps                           []RecordStepFacts
}

// RecordFactSource gives the facts of one request.
type RecordFactSource interface {
	Facts(ctx context.Context, r intake.RecordRequest) (RecordFacts, error)
}

// RecorderConfig builds a RecorderAdapter. The Signer is Trust's (Ed25519, trust.ed25519.<N>) from trust/custody; this package holds no key, no lifetime and no default (SEC-20).
type RecorderConfig struct {
	Begin    TxBeginner
	Facts    RecordFactSource
	Signer   grants.Signer
	Appender *chain.Appender
	Clock    clock.Clock
	IDs      interface {
		ID(prefix string) (string, error)
	}
	Entropy        io.Reader
	GrantLifetime  time.Duration
	RecordLifetime time.Duration
	// ConfirmationTTLCeiling is the pack's `confirmation_ttl_ceiling_ms` as a duration (A561, A724). Zero: the Writer writes no CONFIRM request (fail closed).
	ConfirmationTTLCeiling time.Duration
	Escalation             recorder.EscalationSet
	// Reserver is the exposure meter on Trust's own login (trust/exposure.Meter): a request that carries a reservation is refused without one (A1130). Nil for a deployment that governs no write.
	Reserver recorder.Reserver
	// Handoffs is the handoff setting an ESCALATE is bound to (EXE-18; handoffbind.Binder). The production composition always sets it.
	Handoffs recorder.HandoffSettings
	// HandoffModes is the mode an ESCALATE names (EXE-18; A1855; modegate.TrustGate). The production composition always sets it.
	HandoffModes recorder.HandoffModes
	// Unopenable is told, after the commit, of each handoff that nobody can open (EXE-18; A2121). The production composition always sets it; nil tells nobody.
	Unopenable UnopenableHandoffs
	// Modes is the mode gate of grant issuance (TRU-21; modegate.TrustGate). The production composition always sets it; a test of another rule may leave it nil.
	Modes recorder.ModeGate
	// Freezes is the freeze row over the Record (RES-02): a decision that freezes its target is refused without it.
	Freezes recorder.FreezeRows
	// Holds puts on the Record that a stored GOVERNED is held at ASSISTED, before the decision it applies to (EXE-18; A2121; modegate.HoldRecorder). The production composition always sets it; without one a decision
	// that meets such a hold is refused.
	Holds HoldRecorder
	// TxTimeout bounds the whole of one Record (facts, transaction, write) by a time of the adapter's own, so that a caller with a distant deadline cannot hold a transaction
	// open (AGENT-16). The earlier of this and the caller's deadline wins. It has no default: zero or negative is ErrConfig. Its value is the Architect's.
	TxTimeout time.Duration
	// RateLimits is the hourly rate each capability's descriptor declares, in the pack of the request's tenant (REQ-TRU-012; TRU-11, A1675): the transaction that issues the
	// grants holds the lock of the tenant, the principal and each limited capability, and counts the principal's grants again before it commits. Required: without it nothing is built.
	RateLimits TenantRateLimits
}

// UnopenableHandoffs is told of a handoff that Trust recorded and that no operator can open. It changes nothing that is on the Record.
type UnopenableHandoffs interface {
	HandoffUnopenable(ctx context.Context, tenantID, decisionID string, h recorder.HandoffUnopenable)
}

// HoldRecorder writes the event of a hold in the given transaction, once for each hold, and does not commit.
type HoldRecorder interface {
	RecordHold(ctx context.Context, tx pgx.Tx, tenantID, correlationID string, h modes.Held) error
}

// RecorderAdapter implements intake.Recorder (T15): it writes the Decision Record, the grants and their events with recorder.Writer inside one transaction it opens and commits,
// so they appear together or not at all (PERD 32.4, EC-E16). It decides nothing.
type RecorderAdapter struct {
	begin  TxBeginner
	facts  RecordFactSource
	writer RecordWriter
	// escalation is the pack's escalation plan, which the Writer holds too: the adapter uses it only to refuse an unusable request before a transaction opens (A534).
	handoffs   recorder.EscalationSet
	unopenable UnopenableHandoffs
	holds      HoldRecorder

	txTimeout time.Duration
	// rates is RecorderConfig.RateLimits.
	rates TenantRateLimits
}

var _ intake.Recorder = (*RecorderAdapter)(nil)

// NewRecorderAdapter builds the adapter and its recorder.Writer. A missing port, key, clock, ID source, entropy or lifetime is ErrConfig.
func NewRecorderAdapter(c RecorderConfig) (*RecorderAdapter, error) {
	if c.Begin == nil || c.Facts == nil || c.Signer == nil || c.Appender == nil || c.Clock == nil || c.IDs == nil || c.Entropy == nil || c.GrantLifetime <= 0 || c.RecordLifetime <= 0 || c.TxTimeout <= 0 || isNilLimits(c.RateLimits) {
		return nil, ErrConfig
	}
	issuer, err := grants.NewIssuer(c.Signer, c.IDs, c.Entropy, c.GrantLifetime)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConfig, err)
	}
	w := &recorder.Writer{Signer: c.Signer, Issuer: issuer, Appender: c.Appender, Clock: c.Clock, IDs: c.IDs, Escalation: c.Escalation, RecordLifetime: c.RecordLifetime, ConfirmationTTLCeiling: c.ConfirmationTTLCeiling, Reserver: c.Reserver, Handoffs: c.Handoffs, HandoffModes: c.HandoffModes, Modes: c.Modes, Freezes: c.Freezes}
	return &RecorderAdapter{begin: c.Begin, facts: c.Facts, writer: w, handoffs: c.Escalation, unopenable: c.Unopenable, holds: c.Holds, txTimeout: c.TxTimeout, rates: c.RateLimits}, nil
}

// Record writes the decision and its grants in one transaction. The checks that need no database run first, so a refused request opens no transaction. If the context ends
// while the transaction runs, the transaction is rolled back and the context's error is returned: nothing is written (the other choice, returning the stored ALLOW on a retry,
// is what a failed commit leaves, see ErrCommit). A returned error other than ErrCommit means nothing was written. A context with no deadline is refused first (ErrNoDeadline); the facts, Begin and the write run under the earlier of the caller's deadline and TxTimeout.
func (a *RecorderAdapter) Record(ctx context.Context, r intake.RecordRequest) (intake.RecordResult, error) {
	if _, ok := ctx.Deadline(); !ok {
		return intake.RecordResult{}, ErrNoDeadline
	}
	// The earlier of the caller's deadline and the adapter's own TxTimeout bounds the facts, Begin and the write.
	ctx, cancel := context.WithTimeout(ctx, a.txTimeout)
	defer cancel()
	req, err := a.request(ctx, r)
	if err != nil {
		return intake.RecordResult{}, err
	}
	// A hold that the Record does not say yet stops the decision before it is written. It is recorded in a transaction of its own, because the decision may still be refused and the hold is true all the same, and the
	// decision is then made. A decision can meet one for each capability it asks about; the same one twice means that the Record does not keep it.
	for met := map[modes.Held]bool{}; ; {
		res, err := a.write(ctx, r, req)
		var hold *modes.UnrecordedHold
		if !errors.As(err, &hold) || a.holds == nil || met[hold.Held] {
			return res, err
		}
		met[hold.Held] = true
		if err := a.recordHold(ctx, r, hold.Held); err != nil {
			return intake.RecordResult{}, err
		}
	}
}

func (a *RecorderAdapter) recordHold(ctx context.Context, r intake.RecordRequest, h modes.Held) error {
	tx, err := a.begin.Begin(ctx, r.TenantID)
	if err != nil {
		return fmt.Errorf("trustport: begin: %w", err)
	}
	if err = a.holds.RecordHold(ctx, tx, r.TenantID, r.CorrelationID, h); err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		rollback(ctx, tx)
		return fmt.Errorf("trustport: record the hold of a mode: %w", err)
	}
	return nil
}

// write is one transaction: the decision and its grants, or nothing.
func (a *RecorderAdapter) write(ctx context.Context, r intake.RecordRequest, req recorder.Request) (intake.RecordResult, error) {
	tx, err := a.begin.Begin(ctx, r.TenantID)
	if err != nil {
		return intake.RecordResult{}, fmt.Errorf("trustport: begin: %w", err)
	}
	held, err := a.holdRates(ctx, tx, r)
	if err != nil {
		rollback(ctx, tx)
		return intake.RecordResult{}, err
	}
	res, err := a.writer.Write(ctx, tx, req)
	if errors.Is(err, recorder.ErrDecisionConflict) {
		err = fmt.Errorf("%w: %w", ErrRecordConflict, err)
	}
	if err == nil {
		err = ctx.Err() // a request that ended while it ran is not committed
	}
	if err == nil {
		err = answerShape(res, len(r.Steps))
	}
	if err == nil {
		err = withinRates(ctx, tx, r.TenantID, r.PrincipalID, held) // A1675: the hard limit, counted again under the locks before the commit
	}
	if err != nil {
		rollback(ctx, tx)
		return intake.RecordResult{}, err
	}
	cc, ccancel := context.WithTimeout(context.WithoutCancel(ctx), commitBound)
	defer ccancel()
	if err := tx.Commit(cc); err != nil {
		rollback(ctx, tx)
		return intake.RecordResult{}, fmt.Errorf("%w: %w", ErrCommit, err)
	}
	if res.Unopenable != nil && a.unopenable != nil {
		a.unopenable.HandoffUnopenable(ctx, r.TenantID, string(res.Record.DecisionId), *res.Unopenable)
	}
	out := intake.RecordResult{DecisionID: string(res.Record.DecisionId), ConfirmationRequestID: res.ConfirmationRequestID, Shadow: res.Shadow}
	for _, g := range res.Grants {
		out.GrantIDs = append(out.GrantIDs, string(g.GrantId))
	}
	for _, g := range res.GrantsV2 {
		out.GrantIDs = append(out.GrantIDs, string(g.GrantId))
	}
	return out, nil
}

// holdRates takes the rate locks of the request's write steps in tx (TRU-11, A1675, A1726) before anything is written. A request with no step (a read, a refusal) takes none. A
// step of the handoff plan is left out: the hourly limit never blocks a handoff (A1968), and the Writer issues no grant for one without its ESCALATE disposition (INV-25).
func (a *RecorderAdapter) holdRates(ctx context.Context, tx pgx.Tx, r intake.RecordRequest) ([]heldRate, error) {
	if len(r.Steps) == 0 {
		return nil, nil
	}
	if isNilLimits(a.rates) {
		return nil, ErrConfig
	}
	caps := make([]string, 0, len(r.Steps))
	for _, s := range r.Steps {
		if !a.handoffs.Contains(s.CapabilityID) {
			caps = append(caps, s.CapabilityID)
		}
	}
	return holdRates(ctx, tx, a.rates, r.TenantID, r.PrincipalID, caps)
}

// isNilLimits is true for a missing TenantRateLimits, a typed nil included.
func isNilLimits(l TenantRateLimits) bool {
	if l == nil {
		return true
	}
	v := reflect.ValueOf(l)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// answerShape: a decision ID, and one grant for each write step and none for a read (the intake checks the same; a wrong shape is never committed).
func answerShape(res recorder.Result, steps int) error {
	grants := len(res.Grants) + len(res.GrantsV2)
	// A2026: a SHADOW decision is recorded with its write steps and issues none of their grants; a grant beside it, or a missing grant with no word of SHADOW, is not an answer a write gives.
	if !recDecisionRe.MatchString(string(res.Record.DecisionId)) || (res.Shadow && grants != 0) || (!res.Shadow && grants != steps) {
		return ErrBadAnswer
	}
	return nil
}

func rollback(ctx context.Context, tx pgx.Tx) {
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackBound)
	defer cancel()
	_ = tx.Rollback(c) // an error here leaves the transaction to the pool, which discards the connection; the error that caused the rollback is the one reported
}

// request maps the intake's request and the facts to recorder.Request, with every check that needs no database.
func (a *RecorderAdapter) request(ctx context.Context, r intake.RecordRequest) (recorder.Request, error) {
	if r.TenantID == "" || r.PrincipalID == "" || r.Evaluated == nil {
		return recorder.Request{}, ErrRecordRequest
	}
	if err := outcomeShape(r, a.handoffs); err != nil {
		return recorder.Request{}, err
	}
	if r.HandoffStepOf != "" && r.Decision.Outcome() != decide.Escalate {
		return recorder.Request{}, fmt.Errorf("%w: only an ESCALATE is reached on a step of a handoff", ErrRecordRequest)
	}
	digest, err := r.Evaluated.Digest()
	if err != nil {
		return recorder.Request{}, fmt.Errorf("%w: %v", ErrBasisDigest, err)
	}
	if digest != r.BasisDigest {
		return recorder.Request{}, ErrBasisDigest
	}
	// A663, A581, A590 (interim, relayed): an ESCALATE, REJECT or CLARIFY whose basis is incomplete has no sealed snapshot and no policy to take facts from. It is recorded with its basis null and keyed by the
	// turn and the verified principal; the facts are not asked. Only such an ESCALATE names a turn, and it must (a well-formed one), or nothing is opened.
	early := (r.Decision.Outcome() == decide.Escalate || r.Decision.Outcome() == decide.Reject || r.Decision.Outcome() == decide.Clarify) && !r.Decision.HasCompleteBasis()
	if r.TurnID != "" && !early || early && !recTurnRe.MatchString(r.TurnID) {
		return recorder.Request{}, fmt.Errorf("%w: only an early ESCALATE, REJECT or CLARIFY names a turn, and it names a well-formed one", ErrRecordRequest)
	}
	if early {
		return recorder.Request{TenantID: r.TenantID, CorrelationID: r.CorrelationID, IntentID: r.IntentID, IntentHash: contracts.CommonV1Hash(r.IntentHash), Decision: r.Decision, Evaluated: r.Evaluated,
			TurnID: r.TurnID, TurnPrincipalID: r.PrincipalID, Clarification: newClarification(r.Clarification), Resolution: resolutionOf(r), Reconciliation: reconciliationOf(r), SLAEvaluations: slaEvaluationsOf(r), Freeze: r.Freeze, WriteNeeded: r.WriteNeeded,
			HandoffCapabilityID: r.HandoffCapabilityID, HandoffStepOf: r.HandoffStepOf, HandoffMatter: recorder.HandoffMatter(r.HandoffMatter)}, nil
	}
	if (r.ConfirmationEventID == "") != (r.ConfirmationPlanHash == "") || (r.ConfirmationEventID != "" && r.ConfirmationPlanHash != r.PlanHash) {
		return recorder.Request{}, ErrPlanHash
	}
	for i, s := range r.Steps {
		// Plan steps are zero-based and a step's number is its index in the plan (intake T15; Execution E5 compares the grant's plan_step with the stored step's number). A number
		// outside the plan, a negative, a one-based or a repeated one would name a step E5 cannot find: refused before anything is written.
		if s.PlanStep != int64(i) {
			return recorder.Request{}, fmt.Errorf("%w: step %d carries plan step %d", ErrRecordRequest, i, s.PlanStep)
		}
	}
	f, err := a.facts.Facts(ctx, r)
	if err != nil {
		return recorder.Request{}, err
	}
	if f.PolicyID == "" || !recHashRe.MatchString(f.EvidenceSetHash) || len(f.Steps) != len(r.Steps) {
		return recorder.Request{}, ErrRecordRequest
	}
	// A435, A459, INV-25: a Record that follows a confirmation carries the fresh content digest of the evidence (the facts', never the request's); the Writer recomputes the binding from it
	// and the database refuses the spend unless the confirmation was given for exactly that. Any other Record carries none.
	var binding contracts.CommonV1Hash
	if r.ConfirmationEventID != "" {
		if !recHashRe.MatchString(f.ConfirmationBindingEvidenceHash) {
			return recorder.Request{}, fmt.Errorf("%w: a confirmed record has no well-formed fresh evidence value of its binding", ErrRecordRequest)
		}
		binding = contracts.CommonV1Hash(f.ConfirmationBindingEvidenceHash)
	}
	// BEN-39 P5b: an agent's ALLOW names its delegation in the contract's form, and every step of it is issued as the agent's; anything else is refused before anything is written.
	if r.Agent != nil && (!recDelegationRe.MatchString(r.Agent.DelegationRef) || len(r.Steps) == 0) {
		return recorder.Request{}, fmt.Errorf("%w: an agent's ALLOW names a well-formed delegation and has steps", ErrRecordRequest)
	}
	steps := make([]grants.Step, 0, len(r.Steps))
	for i, s := range r.Steps {
		gs := grants.Step{PrincipalID: r.PrincipalID, CapabilityID: s.CapabilityID, TargetRef: s.TargetRef, ParamsHash: contracts.CommonV1Hash(s.ParamsHash),
			EvidenceSetHash: contracts.CommonV1Hash(f.EvidenceSetHash), PlanHash: contracts.CommonV1Hash(r.PlanHash), PlanStep: s.PlanStep,
			TargetVersions: f.Steps[i].TargetVersions, Permission: f.Steps[i].Permission}
		if sf := f.Steps[i].Slot; sf != nil { // A1086: the family is the composition's, the subject is the target the sealed facts resolved, the epoch is the facts'
			gs.Slot = &grants.GovernedSlot{Family: sf.Family, SubjectRef: s.TargetRef, Epoch: sf.Epoch}
		}
		if r.Agent != nil {
			gs.Agent = &grants.AgentActor{DelegationRef: r.Agent.DelegationRef}
		}
		steps = append(steps, gs)
	}
	created, err := planCreatedOf(r)
	if err != nil {
		return recorder.Request{}, err
	}
	reservations, err := reservationsOf(r)
	if err != nil {
		return recorder.Request{}, err
	}
	return recorder.Request{TenantID: r.TenantID, CorrelationID: r.CorrelationID, IntentID: r.IntentID, IntentHash: contracts.CommonV1Hash(r.IntentHash), PolicyID: f.PolicyID, StepReservations: reservations,
		Decision: r.Decision, Evaluated: r.Evaluated, ConfirmationPlanHash: contracts.CommonV1Hash(r.ConfirmationPlanHash), ConfirmationEventID: r.ConfirmationEventID, ConfirmationBindingEvidenceHash: binding, Steps: steps,
		ConfirmationRequest: newRequest(r.ConfirmationRequest), DispositionDecisionID: r.DispositionDecisionID, DeclinedRequestID: r.DeclinedRequestID, RefusedRequestID: r.RefusedRequestID, RefusalReason: r.RefusalReason, Clarification: newClarification(r.Clarification),
		PlanInputs: planInputsOf(r.PlanInputs), PlanCreated: created, Resolution: resolutionOf(r), Reconciliation: reconciliationOf(r), SLAEvaluations: slaEvaluationsOf(r), Freeze: r.Freeze, WriteNeeded: r.WriteNeeded,
		HandoffCapabilityID: r.HandoffCapabilityID, HandoffStepOf: r.HandoffStepOf, HandoffMatter: recorder.HandoffMatter(r.HandoffMatter)}, nil
}

// planCreatedOf is the plan of an ALLOW with write steps as the Writer records it (PLN-03, A1956). Such a decision whose plan does not say how the action graph admitted its steps is not a
// request (fail closed, REQ-AUD-002); every other decision has none.
func planCreatedOf(r intake.RecordRequest) (*recorder.PlanCreated, error) {
	if len(r.Steps) == 0 {
		return nil, nil
	}
	p := r.PlanPath
	if p == nil || len(p.Nodes) != len(r.Steps) {
		return nil, fmt.Errorf("%w: the plan does not say how the action graph admitted its steps", ErrRecordRequest)
	}
	out := &recorder.PlanCreated{GraphID: p.GraphID, GraphVersion: p.GraphVersion, IntentNode: p.IntentNode, Nodes: slices.Clone(p.Nodes)}
	for _, e := range p.Edges {
		out.Edges = append(out.Edges, recorder.PlanEdge{Step: e.Step, DependsOn: e.DependsOn, Node: e.Node})
	}
	return out, nil
}

// reservationsOf is the index-aligned reservation list of a request that carries one (A1130): the one entry sits at the step the intake names, and nothing else reserves. A reservation that names
// no step of the request, or one with no unit or no magnitude, is not a request (ErrRecordRequest); the writer checks the rest.
func reservationsOf(r intake.RecordRequest) ([]*recorder.Reservation, error) {
	if r.Reservation == nil {
		return nil, nil
	}
	if r.ReservationStep < 0 || r.ReservationStep >= len(r.Steps) || r.Reservation.Unit == "" || r.Reservation.Magnitude < 1 {
		return nil, fmt.Errorf("%w: the reservation names no step of the request, or no unit or magnitude", ErrRecordRequest)
	}
	out := make([]*recorder.Reservation, len(r.Steps))
	out[r.ReservationStep] = &recorder.Reservation{Unit: r.Reservation.Unit, Magnitude: r.Reservation.Magnitude}
	return out, nil
}

// planInputsOf maps the intake's plan inputs to the writer's, copied.
func planInputsOf(p *intake.RecordPlanInputs) *recorder.PlanInputs {
	if p == nil {
		return nil
	}
	params := make(map[string]map[string]string, len(p.PolicyParams))
	for id, m := range p.PolicyParams {
		params[id] = maps.Clone(m)
	}
	return &recorder.PlanInputs{Capabilities: slices.Clone(p.Capabilities), PolicyParams: params, Facts: maps.Clone(p.Facts), SLAPhase: p.SLAPhase}
}

// outcomeShape is A456 (interim, relayed, not yet committed): the port serves every outcome. An ALLOW names its plan hash (a read has no steps but has its plan and its hash, A205
// Q3; a write's steps are the intake's to count). Every other outcome has no plan hash and no step, so no grant (INV-03), and only a CONFIRM carries a confirmation request.
func outcomeShape(r intake.RecordRequest, escalation recorder.EscalationSet) error {
	if err := declinedShape(r); err != nil {
		return err
	} // A795 (interim, relayed): a CLARIFY carries the facts of its question (slot, candidate set, expiry, round) and no other outcome does. Refused before any transaction opens.
	if (r.Decision.Outcome() == decide.Clarify) != (r.Clarification != nil) {
		return fmt.Errorf("%w: only a CLARIFY carries clarification facts, and it must", ErrRecordRequest)
	}
	// The escalation action decision (A503, rescoped by A534, interim, relayed): a decision carrying a step of the pack's escalation plan names the ESCALATE disposition recorded before it,
	// and a decision with no step names none. A decision whose steps are all outside the escalation plan (a complaint write) names none. A mismatch is an unusable request, refused before any
	// transaction opens; the Writer checks the rest (the disposition exists, is the tenant's and the intent's, and every step is in the plan).
	if r.DispositionDecisionID != "" && len(r.Steps) == 0 {
		return fmt.Errorf("%w: a decision with no step names no escalation disposition", ErrRecordRequest)
	}
	if r.DispositionDecisionID == "" {
		for _, s := range r.Steps {
			if escalation.Contains(s.CapabilityID) {
				return fmt.Errorf("%w: a step of the escalation plan needs its escalation disposition", ErrRecordRequest)
			}
		}
	}
	if r.Decision.Outcome() == decide.Allow {
		if !recHashRe.MatchString(r.PlanHash) {
			return ErrRecordRequest
		}
		return nil
	}
	if r.PlanHash != "" || len(r.Steps) > 0 || r.ConfirmationRequest != nil && r.Decision.Outcome() != decide.Confirm {
		return fmt.Errorf("%w: a %s decision carries no plan hash, no step and no grant", ErrRecordRequest, r.Decision.Outcome())
	}
	return nil
}

// newRequest maps the confirmation request of a CONFIRM value for value; the Writer mints the request's ID and computes the binding hash (SoT 43.2a).
func newRequest(c *intake.NewConfirmationRequest) *recorder.NewConfirmationRequest {
	if c == nil {
		return nil
	}
	out := &recorder.NewConfirmationRequest{PrincipalID: c.PrincipalID, IntentHash: c.IntentHash, CapabilityID: c.CapabilityID, TargetRef: c.TargetRef, ParamsHash: c.ParamsHash,
		ConfirmationBindingEvidenceHash: c.ConfirmationBindingEvidenceHash, PlanHash: c.PlanHash, PolicyVersion: c.PolicyVersion, Requirement: c.Requirement, RequesterID: c.RequesterID, ExpiresAt: c.ExpiresAt}
	if p := c.Packet; p != nil {
		out.Packet = &recorder.PacketSpec{Summary: p.Summary, ReasonCode: p.ReasonCode, SlotStatus: p.SlotStatus, ConnectorTier: p.ConnectorTier, RiskSignals: append([]string(nil), p.RiskSignals...),
			OnApprove: p.OnApprove, OnDecline: p.OnDecline, DerivationLabel: p.DerivationLabel, ExecutedParam: p.ExecutedParam, Currency: p.Currency, AmountMinor: p.AmountMinor, NonMonetary: p.NonMonetary}
	}
	return out
}

// declinedShape is A470, A507 and A542 (interim, relayed, not yet committed): a REJECT for DECLINED_BY_APPROVER MUST name its declined request, and only a REJECT for DECLINED_BY_APPROVER may name the confirmation request it rests on, and the name has the shape
// of a confirmation request id. Any other decision that names one is refused before a transaction opens (INV-03: no other outcome rests on a confirmation); the Writer then checks that the
// request is the tenant's and the decision's intent's.
func declinedShape(r intake.RecordRequest) error {
	if r.RefusedRequestID != "" { // A897: a refused ACCEPT is a REJECT that rests on the request it refuses, and a decline names its own
		if r.Decision.Outcome() != decide.Reject || r.DeclinedRequestID != "" || !recRequestRe.MatchString(r.RefusedRequestID) {
			return fmt.Errorf("%w: only a REJECT names the request whose ACCEPT it refuses, and no decline", ErrRecordRequest)
		}
		if r.RefusalReason != "" && !confirm.RefusalReasonKnown(r.RefusalReason) { // TRU-23: empty is the binding mismatch of A897
			return fmt.Errorf("%w: the refusal's reason is not one Trust knows", ErrRecordRequest)
		}
		return nil
	}
	if r.RefusalReason != "" {
		return fmt.Errorf("%w: a refusal reason names the refused request it belongs to", ErrRecordRequest)
	}
	declined := r.Decision.Outcome() == decide.Reject && hasReason(r.Decision, "DECLINED_BY_APPROVER")
	if !declined {
		if r.DeclinedRequestID != "" {
			return fmt.Errorf("%w: only a decline by the approver names a declined request", ErrRecordRequest)
		}
		return nil
	}
	if r.DeclinedRequestID == "" {
		return fmt.Errorf("%w: a decline by the approver names the request it rests on (A542)", ErrRecordRequest)
	}
	if !recRequestRe.MatchString(r.DeclinedRequestID) {
		return fmt.Errorf("%w: the declined request id is malformed", ErrRecordRequest)
	}
	return nil
}

func hasReason(d decide.Decision, code string) bool {
	for _, rc := range d.Reasons() {
		if rc.String() == code {
			return true
		}
	}
	return false
}

// newClarification maps the intake's clarification facts to the Writer's.
func newClarification(c *intake.NewClarification) *recorder.NewClarification {
	if c == nil {
		return nil
	}
	return &recorder.NewClarification{Slot: c.Slot, CandidateSetID: c.CandidateSetID, CandidateSetVersion: c.CandidateSetVersion, ExpiresAt: c.ExpiresAt, Round: c.Round}
}

// resolutionOf maps the ranking T7 made, when it made one, to the Recorder's request for CANDIDATES_RESOLVED (A1290).
func resolutionOf(r intake.RecordRequest) *recorder.ResolutionRequest {
	if r.Resolution == nil {
		return nil
	}
	return &recorder.ResolutionRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, SetID: r.Resolution.SetID, Resolution: r.Resolution.Resolution}
}

// reconciliationOf maps what T10 reconciled, when it ran, to the Recorder's request for STATE_RECONCILED (A1290).
func reconciliationOf(r intake.RecordRequest) *recorder.ReconciliationRequest {
	if r.Reconciliation == nil {
		return nil
	}
	return &recorder.ReconciliationRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, Classification: r.Reconciliation.Classification, FactStatus: r.Reconciliation.FactStatus,
		Source: r.Reconciliation.Source}
}
