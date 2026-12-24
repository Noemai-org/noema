package main

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// confirmedPackets is the packet terms of each write that is not governed and that a CONFIRM rule of the pack asks a person about (TRU-07; A1597, A1967; REQ-TRU-009, REQ-TRU-015; INV-14, INV-25):
// the packet shows the exact action, so the person's ACCEPT can be stored and is bound to what was shown. Every word is the pack's: the texts, the reason code and the connector tier from the
// `confirmed` entry of its packet labels, the summary from the capability's descriptor. A capability with a rule and no entry has no packet, and the database then refuses its ACCEPT (migration 0071):
// nothing is accepted for an action nobody was shown.
//
// An entry the pack may not give is an error, so the pack is not used: one for a capability no CONFIRM rule names or no descriptor declares, one for a governed write (its texts are the `governed`
// ones), and one for a write with a financial consequence, whose packet would show no amount (A1598).
func confirmedPackets(p *trustpack.Pack, requirements map[string]string) (map[string]*intake.PacketTerms, error) {
	raw := p.PacketLabels()
	descriptors, ok := p.DescriptorsV3()
	if len(raw) == 0 || !ok {
		return nil, nil
	}
	labels, err := approvalpacket.ParseLabels(raw)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the pack's packet labels: %w", err)
	}
	texts := labels.Confirmed()
	out := make(map[string]*intake.PacketTerms, len(texts))
	for _, d := range descriptors {
		id := string(d.CapabilityId)
		t, found := texts[id]
		if !found {
			continue
		}
		switch _, asked := requirements[id]; {
		case !asked:
			return nil, fmt.Errorf("cmd/core: the pack gives confirmation texts for %s, which no confirmation rule names", id)
		case d.GovernedWrite != nil:
			return nil, fmt.Errorf("cmd/core: the pack gives confirmation texts for %s, which is a governed write", id)
		case d.ConsequenceProfile == nil || d.ConsequenceProfile.Financial != contracts.EnumsV1ConsequenceLevelNONE:
			return nil, fmt.Errorf("cmd/core: the pack gives confirmation texts with no amount for %s, which has a financial consequence", id)
		}
		out[id] = &intake.PacketTerms{Summary: d.BusinessMeaning, ReasonCode: t.ReasonCode, SlotStatus: "RESERVED", ConnectorTier: t.ConnectorTier, OnApprove: t.OnApprove, OnDecline: t.OnDecline, NonMonetary: true}
	}
	if len(out) != len(texts) {
		return nil, fmt.Errorf("cmd/core: the pack gives confirmation texts for a capability it does not declare")
	}
	return out, nil
}
