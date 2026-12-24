package grants

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
}

// IssueV2 builds, signs and returns the decision-grant.v2 for one write plan step of an ALLOW decision, carrying the slot key and the slot epoch of a governed write. It makes the same
// refusals as Issue, in the same order, and ErrSlot for a slot that cannot be bound. The signature is over the v2 label (crypto.GrantV2SigningMessage), so a v1 signature never verifies
// as a v2 one.
func (i *Issuer) IssueV2(d decide.Decision, s Step, slot GovernedSlot) (contracts.DecisionGrantV2, error) {
	p, err := i.begin(d, s)
	if err != nil {
		return contracts.DecisionGrantV2{}, err
	}
	key, err := slotkey.Derive(slot.Family, slot.SubjectRef)
	if err != nil || slot.Epoch < 1 {
		return contracts.DecisionGrantV2{}, ErrSlot
	}
	sk, epoch := contracts.CommonV2SlotKey(key), slot.Epoch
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
		Nonce: p.nonce, SingleUse: true, SlotKey: &sk, SlotEpoch: &epoch,
	}
	if s.ConfirmationEventID != "" {
		c := contracts.CommonV1ConfirmationEventId(s.ConfirmationEventID)
		g.ConfirmationEventId = &c
	}
	canon, err := canonicalOf(g)
	if err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("%w: %v", ErrStep, err)
	}
	sig, err := i.keys.ring.SignWith(i.keys.signing, crypto.GrantV2SigningMessage(canon))
	if err != nil {
		return contracts.DecisionGrantV2{}, fmt.Errorf("grants: sign: %w", err)
	}
	g.Sig = contracts.CommonV1Sig{KeyId: i.keys.signing, Value: sig}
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

// VerifyV2 checks the signature of a decision-grant.v2 under the key it names, which must be active. A body whose schema_version is not major 2, or whose signature is not over the v2 label,
// is ErrSignature.
func (k *Keys) VerifyV2(g contracts.DecisionGrantV2) error {
	if !strings.HasPrefix(g.SchemaVersion, "2.") {
		return ErrSignature
	}
	canon, err := canonicalOf(g)
	if err != nil || !k.VerifyBytes(g.Sig, crypto.GrantV2SigningMessage(canon)) {
		return ErrSignature
	}
	return nil
}
