// Package interpreterport is the orchestrator's Interpreter port over the core's Interpreter (UND-04; ruling A262 on noema#565; REQ-INT-001, REQ-INT-002, REQ-INP-002, REQ-API-001;
// INV-02, INV-12, INV-21; AGENT-09, AGENT-10).
//
// It builds the canonical input (canonical-input.v2) from the verified session and the admitted turn, asks the core's Interpreter (compile, gate, record, save), and maps the answer to the three
// kinds the orchestrator knows. The identity in the canonical input is the verified session's and never the text's. The orchestrator gets an opaque reference to the admitted intent, never its content.
//
// May import: the standard library, orchestrator, platform/clock, understanding and its interpreter. Nothing under evidence/, trust/ or outcome/ imports this package (the powers stay apart).
//
// Must never: take an identity from the text, read a clock but the one it is given (INV-21), normalise or rewrite the person's words beyond trimming, pass a proposal's content or an utterance into an
// error text (AGENT-13), or hold a number the pack or the contract owns (the 2000-character bound is canonical-input.v2's; the required slots are the pack's).
package interpreterport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

const prefix = "interpreterport: "

// maxTextChars is canonical-input.v2's bound on `text` (1 to 2000 characters).
const maxTextChars = 2000

var (
	// ErrNotUsable marks a configuration that cannot run: a missing part or a malformed pack reference.
	ErrNotUsable = errors.New(prefix + "the port is not usable")
	// ErrTurn marks a turn the port refuses before it calls anything: an empty or over-long text, a request id that is not a lower-case UUID, a correlation id off its shape.
	ErrTurn = errors.New(prefix + "the turn cannot be interpreted")
	// ErrSession marks a resolved session that is not the verified session's (another principal or tenant) or is not valid.
	ErrSession = errors.New(prefix + "the resolved session is not the verified session")
	// ErrPackRef marks a turn whose declared pack is not one the session's tenant is bound to, or that names none where the tenant needs one. The text names neither (AGENT-13).
	ErrPackRef = errors.New(prefix + "the declared pack is not one this tenant may use")
	// ErrPack marks pack data the port cannot trust, or an admitted node the pack does not describe.
	ErrPack = errors.New(prefix + "the pack does not describe the intent")
	// ErrInput marks a turn whose INPUT_RECEIVED the Record does not confirm for this session and turn, or whose object_ref is not a minted input ID: nothing is compiled.
	ErrInput = errors.New(prefix + "the turn's recorded input is not confirmed")
)

var (
	uuidRe    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	corrRe    = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	packRefRe = regexp.MustCompile(`^[a-z][a-z0-9]*@[0-9]+\.[0-9]+\.[0-9]+$`)
	kindRe    = regexp.MustCompile(`^[a-z]+$`)
)

// Resolved is what the composition root knows about the verified session that the orchestrator's Session does not carry: the whole understanding.Session (its authentication reference, principal
// type and who asserted it) and the kind of actor the Record writes (`customer`), both from the verified session (A262, points 1 and 3).
type Resolved struct {
	Session   understanding.Session
	ActorKind string
}

// Sessions resolves the orchestrator's Session to the Interpreter's. The composition root implements it from the verified session (the edge's session.Principal); the port never invents a field.
type Sessions interface {
	Resolve(ctx context.Context, s orchestrator.Session) (Resolved, error)
}

// Interpreter is the core's Interpreter (understanding/interpreter.Interpreter implements it).
type Interpreter interface {
	Interpret(ctx context.Context, in interpreter.Input) (interpreter.Result, error)
}

// Required says which slots of an intent node the pack requires. RequiredFromPack reads it from the pack.
type Required interface {
	RequiredSlots(node string) ([]string, bool)
}

// Pack is one pack a turn can be about: its reference `<vertical>@<x.y.z>` and the required slots of its intent nodes (A1361).
type Pack struct {
	Ref      string
	Required Required
}

// Packs chooses the pack of a turn for the session's tenant. declared is the pack the conversation declared ("" when it declared none). It answers with a pack the tenant is bound to or with
// ErrPackRef, the same error for a pack that does not exist and for one the tenant is not bound to. It reads nothing from the text or from the model (A1361, INV-02, AGENT-09).
type Packs interface {
	Select(tenantID, declared string) (Pack, error)
}

// Priors gives the latest admitted version of an investigation, read as the session's tenant. The Interpreter itself checks that it is this principal's and this chain's.
type Priors interface {
	PriorOf(ctx context.Context, s orchestrator.Session, correlationID string) (intentstore.Admitted, error)
}

// Config is what New needs. Every part is required; there are no defaults. The packs are given one way: Packs (a tenant with several packs), or PackRef and Required (one pack for every tenant).
type Config struct {
	Sessions    Sessions
	Interpreter Interpreter
	Clock       clock.Clock
	PackRef     string // `<vertical>@<x.y.z>`; with Required, instead of Packs
	Required    Required
	Packs       Packs
	// Priors reads the version a follow-up follows (INP-01; REQ-INP-004). Without it a follow-up is refused: it is never compiled as a first turn.
	Priors Priors
	// Reresolved is the flag of a contradiction with an earlier turn (INP-01; PERD 20.3): alone, it does not hold the intent back here, because Trust answers it by ranking the candidates again. Empty: every
	// flag holds the intent back.
	Reresolved string
	Admissions orchestrator.Admissions // confirms the turn's INPUT_RECEIVED and gives its object_ref (A219)
	// Stalled, when set, is told which required slots of which node are not resolved and how many ambiguity flags the intent carries, whenever a turn needs the user (A1401, AGENT-13). Names and a
	// count only, never a value. It changes no answer.
	Stalled func(node string, unresolved []string, flags int)
}

// Port implements orchestrator.Interpreter.
type Port struct{ c Config }

var _ orchestrator.Interpreter = (*Port)(nil)

// New refuses a configuration with a missing part or a malformed pack reference.
func New(c Config) (*Port, error) {
	single := c.Required != nil || c.PackRef != ""
	if c.Sessions == nil || c.Interpreter == nil || c.Clock == nil || c.Admissions == nil || (c.Packs != nil) == single {
		return nil, ErrNotUsable
	}
	if single && (c.Required == nil || !packRefRe.MatchString(c.PackRef)) {
		return nil, ErrNotUsable
	}
	return &Port{c: c}, nil
}

// WithStalled is the port with its Stalled report set (A1401): the composition root sets it once its logger exists. The port itself is unchanged.
func (p *Port) WithStalled(f func(node string, unresolved []string, flags int)) *Port {
	c := p.c
	c.Stalled = f
	return &Port{c: c}
}

// canonicalInput is canonical-input.v2 as this port writes it: every required member, no optional one.
type canonicalInput struct {
	SchemaVersion string `json:"schema_version"`
	RequestID     string `json:"request_id"`
	CorrelationID string `json:"correlation_id"`
	TenantID      string `json:"tenant_id"`
	SessionID     string `json:"session_id"`
	PrincipalRef  string `json:"principal_ref"`
	Channel       string `json:"channel"`
	Mode          string `json:"mode"`
	Text          string `json:"text"`
	ReceivedAt    string `json:"received_at"`
}

// Interpret compiles one admitted turn. Order: the turn is checked, the session resolved and checked against the verified one, the canonical input built, the Interpreter asked; then the answer is
// mapped. A refusal at the gate is GATE_FAILED with no error (the Interpreter recorded it first); every other failure is returned as the Interpreter gave it and stops the runner.
func (p *Port) Interpret(ctx context.Context, s orchestrator.Session, t orchestrator.Turn) (orchestrator.Interpretation, error) {
	text := strings.TrimSpace(t.Text)
	if n := utf8.RuneCountInString(text); n < 1 || n > maxTextChars || !utf8.ValidString(text) || !uuidRe.MatchString(t.RequestID) || !corrRe.MatchString(t.CorrelationID) {
		return orchestrator.Interpretation{}, ErrTurn
	}
	chosen, err := p.pack(s.TenantID, t.PackRef)
	if err != nil {
		return orchestrator.Interpretation{}, err
	}
	r, err := p.c.Sessions.Resolve(ctx, s)
	if err != nil {
		return orchestrator.Interpretation{}, err
	}
	if !r.Session.Valid() || r.Session.TenantID != s.TenantID || r.Session.PrincipalID != s.PrincipalID || !kindRe.MatchString(r.ActorKind) {
		return orchestrator.Interpretation{}, ErrSession
	}
	a, err := p.c.Admissions.Lookup(ctx, s, t.InputReceivedRef)
	if err != nil {
		return orchestrator.Interpretation{}, fmt.Errorf("%w: lookup: %w", ErrInput, err)
	}
	if a.EventType != "INPUT_RECEIVED" || a.TenantID != s.TenantID || a.PrincipalID != s.PrincipalID || a.CorrelationID != t.CorrelationID || a.RequestID != t.RequestID {
		return orchestrator.Interpretation{}, ErrInput
	}
	ci, err := json.Marshal(canonicalInput{SchemaVersion: "2.0", RequestID: t.RequestID, CorrelationID: t.CorrelationID, TenantID: r.Session.TenantID, SessionID: r.Session.AuthnRef,
		PrincipalRef: r.Session.PrincipalID, Channel: "text", Mode: "MODE_1", Text: text, ReceivedAt: p.c.Clock.Now().UTC().Format("2006-01-02T15:04:05Z")})
	if err != nil {
		return orchestrator.Interpretation{}, ErrTurn
	}
	var prior *intentstore.Admitted
	if t.Follows {
		if p.c.Priors == nil {
			return orchestrator.Interpretation{}, ErrNotUsable
		}
		a, err := p.c.Priors.PriorOf(ctx, s, t.CorrelationID)
		if err != nil {
			return orchestrator.Interpretation{}, fmt.Errorf("%w: the version it follows: %w", ErrInput, err)
		}
		prior = &a
	}
	res, err := p.c.Interpreter.Interpret(ctx, interpreter.Input{Prior: prior, Session: r.Session, Actor: r.ActorKind + ":" + r.Session.PrincipalID, CorrelationID: t.CorrelationID, RawRef: a.ObjectRef, Spoken: a.Spoken,
		Request: understanding.CompileRequest{CanonicalInput: ci, PackRef: chosen.Ref}})
	if err != nil {
		var rej *understanding.Rejection
		if errors.As(err, &rej) {
			return orchestrator.Interpretation{Kind: orchestrator.GateFailed}, nil
		}
		return orchestrator.Interpretation{}, err
	}
	o := res.Intent.Object()
	ref := string(o.IntentId) + "@" + strconv.Itoa(int(o.Version))
	required, ok := chosen.Required.RequiredSlots(string(o.IntentNode))
	if !ok {
		return orchestrator.Interpretation{}, ErrPack
	}
	if open := unresolved(o.Slots, required); len(open) > 0 || slices.ContainsFunc(o.AmbiguityFlags, func(f string) bool { return f == "" || f != p.c.Reresolved }) {
		if p.c.Stalled != nil {
			p.c.Stalled(string(o.IntentNode), stallNames(o.Slots, open, o.AmbiguityFlags), len(o.AmbiguityFlags))
		}
		return orchestrator.Interpretation{Kind: orchestrator.NeedsClarification, IntentRef: ref}, nil
	}
	return orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: ref}, nil
}

// satisfied: every required slot is present and resolved. A slot says it is resolved only with a `status` member that is the string RESOLVED: a `status` that is present and anything
// else (null, a number, an empty string, another case) is unresolved, so the port does not rely on the gate to have kept such a value out (EL's read of noema#661). A slot with no `status`
// member is resolved only when it is a Reference, the one slot type the intent-object contract gives no status; any other type without one is unresolved. Anything that cannot be read is unresolved.
func satisfied(slots map[string]contracts.IntentSlotV2Slot, required []string) bool {
	return len(unresolved(slots, required)) == 0
}

var stallWord = regexp.MustCompile(`^[A-Za-z_]{1,32}$`)

// stallNames is what the Stalled report names (A1401): each open slot with its status word (`subject_resource:AMBIGUOUS`) and each ambiguity flag as `flag:<code>`. A word that is not a plain
// code is said as `other`, so no value of a requester or a model is ever carried.
func stallNames(slots map[string]contracts.IntentSlotV2Slot, open, flags []string) []string {
	out := make([]string, 0, len(open)+len(flags))
	for _, name := range open {
		word := "none"
		var head map[string]json.RawMessage
		if raw, ok := slots[name]; ok && json.Unmarshal(raw, &head) == nil {
			var w string
			if json.Unmarshal(head["status"], &w) == nil && w != "" {
				word = w
				if !stallWord.MatchString(w) {
					word = "other"
				}
			}
		}
		out = append(out, name+":"+word)
	}
	for _, f := range flags {
		if !stallWord.MatchString(f) {
			f = "other"
		}
		out = append(out, "flag:"+f)
	}
	return out
}

// unresolved is the required slots that are not resolved by that rule, in the order given.
func unresolved(slots map[string]contracts.IntentSlotV2Slot, required []string) []string {
	var open []string
	for _, name := range required {
		if !resolved(slots, name) {
			open = append(open, name)
		}
	}
	return open
}

func resolved(slots map[string]contracts.IntentSlotV2Slot, name string) bool {
	raw, ok := slots[name]
	if !ok {
		return false
	}
	var head map[string]json.RawMessage
	if json.Unmarshal(raw, &head) != nil || head == nil {
		return false
	}
	var word string
	if status, has := head["status"]; has {
		return json.Unmarshal(status, &word) == nil && word == string(contracts.IntentSlotV2SlotStatusRESOLVED)
	}
	return json.Unmarshal(head["type"], &word) == nil && word == string(contracts.IntentSlotV2SlotTypeReference)
}

type packNodes struct {
	IntentNodes []struct {
		NodeID string `json:"node_id"`
		Slots  []struct {
			Name     string `json:"name"`
			Required bool   `json:"required"`
		} `json:"slots"`
	} `json:"intent_nodes"`
}

type fromPack map[string][]string

// RequiredFromPack reads each intent node's required slots from the pack's data (A262 point 4: the required-slot set comes from the pack, never from a literal here). It refuses data it cannot
// trust: not a JSON object, data after it, no nodes, a node or a slot with no name, a repeated node or slot, a `required` that is not a boolean. The names are sorted.
func RequiredFromPack(raw []byte) (Required, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var f packNodes
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%w: the pack is not a JSON object", ErrPack)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: the pack has data after the object", ErrPack)
	}
	if len(f.IntentNodes) == 0 {
		return nil, fmt.Errorf("%w: the pack has no intent nodes", ErrPack)
	}
	out := fromPack{}
	for _, n := range f.IntentNodes {
		if n.NodeID == "" {
			return nil, fmt.Errorf("%w: an intent node has no id", ErrPack)
		}
		if _, dup := out[n.NodeID]; dup {
			return nil, fmt.Errorf("%w: an intent node is repeated", ErrPack)
		}
		seen := map[string]bool{}
		req := []string{}
		for _, sl := range n.Slots {
			if sl.Name == "" || seen[sl.Name] {
				return nil, fmt.Errorf("%w: a slot has no name or is repeated", ErrPack)
			}
			seen[sl.Name] = true
			if sl.Required {
				req = append(req, sl.Name)
			}
		}
		sort.Strings(req)
		out[n.NodeID] = req
	}
	return out, nil
}

// RequiredSlots returns a copy of the node's required slot names; false for a node the pack does not describe.
func (f fromPack) RequiredSlots(node string) ([]string, bool) {
	r, ok := f[node]
	return append([]string(nil), r...), ok
}

// pack chooses the pack of the turn. With Packs it is the tenant's own choice; with one pack it is that pack, and a conversation that declared another is refused (A1361: a declared pack the
// process does not serve is never answered with the one it does).
func (p *Port) pack(tenantID, declared string) (Pack, error) {
	if p.c.Packs != nil {
		chosen, err := p.c.Packs.Select(tenantID, declared)
		if err != nil || chosen.Required == nil || !packRefRe.MatchString(chosen.Ref) {
			return Pack{}, ErrPackRef
		}
		return chosen, nil
	}
	if declared != "" && declared != p.c.PackRef {
		return Pack{}, ErrPackRef
	}
	return Pack{Ref: p.c.PackRef, Required: p.c.Required}, nil
}
