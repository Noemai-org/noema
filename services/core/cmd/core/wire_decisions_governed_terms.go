package main

import (
	"fmt"
	"time"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// nonMonetaryWriteClass is the risk class a pack declares for a write that is not a monetary one (SoT 34.2; the registry reads the monetary prefix the same way).
const nonMonetaryWriteClass = "R2_non_monetary_write"

// governedTerms is the terms of the approval of each governed write the pack gives packet texts for (A1337; REQ-TRU-015, REQ-TRU-017; INV-14, INV-25, AGENT-16). Everything is the pack's: the texts,
// the reason code and the approver requirement from its packet labels file, the summary, the magnitude parameter and the connector tier floor from the capability's descriptor, and the approval's
// validity from its governed limits (never above the confirmation TTL ceiling, which the Recorder checks). A pack that pins no labels, or governs no write, gives none, and a capability that
// declares a governed write with no texts is an error: the pack is not whole.
//
// The connector tier shown is the descriptor's floor, the lowest tier the capability may run at: an approver is never told the connector is more autonomous than the pack requires (the safer reading,
// AGENT-20). The slot status is RESERVED: at the time of the request no request has been sent to the target.
func governedTerms(p *trustpack.Pack, ceiling time.Duration) (map[string]trustport.ConfirmationTerms, error) {
	raw := p.PacketLabels()
	descriptors, ok := p.DescriptorsV3()
	if len(raw) == 0 || !ok {
		return nil, nil
	}
	labels, err := approvalpacket.ParseLabels(raw)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the pack's packet labels: %w", err)
	}
	validity := time.Duration(0)
	for _, file := range p.LimitsFiles() {
		if g, err := finality.ParseLimits(file); err == nil {
			validity = time.Duration(g.Limits.ApprovalValiditySeconds) * time.Second
		}
	}
	if validity <= 0 {
		return nil, nil
	}
	if validity > ceiling {
		validity = ceiling
	}
	out := map[string]trustport.ConfirmationTerms{}
	for _, d := range descriptors {
		g := d.GovernedWrite
		if g == nil {
			continue
		}
		id := string(d.CapabilityId)
		t, found := labels.Governed(id)
		if !found {
			return nil, fmt.Errorf("cmd/core: the pack declares a governed write (%s) and gives its approval packet no texts", id)
		}
		param := ""
		if g.MagnitudeBound != nil {
			param = string(g.MagnitudeBound.Parameter)
		}
		// A1598: the packet has no amount only for a write whose pack-declared risk class is non-monetary and which declares no magnitude parameter. A capability that declares a magnitude, or a
		// class that is not that one, keeps the packet with an amount and the fail-closed rule of A1337.
		nonMonetary := d.RiskClass == nonMonetaryWriteClass && param == ""
		out[id] = trustport.ConfirmationTerms{Required: true, Requirement: t.ApproverRequirement, ExpiresIn: validity, Packet: &intake.PacketTerms{
			Summary: d.BusinessMeaning, ReasonCode: t.ReasonCode, SlotStatus: "RESERVED", ConnectorTier: string(g.MinConnectorTier),
			OnApprove: t.OnApprove, OnDecline: t.OnDecline, DerivationLabel: t.DerivationLabel, ExecutedParam: param, NonMonetary: nonMonetary}}
	}
	return out, nil
}
