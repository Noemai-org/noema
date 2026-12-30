package approvalpacket

import (
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// The shared digit guard (tools/contracts/digit_run.py) has two rules: five digits of any script across separators (payloadguard's own definition) and ten digits or more joined by
// separators or ASCII commas (A317 to A328, interim); payloadguard.SharedRun is the one Go copy of both. A version 4 packet holds both at its free-text members (A2224(b)); a breach is ErrDigitRun.

// v4Text refuses a version 4 packet whose free-text member breaks the shared digit guard.
func v4Text(p contracts.ApprovalPacketV4) error {
	texts := []string{p.Action.Summary, p.Action.Target, p.NextStep.OnApprove, p.NextStep.OnDecline}
	if p.Value != nil {
		for _, d := range p.Value.Derivation {
			texts = append(texts, d.Label)
		}
	}
	for _, s := range texts {
		if payloadguard.SharedRun(s) {
			return ErrDigitRun
		}
	}
	return nil
}
