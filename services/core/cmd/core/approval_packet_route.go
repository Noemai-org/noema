package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
)

// approval_packet_route.go: GET /v1/confirmations/{confirmation_request_id}/packet (CON-12 slice 4; A900; REQ-TRU-015, REQ-UI-001, REQ-SEC-003; INV-12, INV-25; AGENT-13). The approver
// reads the approval-packet-view.v2 of one stored packet. The tenant and the approver come from the verified session only, and the approver role is required. The stored text is hashed
// again before anything is shown (the approver is never shown a packet that is not the one that was hashed), it must be approval-packet.v1 for this tenant and this request, every
// code is shown with the pack's own label, and every text member must already be masked: a code with no label, an unmasked text or a packet that fails any check answers
// INTERNAL_SAFETY_BLOCK with nothing of the packet in it (fail closed). The route reads and writes nothing else.

// The kinds of code the pack labels.
const (
	labelCapability    = "capability"
	labelReason        = "reason"
	labelSlotStatus    = "slot_status"
	labelConnectorTier = "connector_tier"
	labelRiskSignal    = "risk_signal"
	labelActorKind     = "actor_kind"
)

// labelMaxChars is the contract's maxLength of a label (approval-packet-view.v2.json), counted in characters. A longer label is refused, never cut (A955).
const labelMaxChars = 80

// approvalPacketRow is the stored packet: the exact text that was hashed and the hash it was stored with (0053).
type approvalPacketRow struct{ Hash, JSON string }

// ApprovalPacketRows reads the stored packet of one request for one tenant. A packet that is not there is (zero, false, nil); it needs a context deadline.
type ApprovalPacketRows interface {
	Packet(ctx context.Context, tenant, confirmationRequestID string) (approvalPacketRow, bool, error)
}

// PacketLabels gives the pack's plain-language label of a code of one kind. A code with no label is (zero, false): it is never made up.
type PacketLabels interface {
	Label(kind, code string) (string, bool)
}

type approvalPacketRouteConfig struct {
	Packets ApprovalPacketRows
	Labels  PacketLabels
	Timeout time.Duration
}

var errPacketNotServable = errors.New("cmd/core: the stored packet cannot be served")

var rolesApprovers = []session.Role{session.RoleApprover}

func approvalPacketRoute(c approvalPacketRouteConfig) edge.Route {
	return edge.Route{Pattern: "GET /v1/confirmations/{confirmation_request_id}/packet", Roles: rolesApprovers, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		corr := session.CorrelationFromContext(r.Context())
		p, ok := session.FromContext(r.Context())
		if !ok || p.Role != session.RoleApprover {
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
			return
		}
		id := r.PathValue("confirmation_request_id")
		if !confirmationRequestPath.MatchString(id) {
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
			return
		}
		if absent(c.Packets) || absent(c.Labels) || c.Timeout <= 0 {
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), c.Timeout)
		defer cancel()
		row, found, err := c.Packets.Packet(ctx, p.Tenant, id)
		if err != nil {
			publicError(w, http.StatusServiceUnavailable, contracts.ErrorsV3ErrorCodeDEPENDENCYUNAVAILABLE, "The service is not available now.", corr)
			return
		}
		if !found {
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
			return
		}
		body, err := packetView(row, p.Tenant, id, c.Labels)
		switch {
		case errors.Is(err, errPacketOfAnotherTenant):
			publicError(w, http.StatusNotFound, contracts.ErrorsV3ErrorCodeNOTFOUNDORNOTAUTHORIZED, "Not found.", corr)
		case err != nil:
			publicError(w, http.StatusInternalServerError, contracts.ErrorsV3ErrorCodeINTERNALSAFETYBLOCK, "The request cannot be served.", corr)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
		}
	})}
}

var errPacketOfAnotherTenant = errors.New("cmd/core: the stored packet is another tenant's")

// storedPacket is the part of a stored packet the view projects. Versions 2, 3 and 4 name these members alike; approvalpacket.Verify has already read the text under its own major's strict shape,
// so this read only picks the members out. The value is a pointer: a version 3 or 4 packet that moves no money has none.
type storedPacket struct {
	TenantId              contracts.CommonV2TenantId              `json:"tenant_id"`
	ConfirmationRequestId contracts.CommonV2ConfirmationRequestId `json:"confirmation_request_id"`
	DecisionId            contracts.CommonV2DecisionId            `json:"decision_id"`
	ExpiresAt             contracts.CommonV2Timestamp             `json:"expires_at"`
	Action                struct {
		CapabilityId contracts.CommonV2PackId `json:"capability_id"`
		Summary      string                   `json:"summary"`
		Target       string                   `json:"target"`
	} `json:"action"`
	Value *struct {
		Total      contracts.MoneyV2Money `json:"total"`
		Derivation []struct {
			Label string                 `json:"label"`
			Op    string                 `json:"op"`
			Part  contracts.MoneyV2Money `json:"part"`
		} `json:"derivation"`
	} `json:"value"`
	Eligibility struct {
		ReasonCode string `json:"reason_code"`
	} `json:"eligibility"`
	Safety struct {
		SlotStatus    string   `json:"slot_status"`
		ConnectorTier string   `json:"connector_tier"`
		RiskSignals   []string `json:"risk_signals"`
		Delegation    *struct {
			ActorKind    contracts.EnumsV3ActorKind      `json:"actor_kind"`
			DelegationId *contracts.CommonV2DelegationId `json:"delegation_id"`
		} `json:"delegation"`
	} `json:"safety"`
	NextStep struct {
		OnApprove string `json:"on_approve"`
		OnDecline string `json:"on_decline"`
	} `json:"next_step"`
}

// packetView checks the stored packet and projects it. The stored text is read under its own major (2, 3 or 4) by approvalpacket.Verify, which refuses an unknown major, a text that is not the
// one the stored hash names, a text that is not in canonical form and another tenant's packet; nothing of the packet is returned unless every check passes. A packet with no value has no
// word in approval-packet-view.v2 (its value is required), so it is refused, never shown with an invented total.
func packetView(row approvalPacketRow, tenant, requestID string, labels PacketLabels) ([]byte, error) {
	if _, err := approvalpacket.Verify(row.JSON, row.Hash, tenant); err != nil {
		if errors.Is(err, approvalpacket.ErrPacketTenant) {
			return nil, errPacketOfAnotherTenant
		}
		return nil, errPacketNotServable
	}
	var pkt storedPacket
	if err := json.Unmarshal([]byte(row.JSON), &pkt); err != nil || pkt.Value == nil {
		return nil, errPacketNotServable
	}
	if string(pkt.ConfirmationRequestId) != requestID {
		return nil, errPacketNotServable
	}
	label := func(kind, code string) (string, error) {
		l, ok := labels.Label(kind, code)
		if !ok || l == "" || utf8.RuneCountInString(l) > labelMaxChars || payloadguard.Mask(l) != l {
			return "", errPacketNotServable
		}
		return l, nil
	}
	view := contracts.ApprovalPacketViewV2{SchemaVersion: "2.0", ConfirmationRequestId: pkt.ConfirmationRequestId, DecisionId: pkt.DecisionId, PacketHash: contracts.CommonV2Hash(row.Hash),
		ExpiresAt: pkt.ExpiresAt, NextStep: contracts.ApprovalPacketViewV2NextStep{OnApprove: pkt.NextStep.OnApprove, OnDecline: pkt.NextStep.OnDecline}}
	var err error
	if view.Action.Capability.Label, err = label(labelCapability, string(pkt.Action.CapabilityId)); err != nil {
		return nil, err
	}
	view.Action.Capability.Code = pkt.Action.CapabilityId
	view.Action.Summary, view.Action.Target = pkt.Action.Summary, pkt.Action.Target
	view.Value.Total = pkt.Value.Total
	for _, d := range pkt.Value.Derivation {
		view.Value.Derivation = append(view.Value.Derivation, contracts.ApprovalPacketViewV2ValueDerivationItem{Label: d.Label, Op: contracts.ApprovalPacketViewV2ValueDerivationItemOp(d.Op), Part: d.Part})
	}
	if view.Eligibility.Reason.Label, err = label(labelReason, pkt.Eligibility.ReasonCode); err != nil {
		return nil, err
	}
	view.Eligibility.Reason.Code = pkt.Eligibility.ReasonCode
	if view.Safety.SlotStatus.Label, err = label(labelSlotStatus, pkt.Safety.SlotStatus); err != nil {
		return nil, err
	}
	view.Safety.SlotStatus.Code = pkt.Safety.SlotStatus
	if view.Safety.ConnectorTier.Label, err = label(labelConnectorTier, pkt.Safety.ConnectorTier); err != nil {
		return nil, err
	}
	view.Safety.ConnectorTier.Code = contracts.ApprovalPacketViewV2SafetyConnectorTierCode(pkt.Safety.ConnectorTier)
	view.Safety.RiskSignals = []contracts.ApprovalPacketViewV2SafetyRiskSignalsItem{}
	for _, s := range pkt.Safety.RiskSignals {
		l, err := label(labelRiskSignal, s)
		if err != nil {
			return nil, err
		}
		view.Safety.RiskSignals = append(view.Safety.RiskSignals, contracts.ApprovalPacketViewV2SafetyRiskSignalsItem{Code: s, Label: l})
	}
	if d := pkt.Safety.Delegation; d != nil {
		l, err := label(labelActorKind, string(d.ActorKind))
		if err != nil {
			return nil, err
		}
		view.Safety.Delegation = &contracts.ApprovalPacketViewV2SafetyDelegation{ActorKind: contracts.ApprovalPacketViewV2SafetyDelegationActorKind{Code: d.ActorKind, Label: l}, DelegationId: d.DelegationId}
	}
	for _, text := range viewTexts(view) {
		if payloadguard.Mask(text) != text {
			return nil, errPacketNotServable
		}
	}
	out, err := json.Marshal(view)
	if err != nil {
		return nil, errPacketNotServable
	}
	return append(out, '\n'), nil
}

// viewTexts are the text members of the view that people read: each must hold no run of more than four digits (AGENT-13). Codes, identifiers and hashes are not text.
func viewTexts(v contracts.ApprovalPacketViewV2) []string {
	out := []string{v.Action.Summary, v.Action.Target, v.NextStep.OnApprove, v.NextStep.OnDecline}
	for _, d := range v.Value.Derivation {
		out = append(out, d.Label)
	}
	return out
}
