package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// DecodeGrant reads a stored grant document (the signed members, without `sig`) and its stored signature into a SignedGrant (E1; A987).
//
// A grant of schema major 2 is read through the generated decision-grant.v2 type, so every member of the contract loads, a member it does not define is refused, and the value types the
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
	if major, _, _ := strings.Cut(head.SchemaVersion, "."); major == "2" {
		g, err = decodeV2(raw, keyID, sig)
	} else {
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
