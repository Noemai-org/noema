package interpreter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/namedref"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

const prefix = "interpreter: "

// maxVersion bounds a version the core will increment: the contract's safe integer, which the gate also holds a version to.
const maxVersion = 1<<53 - 1

var errEpochNotPositive = errors.New(prefix + "the epoch port answered an epoch below 1")

var (
	errBadPrior = errors.New(prefix + "the prior's document is not an object")
	errNoResume = errors.New(prefix + "the saver cannot record a resume, so a follow-up is not saved")
	errBadFlags = errors.New(prefix + "the follow-up's ambiguity_flags are not a list of text")
)

// The kinds of failure of Interpret. Callers compare with errors.Is. None of the messages carries the input, the proposal or an admitted document: a cause that may hold
// one (a database error with a key, a model service answer) is kept for errors.Is and errors.As, never printed.
var (
	// ErrInput is an input the Interpreter refuses before it calls anything: an incomplete session, an actor that is not the session's, a malformed correlation id. It is a
	// bug of the caller, never the model's, so nothing is recorded for it.
	ErrInput = errors.New(prefix + "the input is not complete")
	// ErrCompile is a failed compile call. A *CompileFailure says which of the model service's failure classes it was.
	ErrCompile = errors.New(prefix + "the model service could not compile")
	// ErrRecord means the Record could not take an event the Interpreter must record first: nothing was saved (EC-E16).
	ErrRecord = errors.New(prefix + "the Record is not available")
	// ErrSave means the store refused or failed to save the admitted intent: neither its event nor its row stands.
	ErrSave = errors.New(prefix + "the admitted intent could not be saved")
	// ErrEpoch means the logical resolution epoch of the intent's subject could not be named (the epoch port could not answer, or answered with something that is not a positive
	// epoch): nothing was saved, because a guessed epoch would reuse an earlier epoch's idempotency key (PERD 28.2).
	ErrEpoch = errors.New(prefix + "the logical resolution epoch could not be named")
	// ErrHeld means a slot the pack resolves from what the principal holds could not be resolved because the list could not be read, or named a reference that is not of the slot's kind (A1396).
	ErrHeld = errors.New(prefix + "what the principal holds could not be listed")
)

// CompileFailure is a compile call that failed in one of the model service client's four classes. It is an ErrCompile.
type CompileFailure struct{ Failure understanding.Failure }

func (e *CompileFailure) Error() string {
	return prefix + "the model service could not compile: " + string(e.Failure)
}
func (e *CompileFailure) Unwrap() error { return ErrCompile }

// opError is a failure whose text is fixed: the cause stays reachable for errors.Is and errors.As and is never part of Error().
type opError struct{ kind, cause error }

func (e *opError) Error() string   { return e.kind.Error() }
func (e *opError) Unwrap() []error { return []error{e.kind, e.cause} }

func wrap(kind, cause error) error { return &opError{kind: kind, cause: cause} }

// Subject is who an event of the Interpreter is about: the tenant of the session, the principal that caused it (`<kind>:<id>`) and the investigation's correlation id.
type Subject struct {
	TenantID      string
	Actor         string
	CorrelationID string
}

// Compiler is the model service's client (understanding.Client implements it).
type Compiler interface {
	Compile(ctx context.Context, req understanding.CompileRequest) (understanding.Compiled, error)
}

// Admitter is the core's gate (understanding.Gate implements it).
type Admitter interface {
	Admit(raw []byte, s understanding.Session, correlationID string) (understanding.Admission, error)
}

// Recorder appends the two events of the Interpreter. An error means nothing was appended. The reasons and the field names are codes, never text of an input.
type Recorder interface {
	Rejected(ctx context.Context, s Subject, reasons []understanding.Reason) error
	OverrideAttempt(ctx context.Context, s Subject, fields []string) error
}

// FailoverRecorder appends PROVIDER_FAILOVER for one provider failover of a compile (A790, A798, REQ-INT-002, PUS-04). The reason is one of the Record's three and the providers are ids,
// never text. An error means nothing was appended.
type FailoverRecorder interface {
	Failover(ctx context.Context, s Subject, f understanding.Failover) error
}

// Saver stores an admitted intent and appends INTENT_ADMITTED with it (intentstore.Store implements it).
type Saver interface {
	Save(ctx context.Context, actor string, a intentstore.Admitted) (intentstore.Ref, error)
}

// Epochs answers the logical resolution epoch of a new intent about a subject, in the scope of the session's tenant and principal (DEBT-54 part 2, ruling A520). An error means no epoch can be named.
type Epochs interface {
	EpochOf(ctx context.Context, tenantID, principalID, subjectRef string) (int, error)
}

// ResumingSaver is a Saver that also appends a follow-up's INVESTIGATION_RESUMED in the same transaction as the save (A816, like CLARIFICATION_ANSWERED, A795 item 3): the resume, then the admission,
// then the row, or none of them. intentstore.Store implements it. A follow-up is saved only through it.
type ResumingSaver interface {
	SaveResuming(ctx context.Context, actor string, a intentstore.Admitted) (intentstore.Ref, error)
}

// HeldSubjects lists the subjects of one resource kind the principal of a session holds, each as `<kind>:<id>` (A1396). Trust's read of what a principal holds implements it in the composition.
// An error means no list can be named: the turn stops, and the Interpreter guesses nothing.
type HeldSubjects interface {
	Held(ctx context.Context, tenantID, principalID, kind string) ([]string, error)
}

// Config is what New needs. The first four parts are required; there are no defaults. Subject and Epochs are optional: with neither, an admitted intent is
// saved with no subject and epoch 1; with a Subject alone, the subject is read from the pack's subject slot and the epoch is 1, the strictest one (a later intent about it keeps the first one's
// key, A2309); with both, the epoch is the port's answer. An epoch port with no subject reader is refused.
type Config struct {
	Compiler Compiler
	Gate     Admitter
	Recorder Recorder
	Saver    Saver
	// Failovers is optional: with it, the failovers the model service reported for the turn are recorded before the gate and the save; without it they are not recorded (the metric of the
	// model service stays), and nothing else changes.
	Failovers FailoverRecorder
	Subject   func(understanding.AdmittedIntent) (subjectRef string, ok bool) // understanding.SubjectOf(pack view)
	Epochs    Epochs
	// ContradictionFlag is the pack's ambiguity flag for a follow-up that contradicts the turn before it (the pack lists it as proposable; the core names none, INV-14). Empty: the core applies no rule
	// and the model's flags stand. With a flag and a Prior the core decides it (A320, A404, A712): present exactly when a slot the prior had resolved now holds a different value; the model's flag is advisory.
	ContradictionFlag string
	// Pack and Held come together (A1396). Pack names, for each intent node, the Resource slots the pack says Trust resolves from what the principal holds, and their kinds (`Node.Held`);
	// Held lists what the session's principal holds of a kind. For such a slot the model's value is never kept: exactly one held subject resolves it and anything else leaves it unresolved.
	Pack understanding.PackView
	Held HeldSubjects
	// Named and Owner come together (AMB-01): for each intent node, the slot a person can name by its written reference, and who owns what was named. SettledFlags are the pack's flags that say the
	// reference of an intent is not settled. Empty: a name in a message is read by the model alone, as before.
	Named        map[string]namedref.Slot
	Owner        Owner
	SettledFlags []string
	// KeySlotThresholdBP is the pack's threshold for the speech confidence of a key slot, in basis points (REQ-AMB-007). The core holds no value of its own (AGENT-16). Zero means none is
	// configured: every spoken turn then reads as low confidence.
	KeySlotThresholdBP int
}

// Interpreter compiles, admits, records and saves.
type Interpreter struct{ c Config }

// New refuses a configuration with a missing part.
func New(c Config) (*Interpreter, error) {
	if c.Compiler == nil || c.Gate == nil || c.Recorder == nil || c.Saver == nil {
		return nil, errors.New(prefix + "a compiler, a gate, a recorder and a saver are all required")
	}
	if (c.Pack == nil) != (c.Held == nil) {
		return nil, errors.New(prefix + "the pack view and the list of what a principal holds come together")
	}
	if (len(c.Named) == 0) != (c.Owner == nil) {
		return nil, errors.New(prefix + "the slots a person can name and the read of their owner come together")
	}
	if c.ContradictionFlag != "" && !flagRe.MatchString(c.ContradictionFlag) {
		return nil, errors.New(prefix + "the contradiction flag is not an ambiguity flag id")
	}
	if c.KeySlotThresholdBP < 0 || c.KeySlotThresholdBP > maxConfidenceBP {
		return nil, errors.New(prefix + "the key-slot threshold is not a confidence in basis points")
	}
	if c.Subject == nil && c.Epochs != nil {
		return nil, errors.New(prefix + "an epoch port needs a subject reader")
	}
	return &Interpreter{c: c}, nil
}

// Input is one compile. The session and the actor come from the authenticated session (INV-12) and are never read from the request.
type Input struct {
	Session       understanding.Session
	Actor         string // "<kind>:<id>" of the session's principal, as the Record writes it
	CorrelationID string // the investigation's, minted by the core
	Request       understanding.CompileRequest
	RawRef        string // the object_ref of the recorded INPUT_RECEIVED (A184, A219); the core writes it over the model's source.raw_ref
	// Prior is the latest admitted version of the investigation this turn follows (REQ-INP-004, REQ-INT-004; A743). The caller reads it as the session's tenant and principal; nil for a
	// first turn. The turn is compiled alone (A404, A712); with a Prior the core, never the model, names the identity of the new version: the prior's intent id, its version plus one,
	// and a `supersedes` link to it.
	Prior *intentstore.Admitted
	// Spoken says the turn came in as speech (REQ-AMB-007, REQ-VOI-003). It is the core's own fact, read from the recorded INPUT_RECEIVED, never from the model's answer (INV-02).
	Spoken bool
}

// Result is an admitted and saved intent: the admitted intent and the reference of its INTENT_ADMITTED event.
type Result struct {
	Intent understanding.AdmittedIntent
	Ref    intentstore.Ref
}

var (
	actorRe = regexp.MustCompile(`^[a-z]+:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	corrRe  = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	// flagRe is the shape of an ambiguity flag id (the gate's own).
	flagRe = regexp.MustCompile(`\A[A-Z][A-Z0-9_]*\z`)
	// priorIntentRe is the intent id the store holds (migration 0026): `int_` and 2 to 64 letters, digits or underscores.
	priorIntentRe = regexp.MustCompile(`\A(?:int_[0-9A-Za-z_]{2,64})\z`)
	// rawRefRe is the shape of the object_ref the core mints for an input (common.v1, A184). \A and \z: a trailing newline is not a match.
	rawRefRe = regexp.MustCompile(`\Areq_[0-9A-HJKMNP-TV-Z]{26}\z`)
)

func validate(in Input) error {
	s := in.Session
	if !s.Valid() { // the gate's own rule for the whole session, before the model service sees anything (Codex P2 on noema#519)
		return ErrInput
	}
	if !actorRe.MatchString(in.Actor) || !strings.HasSuffix(in.Actor, ":"+s.PrincipalID) || !corrRe.MatchString(in.CorrelationID) || !rawRefRe.MatchString(in.RawRef) {
		return ErrInput
	}
	if in.Prior != nil && !priorIsThisInvestigationsOwn(in) {
		return ErrInput
	}
	return nil
}

// priorIsThisInvestigationsOwn is REQ-INP-004's rule for a follow-up, checked before the model service is called: the prior is of the session's tenant and of this investigation
// (the chain's correlation id), is an intent version the store can hold, and its stored document names the session's own principal and says the same intent id and version as its
// columns. A prior that fails any of it is the caller's bug (the edge reads it as the session's tenant and principal and answers "not found" otherwise), so nothing is recorded.
func priorIsThisInvestigationsOwn(in Input) bool {
	p := in.Prior
	if p.TenantID != in.Session.TenantID || p.CorrelationID != in.CorrelationID || !priorIntentRe.MatchString(p.IntentID) || p.Version < 1 || p.Version >= maxVersion || len(p.JSON) == 0 {
		return false
	}
	var doc struct {
		IntentID  string `json:"intent_id"`
		Version   int    `json:"version"`
		Principal struct {
			PrincipalID string `json:"principal_id"`
		} `json:"principal"`
	}
	return json.Unmarshal(p.JSON, &doc) == nil && doc.IntentID == p.IntentID && doc.Version == p.Version && doc.Principal.PrincipalID == in.Session.PrincipalID
}

// Interpret runs one compile. Order: the input, the model service, the gate; then, by what the gate found, the Record first and the store last. A refusal at the gate is
// recorded as INTENT_REJECTED_AT_GATE and returned as the gate's *understanding.Rejection. A real identity override is recorded as SECURITY_EVENT
// PRINCIPAL_OVERRIDE_ATTEMPT before the save, and the intent saved is the session's. A normal compile records nothing of its own (A166, item 3).
func (i *Interpreter) Interpret(ctx context.Context, in Input) (Result, error) {
	if err := validate(in); err != nil {
		return Result{}, err
	}
	compiled, err := i.c.Compiler.Compile(ctx, in.Request)
	if err != nil {
		var ce *understanding.CompileError
		if errors.As(err, &ce) {
			if ce.Failure == understanding.FailureProviderUnavailable {
				return Result{}, i.providerUnavailable(ctx, in, ce.Failovers)
			}
			return Result{}, &CompileFailure{Failure: ce.Failure}
		}
		return Result{}, wrap(ErrCompile, err)
	}
	subject := Subject{TenantID: in.Session.TenantID, Actor: in.Actor, CorrelationID: in.CorrelationID}
	if err := i.recordFailovers(ctx, subject, compiled.Failovers); err != nil {
		return Result{}, err
	}
	doc, err := withRawRef(compiled.IntentObject, in.RawRef)
	if err != nil {
		return Result{}, wrap(ErrCompile, err)
	}
	if doc, err = i.resolveNamed(ctx, in, doc); err != nil {
		return Result{}, err
	}
	if in.Prior != nil {
		if doc, err = withChain(doc, in.Prior); err != nil {
			return Result{}, wrap(ErrCompile, err)
		}
		if i.c.ContradictionFlag != "" {
			if doc, err = withContradiction(doc, in.Prior.JSON, i.c.ContradictionFlag); err != nil {
				return Result{}, wrap(ErrCompile, err)
			}
		}
	}
	if in.Spoken {
		if doc, err = withSpeechConfidence(doc, i.c.KeySlotThresholdBP); err != nil {
			return Result{}, wrap(ErrCompile, err)
		}
	}
	if doc, err = i.resolveHeld(ctx, in, doc); err != nil {
		return Result{}, err
	}
	compiled.IntentObject = doc
	adm, err := i.c.Gate.Admit(compiled.IntentObject, in.Session, in.CorrelationID)
	if err != nil {
		var rej *understanding.Rejection
		if !errors.As(err, &rej) {
			return Result{}, wrap(ErrCompile, err)
		}
		for _, r := range rej.Reasons {
			if r == understanding.ReasonIdentityNotInOrder {
				return Result{}, wrap(ErrInput, err) // the session the caller passed is incomplete: not the model's doing, so not a rejection to record
			}
		}
		if err := i.c.Recorder.Rejected(ctx, subject, rej.Reasons); err != nil {
			return Result{}, wrap(ErrRecord, err)
		}
		return Result{}, rej
	}
	if len(adm.Overrides) > 0 {
		if err := i.c.Recorder.OverrideAttempt(ctx, subject, adm.Overrides); err != nil {
			return Result{}, wrap(ErrRecord, err)
		}
	}
	saved := admitted(adm.Intent)
	if i.c.Subject != nil {
		if subject, ok := i.c.Subject(adm.Intent); ok { // an intent whose subject is not resolved has no subject: epoch 1, nothing to ask
			epoch := intentstore.CreationEpoch
			if i.c.Epochs != nil {
				var err error
				if epoch, err = i.c.Epochs.EpochOf(ctx, in.Session.TenantID, in.Session.PrincipalID, subject); err != nil {
					return Result{}, wrap(ErrEpoch, err)
				}
				if epoch < intentstore.CreationEpoch {
					return Result{}, wrap(ErrEpoch, errEpochNotPositive)
				}
			}
			saved.SubjectRef, saved.LogicalResolutionEpoch = subject, epoch
		}
	}
	ref, err := i.save(ctx, in, saved)
	if err != nil {
		return Result{}, wrap(ErrSave, err)
	}
	return Result{Intent: adm.Intent, Ref: ref}, nil
}

// recordFailovers appends one PROVIDER_FAILOVER per failover the model service reported, in the order they happened, before anything else of the turn (the Record comes first, EC-E16).
// Without a configured FailoverRecorder nothing is recorded and nothing fails; a Record that cannot take one is ErrRecord and the compile stops. The failovers decide nothing (INV-02).
func (i *Interpreter) recordFailovers(ctx context.Context, subject Subject, failovers []understanding.Failover) error {
	if i.c.Failovers == nil {
		return nil
	}
	for _, f := range failovers {
		if err := i.c.Failovers.Failover(ctx, subject, f); err != nil {
			return wrap(ErrRecord, err)
		}
	}
	return nil
}

// save stores the admitted intent. A follow-up (an Input with a Prior) goes through the Saver's SaveResuming, which appends INVESTIGATION_RESUMED in the same transaction (A816); a Saver that cannot
// do that does not save a follow-up at all, so a follow-up is never stored without its event. A first turn is saved by Save.
func (i *Interpreter) save(ctx context.Context, in Input, saved intentstore.Admitted) (intentstore.Ref, error) {
	if in.Prior == nil {
		return i.c.Saver.Save(ctx, in.Actor, saved)
	}
	rs, ok := i.c.Saver.(ResumingSaver)
	if !ok {
		return intentstore.Ref{}, errNoResume
	}
	return rs.SaveResuming(ctx, in.Actor, saved)
}

// providerUnavailable ends a compile in which every provider failed (REQ-INT-002, PUS-04): REJECTED_AT_GATE with the reason PROVIDER_UNAVAILABLE, recorded first and then returned as the
// gate's rejection. Nothing is guessed and nothing is saved. A Record that cannot take the event is ErrRecord, never an answer (EC-E16).
func (i *Interpreter) providerUnavailable(ctx context.Context, in Input, failovers []understanding.Failover) error {
	rej := &understanding.Rejection{Reasons: []understanding.Reason{understanding.ReasonProviderUnavailable}}
	subject := Subject{TenantID: in.Session.TenantID, Actor: in.Actor, CorrelationID: in.CorrelationID}
	if err := i.recordFailovers(ctx, subject, failovers); err != nil {
		return err
	}
	if err := i.c.Recorder.Rejected(ctx, subject, rej.Reasons); err != nil {
		return wrap(ErrRecord, err)
	}
	return rej
}

// admitted is the store's view of an admitted intent: the columns the keys use, the hash the gate computed and the canonical document it covers.
func admitted(a understanding.AdmittedIntent) intentstore.Admitted {
	o := a.Object()
	sup := ""
	if o.Supersedes != nil {
		sup = string(*o.Supersedes)
	}
	return intentstore.Admitted{TenantID: string(o.TenantId), IntentID: string(o.IntentId), Version: int(o.Version), Supersedes: sup, IntentNode: string(o.IntentNode),
		IntentHash: a.Hash(), CorrelationID: string(o.CorrelationId), JSON: a.JSON()}
}

// withChain names the identity of a follow-up's version, which the model never decides (INV-02): the prior's intent id, its version plus one, and `supersedes` as
// `<intent_id>@<prior version>`. Whatever the model wrote in the three members, including a link that would look right, is replaced; every other member is kept as it is. The gate
// then checks the link's form and that the chain's correlation id is the turn's (REQ-INT-004). A document that is not an object is returned as it is, for the gate to refuse.
func withChain(doc []byte, prior *intentstore.Admitted) ([]byte, error) {
	var top map[string]json.RawMessage
	if json.Unmarshal(doc, &top) != nil || top == nil {
		return doc, nil
	}
	id, err := json.Marshal(prior.IntentID)
	if err != nil {
		return nil, err
	}
	link, err := json.Marshal(fmt.Sprintf("%s@%d", prior.IntentID, prior.Version))
	if err != nil {
		return nil, err
	}
	top["intent_id"], top["version"], top["supersedes"] = id, json.RawMessage(fmt.Sprintf("%d", prior.Version+1)), link
	return json.Marshal(top)
}

// valueMembers are the members of a slot that carry its value; a Party's only one is the name as the customer said it.
var valueMembers = []string{"value", "unit", "window", "resolved_ref"}

// withContradiction makes the pack's contradiction flag the core's decision (A320, A404, A712; INV-02): present in the follow-up's flags exactly when a slot the prior HAD resolved now holds a different
// value, absent otherwise, whatever the model said. A slot the follow-up does not name, or names without a value, is not a contradiction (it is asked for); a resource counts only when both turns resolved it.
// Other flags are kept as the model gave them (a duplicate among them stays, for the gate to refuse: nothing is repaired); the list is returned sorted. A document that is not an object is returned as it is, for the gate to refuse.
func withContradiction(doc, prior []byte, flag string) ([]byte, error) {
	var next, before map[string]json.RawMessage
	if json.Unmarshal(doc, &next) != nil || next == nil {
		return doc, nil
	}
	if json.Unmarshal(prior, &before) != nil || before == nil {
		return nil, errBadPrior
	}
	var flags []string
	if raw, ok := next["ambiguity_flags"]; ok && json.Unmarshal(raw, &flags) != nil {
		return nil, errBadFlags
	}
	flags = slices.DeleteFunc(flags, func(f string) bool { return f == flag })
	if contradicts(before, next) {
		flags = append(flags, flag)
	}
	slices.Sort(flags)
	if flags == nil {
		flags = []string{}
	}
	out, err := json.Marshal(flags)
	if err != nil {
		return nil, err
	}
	next["ambiguity_flags"] = out
	return json.Marshal(next)
}

func slotsOf(doc map[string]json.RawMessage) map[string]map[string]any {
	var slots map[string]map[string]any
	if json.Unmarshal(doc["slots"], &slots) != nil {
		return nil
	}
	return slots
}

func contradicts(prior, next map[string]json.RawMessage) bool {
	was, now := slotsOf(prior), slotsOf(next)
	for name, p := range was {
		n, ok := now[name]
		if !ok || p["type"] != n["type"] {
			continue
		}
		if p["type"] == "Resource" && (p["status"] != "RESOLVED" || n["status"] != "RESOLVED") {
			continue
		}
		members := valueMembers
		if p["type"] == "Party" {
			members = []string{"surface_form"}
		}
		for _, m := range members {
			if p[m] != nil && n[m] != nil && !reflect.DeepEqual(p[m], n[m]) {
				return true
			}
		}
	}
	return false
}

// withRawRef writes the core's reference to the recorded input over whatever the model put in `source.raw_ref`, including the unset marker (A219). It runs after the model
// service's schema gate and before the core's gate, so the gate and the store only ever see the core's value. It fails closed: a document with no `source`, a `source` that is
// not an object, or a `raw_ref` that is not a string is an error, never passed through with the model's value. Only raw_ref is written; a document that is not an object at all
// is returned as it is, for the gate to refuse.
func withRawRef(doc []byte, rawRef string) ([]byte, error) {
	var top map[string]json.RawMessage
	if json.Unmarshal(doc, &top) != nil || top == nil {
		return doc, nil
	}
	var source map[string]json.RawMessage
	if json.Unmarshal(top["source"], &source) != nil || source == nil {
		return nil, errBadSource
	}
	if cur, ok := source["raw_ref"]; ok {
		var s string
		if json.Unmarshal(cur, &s) != nil || string(cur) == "null" {
			return nil, errBadSource
		}
	}
	ref, err := json.Marshal(rawRef)
	if err != nil {
		return nil, errBadSource
	}
	source["raw_ref"] = ref
	src, err := json.Marshal(source)
	if err != nil {
		return nil, errBadSource
	}
	top["source"] = src
	return json.Marshal(top)
}

var errBadSource = errors.New("the compiled intent has no usable source")

var errHeldRef = errors.New("a held subject is not a reference of the slot's kind")

var _ ResumingSaver = (*intentstore.Store)(nil)
