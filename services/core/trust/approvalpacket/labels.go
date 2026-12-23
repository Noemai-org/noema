package approvalpacket

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrLabels is a pack labels file that cannot be read as the packet's texts.
var ErrLabels = errors.New("approvalpacket: the pack's packet labels are not usable")

// GovernedTexts are the texts the pack gives the packet of one governed capability (A1336): what follows an approval, what follows a decline or an expiry, the label of the line that derives the
// value, and the reason code the packet shows as why the action may be approved. Every text is the pack's; the core holds none.
type GovernedTexts struct {
	OnApprove           string `json:"on_approve"`
	OnDecline           string `json:"on_decline"`
	DerivationLabel     string `json:"derivation_label"`
	ReasonCode          string `json:"reason_code"`
	ApproverRequirement string `json:"approver_requirement"`
}

// Labels is the part of the pack's packet labels file that the packet builder reads: the texts of each governed capability, by capability ID. The rest of the file (the labels of the codes the
// approver's view shows) is read by the route that serves the view.
type Labels struct {
	governed map[string]GovernedTexts
}

// ParseLabels reads the verified bytes of the pack's packet labels file. A file that has no governed capability, repeats a member, has an unknown member in a capability's texts or leaves any text
// empty is refused: a packet is never built from a text the pack did not give.
func ParseLabels(raw []byte) (Labels, error) {
	var doc struct {
		Governed map[string]json.RawMessage `json:"governed"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Governed) == 0 {
		return Labels{}, fmt.Errorf("%w: governed", ErrLabels)
	}
	out := make(map[string]GovernedTexts, len(doc.Governed))
	for id, body := range doc.Governed {
		var t GovernedTexts
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&t); err != nil || t.OnApprove == "" || t.OnDecline == "" || t.DerivationLabel == "" || t.ReasonCode == "" || t.ApproverRequirement == "" {
			return Labels{}, fmt.Errorf("%w: governed texts", ErrLabels)
		}
		out[id] = t
	}
	return Labels{governed: out}, nil
}

// Governed is the texts of a governed capability; false for one the pack gives none.
func (l Labels) Governed(capabilityID string) (GovernedTexts, bool) {
	t, ok := l.governed[capabilityID]
	return t, ok
}
