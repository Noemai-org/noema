package approvalpacket

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

// ConfirmedTexts are the texts the pack gives the packet of a write that is not governed and that a CONFIRM rule of the pack asks a person about (A1597, A1967): what follows an ACCEPT, what follows
// a decline or an expiry, the reason code the packet shows, and the tier of the connector that carries the write. Who must confirm is the rule's, so it is not repeated here.
type ConfirmedTexts struct {
	OnApprove     string `json:"on_approve"`
	OnDecline     string `json:"on_decline"`
	ReasonCode    string `json:"reason_code"`
	ConnectorTier string `json:"connector_tier"`
}

// Labels is the part of the pack's packet labels file that the packet builder reads: the texts of each governed capability and of each confirmed one, by capability ID. The rest of the file (the labels of the codes the
// approver's view shows) is read by the route that serves the view.
type Labels struct {
	governed  map[string]GovernedTexts
	confirmed map[string]ConfirmedTexts
}

// ParseLabels reads the verified bytes of the pack's packet labels file. A file that has no governed capability, repeats a member, has an unknown member in a capability's texts or leaves any text
// empty is refused: a packet is never built from a text the pack did not give. The `confirmed` texts are optional; an entry that is there obeys the same rules.
func ParseLabels(raw []byte) (Labels, error) {
	var doc struct {
		Governed  map[string]json.RawMessage `json:"governed"`
		Confirmed map[string]json.RawMessage `json:"confirmed"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Governed) == 0 {
		return Labels{}, fmt.Errorf("%w: governed", ErrLabels)
	}
	out := make(map[string]GovernedTexts, len(doc.Governed))
	for id, body := range doc.Governed {
		var t GovernedTexts
		if err := strict(body, &t); err != nil || t.OnApprove == "" || t.OnDecline == "" || t.DerivationLabel == "" || t.ReasonCode == "" || t.ApproverRequirement == "" {
			return Labels{}, fmt.Errorf("%w: governed texts", ErrLabels)
		}
		out[id] = t
	}
	confirmed := make(map[string]ConfirmedTexts, len(doc.Confirmed))
	for id, body := range doc.Confirmed {
		var t ConfirmedTexts
		if err := strict(body, &t); err != nil || t.OnApprove == "" || t.OnDecline == "" || t.ReasonCode == "" || t.ConnectorTier == "" {
			return Labels{}, fmt.Errorf("%w: confirmed texts", ErrLabels)
		}
		confirmed[id] = t
	}
	return Labels{governed: out, confirmed: confirmed}, nil
}

// strict decodes one entry and refuses a member it does not know.
func strict(body []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

// Governed is the texts of a governed capability; false for one the pack gives none.
func (l Labels) Governed(capabilityID string) (GovernedTexts, bool) {
	t, ok := l.governed[capabilityID]
	return t, ok
}

// Confirmed is the texts of each write a CONFIRM rule asks about and that is not governed, by capability ID; the map is the caller's. Empty when the pack gives none.
func (l Labels) Confirmed() map[string]ConfirmedTexts {
	return maps.Clone(l.confirmed)
}
