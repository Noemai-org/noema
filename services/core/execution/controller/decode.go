package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// DecodeGrant reads a stored grant document (the signed members, without `sig`) and its stored signature into a SignedGrant (E1; A987).
//
// A grant of schema major 3 (A2130: major 2 signed in the digest form) is read the same way through decision-grant.v3. A grant of schema major 2 is read through the generated decision-grant.v2 type, so every member of the contract loads, a member it does not define is refused, and the value types the
// contract states are checked. A grant of major 1 keeps the strict read of the members Execution has always known, and a member that exists only in major 2 is refused on it. The signature
// covers every member, so the Grant it returns marshals to the same members it was read from.
func DecodeGrant(raw []byte, keyID, sig string) (SignedGrant, error) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return SignedGrant{}, fmt.Errorf("%sdecode grant: %w", errPrefix, err)
	}
	var g Grant
	var err error
	switch major, _, _ := strings.Cut(head.SchemaVersion, "."); major {
	case "2":
		g, err = decodeV2(raw, keyID, sig)
	case "3":
		if _, ok := sigverify.KindForVersion(sigverify.FamilyGrant, head.SchemaVersion); !ok {
			err = fmt.Errorf("schema_version %q is not a version of decision-grant.v3", head.SchemaVersion)
			break
		}
		g, err = decodeV3(raw, keyID, sig)
	default:
		g, err = decodeV1(raw)
	}
	if err != nil {
		return SignedGrant{}, fmt.Errorf("%sdecode grant: %w", errPrefix, err)
	}
	return SignedGrant{Grant: g, Sig: Sig{KeyID: keyID, Value: sig}}, nil
}

func decodeV1(raw []byte) (Grant, error) {
	var g Grant
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return Grant{}, err
	}
	if g.ActorKind != nil || g.DelegationRef != nil || g.Assurance != nil || g.ApprovalPacketHash != nil {
		return Grant{}, fmt.Errorf("a member of decision-grant.v2 on a grant of schema_version %q", g.SchemaVersion)
	}
	return g, nil
}

// decodeV2 reads the document through the generated type, which needs the `sig` member: the stored signature is put back in before the read.
func decodeV2(raw []byte, keyID, sig string) (Grant, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return Grant{}, err
	}
	signature, err := json.Marshal(contracts.CommonV1Sig{KeyId: keyID, Value: sig})
	if err != nil {
		return Grant{}, err
	}
	members["sig"] = signature
	whole, err := json.Marshal(members)
	if err != nil {
		return Grant{}, err
	}
	var d contracts.DecisionGrantV2
	if err := json.Unmarshal(whole, &d); err != nil {
		return Grant{}, err
	}
	g := Grant{SchemaVersion: d.SchemaVersion, GrantID: string(d.GrantId), DecisionID: string(d.DecisionId), PrincipalID: string(d.PrincipalId), IntentHash: string(d.IntentHash),
		CapabilityID: string(d.CapabilityId), TargetRef: string(d.TargetRef), ParamsHash: string(d.ParamsHash), EvidenceSetHash: string(d.EvidenceSetHash), PlanHash: string(d.PlanHash),
		PlanStep: d.PlanStep, PolicyVersion: d.PolicyVersion, PackVersion: d.PackVersion, NotBefore: string(d.NotBefore), ExpiresAt: string(d.ExpiresAt), Nonce: d.Nonce, SingleUse: d.SingleUse,
		TenantID: string(d.TenantId), CorrelationID: string(d.CorrelationId), ConfirmationEventID: d.ConfirmationEventId, ActorKind: d.ActorKind, DelegationRef: d.DelegationRef,
		Assurance: d.Assurance, ApprovalPacketHash: d.ApprovalPacketHash}
	for _, tv := range d.TargetVersions {
		g.TargetVersions = append(g.TargetVersions, TargetVersion{ResourceRef: string(tv.ResourceRef), Source: string(tv.Source), VersionToken: tv.VersionToken})
	}
	if d.SlotKey != nil {
		g.SlotKey = string(*d.SlotKey)
	}
	if d.SlotEpoch != nil {
		g.SlotEpoch = *d.SlotEpoch
	}
	return g, nil
}

// decodeV3 reads a decision-grant.v3 (A2130: decision-grant.v2 signed in the fixed-size digest form) through the generated type. The members are v2's, so the Grant it returns is v2's with major 3 in
// its schema_version, and it marshals to the members it was read from, which is what the signature covers.
func decodeV3(raw []byte, keyID, sig string) (Grant, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return Grant{}, err
	}
	signature, err := json.Marshal(contracts.CommonV3Sig{KeyId: keyID, Value: sig})
	if err != nil {
		return Grant{}, err
	}
	members["sig"] = signature
	whole, err := json.Marshal(members)
	if err != nil {
		return Grant{}, err
	}
	var d contracts.DecisionGrantV3
	if err := json.Unmarshal(whole, &d); err != nil {
		return Grant{}, err
	}
	g := Grant{SchemaVersion: d.SchemaVersion, GrantID: string(d.GrantId), DecisionID: string(d.DecisionId), PrincipalID: string(d.PrincipalId), IntentHash: string(d.IntentHash),
		CapabilityID: string(d.CapabilityId), TargetRef: string(d.TargetRef), ParamsHash: string(d.ParamsHash), EvidenceSetHash: string(d.EvidenceSetHash), PlanHash: string(d.PlanHash),
		PlanStep: d.PlanStep, PolicyVersion: d.PolicyVersion, PackVersion: d.PackVersion, NotBefore: string(d.NotBefore), ExpiresAt: string(d.ExpiresAt), Nonce: d.Nonce, SingleUse: d.SingleUse,
		TenantID: string(d.TenantId), CorrelationID: string(d.CorrelationId)}
	if d.ConfirmationEventId != nil {
		c := contracts.CommonV1ConfirmationEventId(*d.ConfirmationEventId)
		g.ConfirmationEventID = &c
	}
	if d.ActorKind != nil {
		k := contracts.EnumsV2ActorKind(*d.ActorKind)
		g.ActorKind = &k
	}
	if d.DelegationRef != nil {
		g.DelegationRef = d.DelegationRef
	}
	if d.Assurance != nil {
		a := contracts.EnumsV2Assurance(*d.Assurance)
		g.Assurance = &a
	}
	if d.ApprovalPacketHash != nil {
		h := contracts.CommonV1Hash(*d.ApprovalPacketHash)
		g.ApprovalPacketHash = &h
	}
	for _, tv := range d.TargetVersions {
		g.TargetVersions = append(g.TargetVersions, TargetVersion{ResourceRef: string(tv.ResourceRef), Source: string(tv.Source), VersionToken: tv.VersionToken})
	}
	if d.SlotKey != nil {
		g.SlotKey = string(*d.SlotKey)
	}
	if d.SlotEpoch != nil {
		g.SlotEpoch = *d.SlotEpoch
	}
	return g, nil
}

// carriesV2Members reports whether a grant of this schema_version may carry the members decision-grant.v2 added (the slot): major 2, and major 3, which is major 2 in the digest form (A2130).
func carriesV2Members(schemaVersion string) bool {
	return strings.HasPrefix(schemaVersion, "2.") || strings.HasPrefix(schemaVersion, "3.")
}
