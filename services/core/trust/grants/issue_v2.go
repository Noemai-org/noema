package grants

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// ErrSlot is returned for a governed slot that cannot be bound: no family, no subject reference, a key the connector contract would refuse, or an epoch below 1 (A890, A1086).
var ErrSlot = errors.New("grants: the effect slot of a governed write cannot be bound")

// GovernedSlot is the effect slot a governed write's grant is issued for (A890, A943, A1086; REQ-EXE-009). Family is the slot family the capability's descriptor declares
// (`governed_write.slot_key.family`); SubjectRef is the evidence-resolved reference of the original the write corrects, never request text; Epoch is the slot's epoch, at least 1. The
// grant's slot key is formed from the family and the subject reference by platform/slotkey, and from nothing else.
type GovernedSlot struct {
	Family     string
	SubjectRef string
	Epoch      int64
	// Occurrence is the occurrence of the resource this write acts on, fixed from the state read before the action and stored (A1923; design v4.3 §12). Empty: the slot is
	// keyed by the resource alone, as before.
	Occurrence string
}

// IssueV2 builds, signs and returns the decision-grant.v2 for one write plan step of an ALLOW decision, carrying the slot key and the slot epoch of a governed write. It makes the same
// refusals as Issue, in the same order, and ErrSlot for a slot that cannot be bound. The signature is over the v2 label (crypto.GrantV2SigningMessage), so a v1 signature never verifies
// as a v2 one.
func (i *Issuer) IssueV2(ctx context.Context, d decide.Decision, s Step, slot GovernedSlot) (contracts.DecisionGrantV2, error) {
	return i.issueV2(ctx, d, s, &slot)
}

// IssueStepV2 issues the decision-grant.v2 of a step that needs one (BEN-39 P5b): a governed step (its Slot) or an agent's step (its Agent), or both. A step that is neither is ErrStep: it is
// issued a v1 grant by Issue.
func (i *Issuer) IssueStepV2(ctx context.Context, d decide.Decision, s Step) (contracts.DecisionGrantV2, error) {
	if s.Slot == nil && s.Agent == nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("%w: a step that is neither governed nor an agent's is issued a v1 grant", ErrStep)
	}
	return i.issueV2(ctx, d, s, s.Slot)
}

// issueV2 builds and signs the v2 grant: the slot members when slot is set, the agent members (actor kind AGENT, the delegation, the SESSION assurance) when s.Agent is set. The signature covers them.
func (i *Issuer) issueV2(ctx context.Context, d decide.Decision, s Step, slot *GovernedSlot) (contracts.DecisionGrantV2, error) {
	if err := ctx.Err(); err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("grants: no grant: %w", err)
	}
	p, err := i.begin(d, s)
	if err != nil {
		return contracts.DecisionGrantV2{}, err
	}
	return i.issueV2With(ctx, s, p, slot)
}

// buildV2 is the unsigned decision-grant.v2 of a step: the slot members when slot is set, the agent members when s.Agent is set. ErrSlot for a slot that cannot be bound.
func buildV2(s Step, p parts, slot *GovernedSlot) (contracts.DecisionGrantV2, error) {
	versions := make([]contracts.DecisionGrantV2TargetVersionsItem, 0, len(s.TargetVersions))
	for _, tv := range s.TargetVersions {
		versions = append(versions, contracts.DecisionGrantV2TargetVersionsItem(tv))
	}
	g := contracts.DecisionGrantV2{
		SchemaVersion: schemaV2, TenantId: contracts.CommonV1TenantId(s.TenantID), CorrelationId: contracts.CommonV1CorrelationId(s.CorrelationID),
		GrantId: contracts.CommonV1GrantId(p.grantID), DecisionId: contracts.CommonV1DecisionId(s.DecisionID), PrincipalId: contracts.CommonV1PrincipalId(s.PrincipalID),
		IntentHash: s.IntentHash, CapabilityId: contracts.CommonV1PackId(s.CapabilityID), TargetRef: contracts.CommonV1ResourceRef(s.TargetRef),
		ParamsHash: s.ParamsHash, EvidenceSetHash: s.EvidenceSetHash, PlanHash: s.PlanHash, PlanStep: s.PlanStep, TargetVersions: versions,
		PolicyVersion: p.policy, PackVersion: p.basis.PackVersion,
		NotBefore: contracts.CommonV1Timestamp(p.notBefore), ExpiresAt: contracts.CommonV1Timestamp(p.expiry),
		Nonce: p.nonce, SingleUse: true,
	}
	if slot != nil {
		key, err := slotkey.Derive(slot.Family, slot.SubjectRef)
		if slot.Occurrence != "" { // A1923: a second occurrence of the resource is a new effect, on its own slot
			key, err = slotkey.ForOccurrence(slot.Family, slot.SubjectRef, slot.Occurrence)
		}
		if err != nil || slot.Epoch < 1 {
			return contracts.DecisionGrantV2{}, ErrSlot
		}
		sk, epoch := contracts.CommonV2SlotKey(key), slot.Epoch
		g.SlotKey, g.SlotEpoch = &sk, &epoch
	}
	if s.Agent != nil {
		kind, dlg, assurance := contracts.EnumsV2ActorKindAGENT, contracts.CommonV2DelegationId(s.Agent.DelegationRef), contracts.EnumsV2AssuranceSESSION
		g.ActorKind, g.DelegationRef, g.Assurance = &kind, &dlg, &assurance
	}
	if s.ConfirmationEventID != "" {
		c := contracts.CommonV1ConfirmationEventId(s.ConfirmationEventID)
		g.ConfirmationEventId = &c
	}
	return g, nil
}

// issueV2With signs the v2 grant of a step whose parts begin has drawn.
func (i *Issuer) issueV2With(ctx context.Context, s Step, p parts, slot *GovernedSlot) (contracts.DecisionGrantV2, error) {
	g, err := buildV2(s, p, slot)
	if err != nil {
		return contracts.DecisionGrantV2{}, err
	}
	canon, err := canonicalOf(g)
	if err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("%w: %v", ErrStep, err)
	}
	sig, err := i.signer.Sign(ctx, crypto.GrantV2SigningMessage(canon))
	if err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("grants: sign: %w", err)
	}
	g.Sig = contracts.CommonV1Sig{KeyId: i.signer.KeyID(), Value: sig}
	raw, err := json.Marshal(g)
	if err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("grants: %w", err)
	}
	var checked contracts.DecisionGrantV2
	if err := json.Unmarshal(raw, &checked); err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("%w: %v", ErrStep, err)
	}
	return g, nil
}
