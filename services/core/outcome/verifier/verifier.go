package verifier

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	opredicate "github.com/Noemai-org/noema/services/core/outcome/predicate"
)

const (
	schemaVersion = "1.0"
	// digestSchemaVersion is outcome-verdict.v2: signed in the fixed-size digest form (A2130, A2016).
	digestSchemaVersion = "2.0"

	idVerdict  = "ver"
	idEvidence = "evr"
	idRecovery = "rrq"
	idWatch    = "wat"

	queryByKey     = "BY_KEY"
	queryBySubject = "BY_TRANSACTION" // the stored value of the by-subject read; an event already in the Record keeps it

	readOK          = "OK"
	readUnavailable = "UNAVAILABLE"
	readMalformed   = "MALFORMED"
	readRefused     = "REFUSED"

	receiptAcked = "ACKNOWLEDGED"
)

// knownStates are the execution states a receipt can hold (execution-receipt.v1). Any other value is corrupt data.
var knownStates = map[string]bool{"DISPATCHED": true, "ACKNOWLEDGED": true, "OUTCOME_UNKNOWN": true, "REJECTED_BY_TARGET": true,
	"REJECTED_STALE_VERSION": true, "FAILED_TERMINAL": true}

var errNoDeadline = errors.New("verifier: the context needs a deadline")

// Verifier decides, from its own reads, whether an action achieved what it claimed (REQ-VER-001). It reads the target
// through TargetReader and never uses the receipt, an HTTP status, a workflow completion or Trust's snapshot as proof
// (INV-04, AGENT-21).
//
// Scope of OUT-01: the evidence entities the target readers serve (Config.Targets, named by the pack) and a capability that is QUERYABLE_BY_KEY. One verification reads the one
// entity its success predicate reads; a predicate that names none, several, or one with no reader does not compile here (A1316).
type Verifier struct {
	cfg   Config
	scope ip.Scope
}

// New checks the wiring. A missing port is an error here, never a silent default (fail closed).
func New(cfg Config) (*Verifier, error) {
	switch {
	case cfg.Clock == nil, cfg.Waiter == nil, cfg.IDs == nil, len(cfg.Targets) == 0, cfg.Store == nil, cfg.Signer == nil, cfg.Authenticity == nil:
		return nil, errors.New("verifier: every port (clock, waiter, ids, targets, store, signer, authenticity) is required")
	case cfg.Budget.MaxPages < 1:
		return nil, errors.New("verifier: the read budget needs at least one page")
	}
	served := make(map[string]map[string]ip.Type, len(cfg.Targets))
	for entity, reader := range cfg.Targets {
		if entity == "" || reader == nil {
			return nil, errors.New("verifier: every target reader needs the entity it serves, as the pack's evidence descriptors name it")
		}
		fields, ok := cfg.Scope.Entities[entity]
		if !ok {
			return nil, fmt.Errorf("verifier: the scope has no %q entity", entity)
		}
		served[entity] = fields
	}
	// Only the entities the verifier can read are in the scope a definition compiles against.
	scope := ip.Scope{Entities: served, Variables: cfg.Scope.Variables}
	return &Verifier{cfg: cfg, scope: scope}, nil
}

// run is one verification in progress.
type run struct {
	v              *Verifier
	ctx            context.Context
	req            Request
	entity         string // the one entity the success predicate reads: the reader and the rows of this verification
	rc             Receipt
	reads          []ReadRecord
	evidence       []string
	unbound        bool  // a variable the success predicate names has no binding
	pendingUnbound bool  // a variable the pending condition names has no binding; it matters only if that condition is evaluated
	err            error // the first fault of the run itself (an ID source, the waiter): no verdict is stored
}

type decision struct {
	verdict   Verdict
	reason    Reason
	predicate *bool
	watch     *Pending
	auth      Authenticity
	badSig    bool
}

// Verify runs one verification and stores its verdict, its RecoveryRequest (every verdict except ACHIEVED), its watch
// (PENDING_EXTERNAL) and their Record events in one transaction. While the settle window is open it reads and writes
// nothing and returns *ErrSettleWindowOpen.
func (v *Verifier) Verify(ctx context.Context, req Request) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, errNoDeadline
	}
	if req.VerificationID == "" {
		return Result{}, errors.New("verifier: a verification needs an ID, so that a redelivery finds its verdict")
	}
	if res, found, err := v.replay(ctx, req); err != nil || found {
		return res, err
	}
	success, pending, entity, unbound, pendingUnbound, err := v.compile(req)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrDefinition, err)
	}
	rc, err := v.cfg.Store.LoadReceipt(ctx, req.TenantID, req.ReceiptID)
	if err != nil {
		return Result{}, fmt.Errorf("verifier: load receipt %s: %w", req.ReceiptID, err)
	}
	if rc.TenantID != req.TenantID || rc.ReceiptID != req.ReceiptID {
		return Result{}, fmt.Errorf("verifier: receipt %s is not tenant %s's", req.ReceiptID, req.TenantID)
	}
	if rc.PrincipalID == "" {
		return Result{}, fmt.Errorf("verifier: receipt %s names no principal: the transaction read cannot be scoped", req.ReceiptID)
	}
	if !knownStates[rc.State] {
		return Result{}, fmt.Errorf("verifier: receipt %s is in a state no execution produces", req.ReceiptID)
	}
	if ready := rc.DispatchedAt.Add(time.Duration(req.Definition.SettleWindowSeconds) * time.Second); v.cfg.Clock.Now().Before(ready) {
		return Result{}, &ErrSettleWindowOpen{ReadyAt: ready}
	}
	r := &run{v: v, ctx: ctx, req: req, entity: entity, rc: rc, unbound: unbound, pendingUnbound: pendingUnbound}
	d := r.decide(success, pending)
	if r.err != nil {
		return Result{}, r.err
	}
	res, err := r.store(d)
	if errors.Is(err, ErrAlreadyVerified) {
		// Another delivery of the same verification stored its verdict first: that verdict stands.
		if res, found, rerr := v.replay(ctx, req); rerr != nil || found {
			return res, rerr
		}
	}
	return res, err
}

// replay returns the stored verdict of a verification that has been decided, without reading or writing anything.
func (v *Verifier) replay(ctx context.Context, req Request) (Result, bool, error) {
	found, ok, err := v.cfg.Store.FindVerdict(ctx, req.TenantID, req.VerificationID)
	if err != nil {
		return Result{}, false, fmt.Errorf("verifier: look up verification %s: %w", req.VerificationID, err)
	}
	if !ok {
		return Result{}, false, nil
	}
	if found.ReceiptID != req.ReceiptID {
		return Result{}, false, fmt.Errorf("verifier: verification %s was made for another receipt", req.VerificationID)
	}
	res := found.Result
	res.Replayed = true
	return res, true, nil
}

// compile type-checks the definition's predicates against the scope the verifier can serve. unbound is true when a predicate
// names a variable that the request does not bind: the same predicate fails to compile against a scope that holds only the
// bound variables. The compiler decides this, not a scan of the source text. It is reported for the success predicate and for
// the pending condition separately, because the pending condition is only evaluated when the success predicate does not hold.
func (v *Verifier) compile(req Request) (success, pending *ip.Program, entity string, unbound, pendingUnbound bool, err error) {
	if s := req.Definition.SettleWindowSeconds; s < 0 || s > opredicate.MaxSettleSeconds {
		return nil, nil, "", false, false, errors.New("a settle window outside 0 to opredicate.MaxSettleSeconds seconds")
	}
	boundVars := make(map[string]ip.Type, len(req.Bindings))
	for name := range req.Bindings {
		t, ok := v.scope.Variables[name]
		if !ok {
			return nil, nil, "", false, false, fmt.Errorf("%q is not a predicate variable", name)
		}
		boundVars[name] = t
	}
	bound := ip.Scope{Entities: v.scope.Entities, Variables: boundVars}
	if success, err = opredicate.Compile(req.Definition.SuccessPredicate, v.scope); err != nil {
		return nil, nil, "", false, false, fmt.Errorf("success predicate: %w", err)
	}
	if _, berr := opredicate.Compile(req.Definition.SuccessPredicate, bound); berr != nil {
		unbound = true
	}
	if p := req.Definition.Pending; p != nil {
		if pending, err = opredicate.Compile(p.Predicate, v.scope); err != nil {
			return nil, nil, "", false, false, fmt.Errorf("pending condition: %w", err)
		}
		if _, berr := opredicate.Compile(p.Predicate, bound); berr != nil {
			pendingUnbound = true
		}
	}
	entities := success.Entities()
	if len(entities) != 1 {
		return nil, nil, "", false, false, fmt.Errorf("the success predicate reads %d entities, and a verification reads exactly one", len(entities))
	}
	if pending != nil {
		for _, e := range pending.Entities() {
			if e != entities[0] {
				return nil, nil, "", false, false, errors.New("the pending condition reads an entity the success predicate does not")
			}
		}
	}
	return success, pending, entities[0], unbound, pendingUnbound, nil
}

func (r *run) newID(prefix string) string {
	id, err := r.v.cfg.IDs.ID(prefix)
	if err != nil && r.err == nil {
		r.err = fmt.Errorf("verifier: %s id: %w", prefix, err)
	}
	return id
}

func unknown(reason Reason) decision {
	return decision{verdict: Unknown, reason: reason, auth: AuthNotChecked}
}

func (r *run) decide(success, pending *ip.Program) decision {
	auth, err := r.v.cfg.Authenticity.Check(r.ctx, r.rc)
	if err != nil {
		// A check that cannot run is not a pass, and not a finding either: fail closed without calling the signature invalid.
		return unknown(ReasonReceiptUnverifiable)
	}
	switch auth {
	case AuthValid:
	case AuthInvalid:
		d := unknown(ReasonReceiptUnverifiable)
		d.auth, d.badSig = auth, true
		return d
	default:
		// NOT_CHECKED, or a status this verifier does not know, is neither a pass nor a finding: fail closed with no read and no
		// security event. A receipt whose signature was not verified is never proof (INV-04); only VALID goes on to the reads.
		return unknown(ReasonReceiptUnverifiable)
	}
	if r.unbound {
		// The language reads an unbound variable as null and a comparison with null as false; a verdict must not follow
		// from a variable nobody bound (REQ-VER-002: a missing field is UNKNOWN, not false).
		d := unknown(ReasonPredicateUnknown)
		d.auth = auth
		return d
	}
	d := r.verdict(success, pending)
	d.auth = auth
	return d
}

func (r *run) verdict(success, pending *ip.Program) decision {
	if !r.req.QueryableByKey {
		return unknown(ReasonNotQueryableByKey)
	}
	byKey, reason := r.readAll(TargetQuery{TenantID: r.req.TenantID, IdempotencyKey: r.rc.IdempotencyKey, FollowUp: r.req.FollowUp, Of: Verification{PrincipalID: r.rc.PrincipalID, SubjectRef: r.req.TransactionRef}}, queryByKey)
	if reason != "" {
		return unknown(reason)
	}
	byTx, reason := r.readAll(TargetQuery{TenantID: r.req.TenantID, PrincipalID: r.rc.PrincipalID, SubjectRef: r.req.TransactionRef, KeyHint: r.rc.IdempotencyKey, FollowUp: r.req.FollowUp, Of: Verification{PrincipalID: r.rc.PrincipalID, SubjectRef: r.req.TransactionRef}}, queryBySubject)
	if reason != "" {
		return unknown(reason)
	}
	if !r.consistent(byKey, byTx) {
		return unknown(ReasonInconsistent)
	}
	env, ok := r.env(byTx)
	if !ok {
		return unknown(ReasonInconsistent)
	}
	ok1, known := evalBool(success, env)
	if !known {
		return unknown(ReasonPredicateUnknown)
	}
	if ok1 && len(byKey) == 1 {
		// The predicate was read over every case of the transaction, but only the case under our key is our effect. It must
		// satisfy the predicate on its own: another record cannot make this one a success (INV-04, AGENT-21).
		ownEnv, ok := r.env(byKey)
		if !ok {
			return unknown(ReasonInconsistent)
		}
		own, ownKnown := evalBool(success, ownEnv)
		if !ownKnown {
			return unknown(ReasonPredicateUnknown)
		}
		if !own {
			return unknown(ReasonInconsistent)
		}
	}
	switch {
	case ok1 && len(byKey) == 1:
		return decision{verdict: Achieved, reason: ReasonPredicateTrue, predicate: &ok1}
	case ok1: // the world looks right, but not through our key: not our effect, so not a success
		return unknown(ReasonInconsistent)
	}
	notAchieved := ReasonPredicateFalse
	if len(byKey) == 0 {
		notAchieved = ReasonVerifiedAbsent
	}
	if r.rc.State == receiptAcked {
		notAchieved = ReasonPostconditionUnchecked
	}
	if pending != nil && len(byKey) == 1 {
		if r.pendingUnbound {
			// The pending condition names a variable nobody bound, and it is needed now: UNKNOWN, never false.
			return unknown(ReasonPredicateUnknown)
		}
		// Like the success predicate, the pending condition is about the case under our key, not any case of the transaction.
		ownEnv, ok := r.env(byKey)
		if !ok {
			return unknown(ReasonInconsistent)
		}
		pend, known := evalBool(pending, ownEnv)
		if !known {
			return unknown(ReasonPredicateUnknown)
		}
		if pend {
			return r.pendingExternal(&ok1)
		}
	}
	return decision{verdict: NotAchieved, reason: notAchieved, predicate: &ok1}
}

// evalBool evaluates a Boolean program. known is false when the result is null or the evaluation fails: UNKNOWN
// propagates and is never read as false (REQ-VER-002).
func evalBool(p *ip.Program, env ip.Env) (value, known bool) {
	v, err := p.Eval(env)
	if err != nil || v.IsNull() || v.Kind != ip.KindBoolean {
		return false, false
	}
	return v.B, true
}

// consistent checks that every record read belongs to this tenant and transaction, that the key's record is the record under
// that key, that at most one record holds the key, and that the key's record is among the transaction's records and identical in both reads.
func (r *run) consistent(byKey, byTx []TargetRecord) bool {
	if len(byKey) > 1 {
		return false
	}
	for _, c := range byKey {
		if c.TenantID != r.req.TenantID || c.PrincipalID != r.rc.PrincipalID || c.IdempotencyKey != r.rc.IdempotencyKey || c.SubjectRef != r.req.TransactionRef {
			return false
		}
	}
	for _, c := range byTx {
		if c.TenantID != r.req.TenantID || c.PrincipalID != r.rc.PrincipalID || c.SubjectRef != r.req.TransactionRef {
			return false
		}
	}
	// The transaction read may show no more records under our key than the key read found: more means the reads contradict each other
	// (a record the key read missed, or two records under one key).
	holders := 0
	for _, c := range byTx {
		if c.IdempotencyKey == r.rc.IdempotencyKey {
			holders++
		}
	}
	if holders > len(byKey) {
		return false
	}
	if len(byKey) == 1 {
		// The two reads are separate. The record under our key must be the very same record in both (every field), or it changed
		// between them and neither read can be relied on.
		for _, c := range byTx {
			if c.ID == byKey[0].ID {
				return c.Equal(byKey[0])
			}
		}
		return false
	}
	return true
}

// env builds the predicate environment from the records of the subject, each typed by the descriptor of the entity of this verification. A status the descriptor does not list, or a
// declared field the record cannot give in its declared type, is schema drift: the evidence is UNKNOWN, not a record to be compared.
func (r *run) env(records []TargetRecord) (ip.Env, bool) {
	fields := r.v.scope.Entities[r.entity]
	rows := make([]ip.Row, 0, len(records))
	for _, c := range records {
		row, ok := typedRow(fields, c)
		if !ok {
			return ip.Env{}, false
		}
		rows = append(rows, row)
	}
	vars := make(map[string]ip.Value, len(r.req.Bindings))
	for name, val := range r.req.Bindings {
		v, ok := variableValue(r.v.scope.Variables[name], val)
		if !ok {
			return ip.Env{}, false
		}
		vars[name] = v
	}
	return ip.Env{Entities: map[string][]ip.Row{r.entity: rows}, Variables: vars, Now: r.v.cfg.Clock.Now().Unix()}, true
}

// variableValue types a bound string by its declared variable type. Only the types a caller can bind as text are served.
func variableValue(t ip.Type, s string) (ip.Value, bool) {
	switch t.Kind {
	case ip.KindReference:
		return ip.Ref(s), true
	case ip.KindString:
		return ip.Str(s), true
	case ip.KindEnum:
		return ip.Enum(s), contains(t.Values, s)
	case ip.KindInteger:
		// The canonical decimal form only (an EPOCH binding is one, A740): a sign, a leading zero, a space or a value over the language's bound is not a number the plan or the intent wrote.
		n, err := strconv.Atoi(s)
		return ip.Int(int64(n)), err == nil && n >= 0 && int64(n) <= ip.MaxInteger && strconv.Itoa(n) == s
	}
	return ip.Value{}, false
}

func contains(set []string, s string) bool {
	for _, x := range set {
		if x == s {
			return true
		}
	}
	return false
}
