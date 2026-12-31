// Package proposal builds an Intent Object from a third-party agent's verified ActionProposal (BEN-39 P5; A1490 D1 and D2; REQ-TRU-011; POC-FR-16). The build is
// deterministic and calls no model (INV-01): the intent is a function of the proposal's capability, target and parameters, the verified agent session and the pack's data.
// The proposal's stated reasoning never enters it (AGENT-09). Whatever the builder cannot map exactly is refused, never guessed (REQ-INT-002).
package proposal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Reason is why the builder refused a proposal. A reason never carries the proposal's text (AGENT-13).
type Reason string

const (
	ReasonUnknownCapability  Reason = "UNKNOWN_CAPABILITY"  // the pack registers no such capability
	ReasonNoNode             Reason = "NO_NODE"             // no intent node, or more than one, answers the capability's expected outcome
	ReasonTargetKind         Reason = "TARGET_KIND"         // the target is not of the subject slot's resource kind, or the node has no single subject
	ReasonUnknownParam       Reason = "UNKNOWN_PARAM"       // a parameter is not a slot of the node, or names the subject
	ReasonParamType          Reason = "PARAM_TYPE"          // a parameter the builder cannot map exactly: not a string, or a slot type the builder does not fill (a Resource slot)
	ReasonParamValue         Reason = "PARAM_VALUE"         // a value outside the slot's vocabulary
	ReasonCapabilityMismatch Reason = "CAPABILITY_MISMATCH" // a capability slot names another capability
	ReasonNoCapabilitySlot   Reason = "NO_CAPABILITY_SLOT"  // the node has no capability slot, so Trust would ask for the node's own write, not the capability named (SR on #1585)
	ReasonSession            Reason = "SESSION"             // the agent session or the reference is incomplete: a bug of the caller
)

// Error is the builder's refusal.
type Error struct{ Reason Reason }

func (e *Error) Error() string {
	return "proposal: the proposal cannot be built into an intent: " + string(e.Reason)
}

func refuse(r Reason) error { return &Error{Reason: r} }

// ErrPack is returned by NewBuilder for pack data that cannot give one exact mapping.
var ErrPack = errors.New("proposal: the pack data is not usable")

// The markers the gate requires: the core never signs at the gate (ruling A166 item 1); the intent store signs on admission.
const unsigned = "unsigned"

var (
	idRe        = regexp.MustCompile(`^int_[0-9A-Za-z]{2,32}$`)
	corrRe      = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	rawRefRe    = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)
	timestampRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
)

// Ref is what the core mints for the intent: its id, the proposal's correlation, the injected time and the PROPOSAL_RECEIVED event the intent is built from (raw_ref).
type Ref struct {
	IntentID      string
	CorrelationID string
	CreatedAt     string
	RawRef        string
}

type slot struct {
	typ          string
	resourceKind string
	vocabulary   map[string]bool
	capability   bool
}

type node struct {
	id      string
	subject string
	slots   map[string]slot
}

type capability struct {
	node    node
	outcome string
}

// Builder maps proposals for one loaded pack. Build it once with NewBuilder.
type Builder struct {
	packID, packVersion string
	units               map[string]bool // the pack's `units[].code`: the only units an amount parameter may name (A905, A2277)
	caps                map[string]capability
	// own answers the one write a node asks for by being the node it is (GW1, A1390, A1394), as Trust reads it; nil answers none.
	own func(node string) string
}

// WithOwnCapability returns a copy of the builder that reads a node's own write with own: the answer Trust reads for an intent whose node names no capability slot
// (A1390). A proposal on such a node is built only when the capability it names is exactly that write, so Trust is asked for nothing but what the agent named.
// Any other capability, and a node own gives no write for, stays NO_CAPABILITY_SLOT (SR on #1585: refused, never guessed). A2250, case 35.
func (b *Builder) WithOwnCapability(own func(node string) string) *Builder {
	c := *b
	c.own = own
	return &c
}

type packFile struct {
	PackID      string `json:"pack_id"`
	PackVersion string `json:"pack_version"`
	Units       []struct {
		Code string `json:"code"`
	} `json:"units"`
	IntentNodes []struct {
		NodeID      string   `json:"node_id"`
		SubjectSlot *string  `json:"subject_slot"`
		Outcomes    []string `json:"outcome_definitions"`
		Slots       []struct {
			Name         string   `json:"name"`
			Type         string   `json:"type"`
			ResourceKind string   `json:"resource_kind"`
			Vocabulary   []string `json:"vocabulary"`
			References   string   `json:"references"`
		} `json:"slots"`
	} `json:"intent_nodes"`
	Capabilities []struct {
		CapabilityID    string `json:"capability_id"`
		ExpectedOutcome string `json:"expected_outcome"`
	} `json:"capabilities"`
}

func packErr(why string) error { return fmt.Errorf("%w: %s", ErrPack, why) }

// NewBuilder reads the mapping from the pack's data: each capability's expected outcome, and the one intent node that names that outcome. A capability that no node, or
// more than one node, answers is mapped to none (its proposals are refused); a repeated capability, node or slot is refused here.
func NewBuilder(raw []byte) (*Builder, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var f packFile
	if err := dec.Decode(&f); err != nil {
		return nil, packErr("the pack is not a JSON object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, packErr("the pack has data after the object")
	}
	if f.PackID == "" || f.PackVersion == "" {
		return nil, packErr("the pack names no id or version")
	}
	byOutcome := map[string][]node{}
	seenNodes := map[string]bool{}
	for _, n := range f.IntentNodes {
		if n.NodeID == "" || seenNodes[n.NodeID] {
			return nil, packErr("an intent node has no id or is repeated")
		}
		seenNodes[n.NodeID] = true
		nd := node{id: n.NodeID, slots: map[string]slot{}}
		var resources []string
		for _, s := range n.Slots {
			if s.Name == "" {
				return nil, packErr("a slot has no name")
			}
			if _, dup := nd.slots[s.Name]; dup {
				return nil, packErr("a slot is repeated")
			}
			sl := slot{typ: s.Type, resourceKind: s.ResourceKind, capability: s.References == "capability"}
			if len(s.Vocabulary) > 0 {
				sl.vocabulary = map[string]bool{}
				for _, v := range s.Vocabulary {
					sl.vocabulary[v] = true
				}
			}
			nd.slots[s.Name] = sl
			if s.Type == "Resource" {
				resources = append(resources, s.Name)
			}
		}
		switch {
		case n.SubjectSlot != nil:
			if nd.slots[*n.SubjectSlot].typ != "Resource" {
				return nil, packErr("a node's subject slot is not one of its Resource slots")
			}
			nd.subject = *n.SubjectSlot
		case len(resources) == 1:
			nd.subject = resources[0]
		}
		for _, o := range n.Outcomes {
			byOutcome[o] = append(byOutcome[o], nd)
		}
	}
	for o, nodes := range byOutcome {
		if len(nodes) > 1 {
			return nil, packErr("more than one intent node names the outcome " + o)
		}
	}
	b := &Builder{packID: f.PackID, packVersion: f.PackVersion, caps: map[string]capability{}, units: map[string]bool{}}
	for _, u := range f.Units {
		if u.Code == "" {
			return nil, packErr("a unit has no code")
		}
		b.units[u.Code] = true
	}
	for _, c := range f.Capabilities {
		if c.CapabilityID == "" {
			return nil, packErr("a capability has no id")
		}
		if _, dup := b.caps[c.CapabilityID]; dup {
			return nil, packErr("a capability is repeated")
		}
		cp := capability{outcome: c.ExpectedOutcome}
		if nodes := byOutcome[c.ExpectedOutcome]; len(nodes) == 1 {
			cp.node = nodes[0]
		}
		b.caps[c.CapabilityID] = cp
	}
	return b, nil
}

// Build returns the canonical bytes (RFC 8785) of the intent-object.v5 the proposal maps to, for the gate's AdmitProposal. The principal is the verified session's, written in
// full with the agent's members (INV-12): actor_kind AGENT, the delegation, the agent, assurance SESSION and the verification facts, which must be all nine (A1512).
func (b *Builder) Build(p contracts.ActionProposalV1, s understanding.AgentSession, r Ref) ([]byte, error) {
	if !s.Complete() || !idRe.MatchString(r.IntentID) || !corrRe.MatchString(r.CorrelationID) || !timestampRe.MatchString(r.CreatedAt) || !rawRefRe.MatchString(r.RawRef) {
		return nil, refuse(ReasonSession)
	}
	c, ok := b.caps[string(p.CapabilityId)]
	if !ok {
		return nil, refuse(ReasonUnknownCapability)
	}
	if c.node.id == "" {
		return nil, refuse(ReasonNoNode)
	}
	ownWrite := b.own != nil && b.own(c.node.id) == string(p.CapabilityId)
	slots, err := c.node.slotsFor(p, ownWrite, b.units)
	if err != nil {
		return nil, err
	}
	actor, assurance := contracts.EnumsV4ActorKindAGENT, contracts.EnumsV4AssuranceSESSION
	dlg, agent := contracts.CommonV3DelegationId(s.DelegationRef), contracts.CommonV3AgentId(s.AgentID)
	o := contracts.IntentObjectV5{
		SchemaVersion: "5.0", IntentId: contracts.CommonV3IntentId(r.IntentID), Version: 1, Supersedes: nil, TenantId: contracts.CommonV3TenantId(s.TenantID),
		CorrelationId: contracts.CommonV3CorrelationId(r.CorrelationID), CreatedAt: contracts.CommonV3Timestamp(r.CreatedAt),
		Principal: contracts.IntentObjectV5Principal{PrincipalId: contracts.CommonV3PrincipalId(s.PrincipalID), PrincipalType: s.PrincipalType, AuthnRef: contracts.CommonV3SessionId(s.AuthnRef),
			AssertedBy: s.AssertedBy, ActorKind: &actor, DelegationRef: &dlg, Assurance: &assurance, AgentId: &agent,
			AgentVerification: &contracts.IntentObjectV5PrincipalAgentVerification{Facts: understanding.SortedFacts(s.Facts)}},
		Source:             contracts.IntentObjectV5Source{Mode: contracts.EnumsV4ModeMODE2, Channel: contracts.IntentObjectV5SourceChannelProposal, LocaleDetected: []string{}, RawRef: r.RawRef},
		Pack:               contracts.IntentObjectV5Pack{PackId: contracts.CommonV3Vertical(b.packID), PackVersion: contracts.CommonV3Semver(b.packVersion)},
		IntentNode:         contracts.CommonV3PackId(c.node.id),
		Slots:              slots,
		AmbiguityFlags:     []string{},
		DesiredOutcomeRefs: []contracts.CommonV3PackId{contracts.CommonV3PackId(c.outcome)},
		Status:             contracts.EnumsV4IntentStatusVALIDATED,
		Sig:                contracts.CommonV3Sig{KeyId: unsigned, Value: unsigned},
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return nil, fmt.Errorf("proposal: marshal: %w", err)
	}
	var generic any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&generic); err != nil {
		return nil, fmt.Errorf("proposal: %w", err)
	}
	return crypto.CanonicalJSON(generic)
}

// slotsFor maps the target and the parameters onto the node's slots. The target fills the subject slot; a string parameter fills the Reference slot of its name, inside the slot's
// vocabulary when it has one, or the node's own TimeRef, Quantity or Party slot of its name (A2277: windowOf, amountOf, a surface form); a capability slot holds the proposal's
// capability. A parameter the node lacks, a parameter naming the subject, a non-string value and a slot of any other type are refused. A required slot with no parameter is left out: Trust asks for it (CLARIFY), as for any intent. A node with no capability slot is refused, and the capability slot
// the builder fills is held to its vocabulary (SR and EL on #1585).
func (n node) slotsFor(p contracts.ActionProposalV1, ownWrite bool, units map[string]bool) (map[string]contracts.IntentSlotV3Slot, error) {
	if n.subject == "" {
		return nil, refuse(ReasonTargetKind)
	}
	if !n.hasCapabilitySlot() && !ownWrite {
		// SR condition 2 on #1585: with no capability slot Trust would ask for the node's own write, not the capability the agent named. Refused, never guessed,
		// unless the capability named is that own write (A1390, A2250).
		return nil, refuse(ReasonNoCapabilitySlot)
	}
	subject := n.slots[n.subject]
	target := string(p.TargetRef)
	kind, _, found := strings.Cut(target, ":")
	if !found || kind != subject.resourceKind {
		return nil, refuse(ReasonTargetKind)
	}
	out := map[string]contracts.IntentSlotV3Slot{}
	put := func(name string, v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("proposal: %w", err)
		}
		out[name] = contracts.IntentSlotV3Slot(raw)
		return nil
	}
	if err := put(n.subject, map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": target, "candidates_ref": nil}); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(p.Params))
	for name := range p.Params {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sl, ok := n.slots[name]
		if !ok || name == n.subject {
			return nil, refuse(ReasonUnknownParam)
		}
		var value string
		if json.Unmarshal(p.Params[name], &value) != nil || !mappedTypes[sl.typ] {
			return nil, refuse(ReasonParamType)
		}
		switch sl.typ {
		case "Quantity": // A2277: "<minor units> <unit>", a whole positive number and a unit the pack declares; Trust ranks it (A1297)
			minor, unit, ok := amountOf(value, units)
			if !ok {
				return nil, refuse(ReasonParamValue)
			}
			if err := put(name, map[string]any{"type": "Quantity", "value": minor, "unit": unit, "status": "RESOLVED", "surface_form": value}); err != nil {
				return nil, err
			}
			continue
		case "Party": // A2277: the agent's text, kept as a surface form with no status: it resolves no one; Trust's ranking compares it with the candidates (A1297)
			if strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 { // control and invisible format characters (zero-width, bidirectional, soft hyphen)
				return nil, refuse(ReasonParamValue)
			}
			if err := put(name, map[string]any{"type": "Party", "surface_form": value}); err != nil {
				return nil, err
			}
			continue
		}
		if sl.typ == "TimeRef" { // A2277: the agent sends the node's own time window; Trust re-checks the subject inside it (A1297)
			from, to, ok := windowOf(value)
			if !ok {
				return nil, refuse(ReasonParamValue)
			}
			if err := put(name, map[string]any{"type": "TimeRef", "status": "RESOLVED", "window": []string{from, to}, "surface_form": value}); err != nil {
				return nil, err
			}
			continue
		}
		switch {
		case sl.capability && value != string(p.CapabilityId):
			return nil, refuse(ReasonCapabilityMismatch)
		case sl.vocabulary != nil && !sl.vocabulary[value]:
			return nil, refuse(ReasonParamValue)
		}
		if err := put(name, map[string]any{"type": "Reference", "status": "RESOLVED", "value": value}); err != nil {
			return nil, err
		}
	}
	for name, sl := range n.slots {
		if _, set := out[name]; !set && sl.capability {
			if sl.vocabulary != nil && !sl.vocabulary[string(p.CapabilityId)] { // EL on #1585: the filled slot is held to its vocabulary, as a parameter is
				return nil, refuse(ReasonParamValue)
			}
			if err := put(name, map[string]any{"type": "Reference", "status": "RESOLVED", "value": string(p.CapabilityId)}); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// hasCapabilitySlot: the node has a slot that references a capability, so the intent names the capability the agent named.
func (n node) hasCapabilitySlot() bool {
	for _, sl := range n.slots {
		if sl.capability {
			return true
		}
	}
	return false
}

// mappedTypes are the slot types a parameter fills (A2277: a node's own terms; a Resource slot is filled by the target only).
var mappedTypes = map[string]bool{"Reference": true, "TimeRef": true, "Quantity": true, "Party": true}

// amountForm is an amount parameter: a whole positive number of minor units with no sign and no leading zero, one space, and a unit.
var amountForm = regexp.MustCompile(`\A([1-9][0-9]{0,15}) ([^ ]+)\z`)

// amountOf reads an amount parameter (A2277): "<minor units> <unit>", the number at most money.v2's MinorAmount maximum and the unit one the pack declares (A905: core holds no
// list of units). Zero is refused: a candidate search reads an amount of one minor unit or more.
func amountOf(s string, units map[string]bool) (int64, string, bool) {
	m := amountForm.FindStringSubmatch(s)
	if m == nil || !units[m[2]] {
		return 0, "", false
	}
	minor, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || minor > maxMinor {
		return 0, "", false
	}
	return minor, m[2], true
}

// maxMinor is money.v2's MinorAmount maximum (2^53 - 1).
const maxMinor = 9007199254740991

// instantForm is common.v1's Timestamp: an RFC 3339 instant in UTC with a Z suffix.
var instantForm = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z\z`)

// windowOf reads a time window parameter (A2277). action-proposal.v1's parameters are scalars, so a window is one string: two instants of common.v1's Timestamp form joined
// by "/", the ISO 8601 interval form, from first and from <= to. Anything else is not a window: a duration, an offset, a date alone, spaces, an impossible date.
func windowOf(s string) (from, to string, ok bool) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 || !instantForm.MatchString(parts[0]) || !instantForm.MatchString(parts[1]) {
		return "", "", false
	}
	f, err1 := time.Parse(time.RFC3339Nano, parts[0])
	t, err2 := time.Parse(time.RFC3339Nano, parts[1])
	if err1 != nil || err2 != nil || f.After(t) {
		return "", "", false
	}
	return parts[0], parts[1], true
}
