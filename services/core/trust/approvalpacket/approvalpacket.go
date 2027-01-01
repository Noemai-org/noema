// Package approvalpacket assembles the approval packet a human approver is shown (REQ-TRU-015, CON-12) and hashes it.
//
// Build takes values Trust has already read from the Record and the evidence; the Input type has no member for a model's text, so nothing a model wrote can reach the packet (INV-01, AGENT-09).
// Every value is checked against the same bounds as contracts/schemas/approval-packet.v1.json, the generated model does not check patterns; the target is masked to its last four digits
// (AGENT-13); text that comes from the pack is refused, never silently changed, when it holds a run of digits. Hash is the SHA-256 of the RFC 8785 form of the packet: Trust carries it in the
// confirmation request and puts it inside the binding hash (TRU-17, INV-25). The packet carries no binding hash itself, because the hash would depend on itself.
//
// Implements REQ-TRU-015. SoT: INV-01, INV-25, AGENT-13.
//
// The total is the amount the grant executes (A892, A954). Build is never given a total: it is given the money parameters the grant's params_hash binds (BoundParams), the name of the one the
// capability executes (ExecutedParam), and the pack's declared operation on each part (Part.Op, add or subtract). It recomputes the total from the parts and refuses a packet whose recomputed
// total is not the bound amount (ErrTotalNotBound), or whose bound amount is missing. The caller recomputes nothing and cannot choose the figure shown.
//
// May import: the standard library, internal/contracts, platform/crypto, record/payloadguard (the one masker). Must never: read a clock, an environment variable, a database or the
// network, or import a model or provider package.
package approvalpacket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// The errors of Build. Each wraps a detail that names the member and never the value.
var (
	// ErrInvalid is a member that is malformed or outside its contract bound.
	ErrInvalid = errors.New("approvalpacket: a member is malformed or outside its bound")
	// ErrDigitRun is text from the pack that holds a run of more than four digits (AGENT-13).
	ErrDigitRun = errors.New("approvalpacket: pack text holds a run of more than four digits")
	// ErrTotalNotBound is a total that is not the amount the grant executes, or no such amount (A892): the approver would be shown a figure that is not what is bound.
	ErrTotalNotBound = errors.New("approvalpacket: the total the parts give is not the amount bound to the grant")
	// ErrDerivation is a derivation whose money is not one currency in integer minor units within the contract's bounds.
	ErrDerivation = errors.New("approvalpacket: the derivation is not one currency in bounded integer minor units")
)

// Op is the operation the pack declares for a part of the derivation (A892: the pack decides, never Trust).
type Op string

const (
	// OpAdd adds the part to the running figure.
	OpAdd Op = "add"
	// OpSubtract subtracts the part from the running figure.
	OpSubtract Op = "subtract"
)

// Part is one part of the derivation of the value.
type Part struct {
	Label       string
	Amount      contracts.MoneyV2Money
	Op          Op     // declared by the pack
	EvidenceRef string // an evs_ snapshot id; empty when the part has no evidence
}

// Delegation is present when the requesting actor was not a person acting alone (N3).
type Delegation struct {
	ActorKind    string
	DelegationID string // empty when the actor is a person
}

// Input is everything the packet is made of, read by Trust from the Record, the evidence and the pack.
type Input struct {
	TenantID              string
	CorrelationID         string
	ConfirmationRequestID string
	DecisionID            string

	CapabilityID string
	Summary      string // from the pack's capability, never from a model
	Target       string // masked by Build

	// BoundParams are the money parameters the grant's params_hash binds, by name; ExecutedParam names the one the capability executes (A954). The packet's total is recomputed from Parts and must
	// equal that parameter. Neither is a packet member and neither is hashed.
	BoundParams   map[string]contracts.MoneyV2Money
	ExecutedParam string
	Parts         []Part

	ReasonCode    string
	PolicyVersion string

	SlotStatus    string
	ConnectorTier string
	RiskSignals   []string
	Delegation    *Delegation

	OnApprove string
	OnDecline string

	IntentHash      string
	ParamsHash      string
	PlanHash        string
	EvidenceSetHash string

	ExpiresAt time.Time
}

// The patterns and bounds of the contract (approval-packet.v1.json, common.v2.json, money.v2.json). The text bounds are in the expressions, so no number is written in code.
var (
	reTenant     = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	reCorr       = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	reRequest    = regexp.MustCompile(`^cfr_[0-9A-Za-z]{2,32}$`)
	reDecision   = regexp.MustCompile(`^dec_[0-9A-Za-z]{2,32}$`)
	reDelegation = regexp.MustCompile(`^dlg_[0-9A-Za-z]{2,32}$`)
	reSnapshot   = regexp.MustCompile(`^evs_[0-9A-Za-z]{2,32}$`)
	reCapability = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	reHash       = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	reReason     = regexp.MustCompile(`^([A-Z][A-Z0-9_]{2,63}|[a-z][a-z0-9]*\.reason\.[a-z][a-z0-9_]*)$`)
	rePolicy     = regexp.MustCompile(`^(?:[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?|sha256:[0-9a-f]{64})$`)
	reSlot       = regexp.MustCompile(`^[A-Z][A-Z_]{1,40}$`)
	reRisk       = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)
	reSummary    = regexp.MustCompile(`^[\s\S]{1,200}$`)
	reLabel      = regexp.MustCompile(`^[\s\S]{1,80}$`)
	reTarget     = regexp.MustCompile(`^[\s\S]{1,120}$`)
	reStep       = regexp.MustCompile(`^[\s\S]{1,300}$`)
	reCurrency   = regexp.MustCompile(`^[A-Z]{3}$`)
)

// maxParts and maxRisk are the contract's maxItems; maxMinor is the contract's M3 ceiling (2^53-1). They are kept as text and read by limit, so that no numeric literal stands in code.
const (
	maxPartsText = "20"
	maxMinorText = "9007199254740991"
)

func limit(text string) int64 {
	n, err := json.Number(text).Int64()
	if err != nil {
		panic("approvalpacket: a limit constant is not a number") // a build-time constant, covered by a test
	}
	return n
}

// checked is what the two builders share: the members of the packet that do not depend on whether it has an amount, each checked against its bound.
type checked struct {
	target  string
	risks   []string
	deleg   *contracts.ApprovalPacketV2SafetyDelegation
	expires contracts.CommonV2Timestamp
}

// check refuses any member outside its bound. It is the whole of the checks of Build that do not read the amount.
func check(in Input) (checked, error) {
	var zero checked
	checks := []struct {
		name string
		re   *regexp.Regexp
		v    string
	}{
		{"tenant_id", reTenant, in.TenantID}, {"correlation_id", reCorr, in.CorrelationID},
		{"confirmation_request_id", reRequest, in.ConfirmationRequestID}, {"decision_id", reDecision, in.DecisionID},
		{"action.capability_id", reCapability, in.CapabilityID}, {"eligibility.reason_code", reReason, in.ReasonCode},
		{"policy.policy_version", rePolicy, in.PolicyVersion}, {"safety.slot_status", reSlot, in.SlotStatus},
		{"hashes.intent_hash", reHash, in.IntentHash}, {"hashes.params_hash", reHash, in.ParamsHash},
		{"hashes.plan_hash", reHash, in.PlanHash}, {"hashes.evidence_set_hash", reHash, in.EvidenceSetHash},
		{"action.summary", reSummary, in.Summary}, {"action.target", reTarget, in.Target},
		{"next_step.on_approve", reStep, in.OnApprove}, {"next_step.on_decline", reStep, in.OnDecline},
	}
	for _, c := range checks {
		if !c.re.MatchString(c.v) {
			return zero, fmt.Errorf("%w: %s", ErrInvalid, c.name)
		}
	}
	switch in.ConnectorTier {
	case "A", "B", "C":
	default:
		return zero, fmt.Errorf("%w: safety.connector_tier", ErrInvalid)
	}
	if err := packText("action.summary", in.Summary); err != nil {
		return zero, err
	}
	if err := packText("next_step.on_approve", in.OnApprove); err != nil {
		return zero, err
	}
	if err := packText("next_step.on_decline", in.OnDecline); err != nil {
		return zero, err
	}
	risks, err := riskSignals(in.RiskSignals)
	if err != nil {
		return zero, err
	}
	deleg, err := delegation(in.Delegation)
	if err != nil {
		return zero, err
	}
	expires, err := instant(in.ExpiresAt)
	if err != nil {
		return zero, err
	}
	return checked{target: payloadguard.Mask(in.Target), risks: risks, deleg: deleg, expires: expires}, nil
}

// Build assembles the packet of a write that has an amount (version 2). It fails closed: any member outside its bound refuses the whole packet, and so does an input with no amount (A1337).
func Build(in Input) (contracts.ApprovalPacketV2, error) {
	var zero contracts.ApprovalPacketV2
	c, err := check(in)
	if err != nil {
		return zero, err
	}
	value, err := derive(in.Parts)
	if err != nil {
		return zero, err
	}
	if err := bound(in.BoundParams, in.ExecutedParam, value.Total); err != nil {
		return zero, err
	}
	return contracts.ApprovalPacketV2{
		SchemaVersion:         "2.0",
		TenantId:              contracts.CommonV2TenantId(in.TenantID),
		CorrelationId:         contracts.CommonV2CorrelationId(in.CorrelationID),
		ConfirmationRequestId: contracts.CommonV2ConfirmationRequestId(in.ConfirmationRequestID),
		DecisionId:            contracts.CommonV2DecisionId(in.DecisionID),
		Action:                contracts.ApprovalPacketV2Action{CapabilityId: contracts.CommonV2PackId(in.CapabilityID), Summary: in.Summary, Target: c.target},
		Value:                 value,
		Eligibility:           contracts.ApprovalPacketV2Eligibility{ReasonCode: in.ReasonCode, EvidenceSetHash: contracts.CommonV2Hash(in.EvidenceSetHash)},
		Policy:                contracts.ApprovalPacketV2Policy{PolicyVersion: in.PolicyVersion},
		Safety: contracts.ApprovalPacketV2Safety{
			SlotStatus: in.SlotStatus, ConnectorTier: contracts.ApprovalPacketV2SafetyConnectorTier(in.ConnectorTier), RiskSignals: c.risks, Delegation: c.deleg,
		},
		NextStep: contracts.ApprovalPacketV2NextStep{OnApprove: in.OnApprove, OnDecline: in.OnDecline},
		Hashes: contracts.ApprovalPacketV2Hashes{
			IntentHash: contracts.CommonV2Hash(in.IntentHash), ParamsHash: contracts.CommonV2Hash(in.ParamsHash),
			PlanHash: contracts.CommonV2Hash(in.PlanHash), EvidenceSetHash: contracts.CommonV2Hash(in.EvidenceSetHash),
		},
		ExpiresAt: c.expires,
	}, nil
}

// BuildNonMonetary assembles the packet of a write that moves no money (version 4, A2224(b); version 3 is kept for stored packets, A1598): the same members as Build's, with no `value`. The caller decides that the write is non-monetary from the pack's
// declared risk class and its lack of a magnitude parameter, never from the request; an input that carries an amount in any form (parts, bound parameters or an executed parameter) is refused, so a
// packet with no value can never hide an amount.
func BuildNonMonetary(in Input) (contracts.ApprovalPacketV4, error) {
	var zero contracts.ApprovalPacketV4
	if len(in.Parts) != 0 || len(in.BoundParams) != 0 || in.ExecutedParam != "" {
		return zero, fmt.Errorf("%w: a packet with no value carries no amount", ErrInvalid)
	}
	c, err := check(in)
	if err != nil {
		return zero, err
	}
	p := contracts.ApprovalPacketV4{
		SchemaVersion:         "4.0",
		TenantId:              contracts.CommonV2TenantId(in.TenantID),
		CorrelationId:         contracts.CommonV2CorrelationId(in.CorrelationID),
		ConfirmationRequestId: contracts.CommonV2ConfirmationRequestId(in.ConfirmationRequestID),
		DecisionId:            contracts.CommonV2DecisionId(in.DecisionID),
		Action:                contracts.ApprovalPacketV4Action{CapabilityId: contracts.CommonV2PackId(in.CapabilityID), Summary: in.Summary, Target: c.target},
		Eligibility:           contracts.ApprovalPacketV4Eligibility{ReasonCode: in.ReasonCode, EvidenceSetHash: contracts.CommonV2Hash(in.EvidenceSetHash)},
		Policy:                contracts.ApprovalPacketV4Policy{PolicyVersion: in.PolicyVersion},
		Safety: contracts.ApprovalPacketV4Safety{
			SlotStatus: in.SlotStatus, ConnectorTier: contracts.ApprovalPacketV4SafetyConnectorTier(in.ConnectorTier), RiskSignals: c.risks, Delegation: v4Delegation(c.deleg),
		},
		NextStep: contracts.ApprovalPacketV4NextStep{OnApprove: in.OnApprove, OnDecline: in.OnDecline},
		Hashes: contracts.ApprovalPacketV4Hashes{
			IntentHash: contracts.CommonV2Hash(in.IntentHash), ParamsHash: contracts.CommonV2Hash(in.ParamsHash),
			PlanHash: contracts.CommonV2Hash(in.PlanHash), EvidenceSetHash: contracts.CommonV2Hash(in.EvidenceSetHash),
		},
		ExpiresAt: c.expires,
	}
	if err := v4Text(p); err != nil {
		return zero, fmt.Errorf("%w: the packet text", err)
	}
	return p, nil
}

func v4Delegation(d *contracts.ApprovalPacketV2SafetyDelegation) *contracts.ApprovalPacketV4SafetyDelegation {
	if d == nil {
		return nil
	}
	return &contracts.ApprovalPacketV4SafetyDelegation{ActorKind: d.ActorKind, DelegationId: d.DelegationId}
}

// packText refuses text from the pack that holds a run of digits the masker would change.
func packText(name, s string) error {
	if payloadguard.Mask(s) != s {
		return fmt.Errorf("%w: %s", ErrDigitRun, name)
	}
	return nil
}

func riskSignals(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		if !reRisk.MatchString(s) || seen[s] {
			return nil, fmt.Errorf("%w: safety.risk_signals", ErrInvalid)
		}
		seen[s] = true
		out = append(out, s)
	}
	if int64(len(out)) > limit(maxPartsText) {
		return nil, fmt.Errorf("%w: safety.risk_signals", ErrInvalid)
	}
	return out, nil
}

func delegation(d *Delegation) (*contracts.ApprovalPacketV2SafetyDelegation, error) {
	if d == nil {
		return nil, nil
	}
	var kind contracts.EnumsV3ActorKind
	switch contracts.EnumsV3ActorKind(d.ActorKind) {
	case contracts.EnumsV3ActorKindHUMAN, contracts.EnumsV3ActorKindSERVICE, contracts.EnumsV3ActorKindAGENT:
		kind = contracts.EnumsV3ActorKind(d.ActorKind)
	default:
		return nil, fmt.Errorf("%w: safety.delegation.actor_kind", ErrInvalid)
	}
	out := &contracts.ApprovalPacketV2SafetyDelegation{ActorKind: kind}
	if d.DelegationID != "" {
		if !reDelegation.MatchString(d.DelegationID) {
			return nil, fmt.Errorf("%w: safety.delegation.delegation_id", ErrInvalid)
		}
		id := contracts.CommonV2DelegationId(d.DelegationID)
		out.DelegationId = &id
	}
	return out, nil
}

func money(m contracts.MoneyV2Money) bool {
	return reCurrency.MatchString(string(m.Currency)) && m.AmountMinor >= 0 && int64(m.AmountMinor) <= limit(maxMinorText)
}

// derive recomputes the total from the parts through their declared operations. The running figure starts at nothing and stays within 0 to the contract's ceiling, so a part that would take it
// below zero or past 2^53-1 refuses the packet.
func derive(parts []Part) (contracts.ApprovalPacketV2Value, error) {
	var zero contracts.ApprovalPacketV2Value
	if len(parts) == 0 || int64(len(parts)) > limit(maxPartsText) {
		return zero, fmt.Errorf("%w: value", ErrDerivation)
	}
	currency := parts[0].Amount.Currency
	ceiling := limit(maxMinorText)
	var running int64
	items := make([]contracts.ApprovalPacketV2ValueDerivationItem, 0, len(parts))
	for _, p := range parts {
		if !money(p.Amount) || p.Amount.Currency != currency {
			return zero, fmt.Errorf("%w: value.derivation", ErrDerivation)
		}
		amount := int64(p.Amount.AmountMinor)
		switch p.Op {
		case OpAdd:
			if amount > ceiling-running {
				return zero, fmt.Errorf("%w: value.derivation", ErrDerivation)
			}
			running += amount
		case OpSubtract:
			if amount > running {
				return zero, fmt.Errorf("%w: value.derivation", ErrDerivation)
			}
			running -= amount
		default:
			return zero, fmt.Errorf("%w: value.derivation.op", ErrDerivation)
		}
		if !reLabel.MatchString(p.Label) {
			return zero, fmt.Errorf("%w: value.derivation.label", ErrInvalid)
		}
		if err := packText("value.derivation.label", p.Label); err != nil {
			return zero, err
		}
		item := contracts.ApprovalPacketV2ValueDerivationItem{Label: p.Label, Op: contracts.ApprovalPacketV2ValueDerivationItemOp(p.Op), Part: p.Amount}
		if p.EvidenceRef != "" {
			if !reSnapshot.MatchString(p.EvidenceRef) {
				return zero, fmt.Errorf("%w: value.derivation.evidence_ref", ErrInvalid)
			}
			ref := contracts.CommonV2SnapshotId(p.EvidenceRef)
			item.EvidenceRef = &ref
		}
		items = append(items, item)
	}
	return contracts.ApprovalPacketV2Value{Total: contracts.MoneyV2Money{AmountMinor: contracts.MoneyV2MinorAmount(running), Currency: currency}, Derivation: items}, nil
}

// bound checks the recomputed total against the amount the grant executes: the named bound parameter must exist, be valid money, and equal the total in amount and currency.
func bound(params map[string]contracts.MoneyV2Money, name string, total contracts.MoneyV2Money) error {
	executed, found := params[name]
	if name == "" || !found {
		return fmt.Errorf("%w: value.total (no bound amount)", ErrTotalNotBound)
	}
	if !money(executed) {
		return fmt.Errorf("%w: the bound amount", ErrDerivation)
	}
	if executed.Currency != total.Currency || executed.AmountMinor != total.AmountMinor {
		return fmt.Errorf("%w: value.total", ErrTotalNotBound)
	}
	return nil
}

// instant is the contract's Timestamp: UTC, with a Z suffix, whole seconds. A zero or non-UTC time is refused, so no zone or clock can change the hash.
func instant(t time.Time) (contracts.CommonV2Timestamp, error) {
	if t.IsZero() || t.Location() != time.UTC || t.Nanosecond() != 0 {
		return "", fmt.Errorf("%w: expires_at", ErrInvalid)
	}
	return contracts.CommonV2Timestamp(t.Format(time.RFC3339)), nil
}

// Hash is "sha256:" and the hex SHA-256 of the RFC 8785 form of the packet.
func Hash[P contracts.ApprovalPacketV2 | contracts.ApprovalPacketV3 | contracts.ApprovalPacketV4](p P) (string, error) {
	canon, err := crypto.CanonicalJSON(p)
	if err != nil {
		return "", fmt.Errorf("approvalpacket: canonical form: %w", err)
	}
	sum := sha256.Sum256(canon)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
