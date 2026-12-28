package trustpack

// GW1 (A1320; REQ-CAP-006, REQ-TRU-014; INV-31, INV-32, INV-34): which capabilities of the pack are governed writes. The view the pack's readers use carries no governed_write member (packdoc.DecodeGoverned),
// so this is how a caller learns that a capability is one: it then owes the write an effect slot, finality and a connector tier, and never treats it as a plain write. The declaration itself is
// DescriptorsV3, read again from the verified bytes.

import "sort"

// GovernedCapabilities lists the capability ids the pack declares as governed writes, sorted; nil for a nil or zero Pack.
func (p *Pack) GovernedCapabilities() []string {
	if !p.usable() {
		return nil
	}
	out := make([]string, 0, len(p.governed))
	for id := range p.governed {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// IsGovernedWrite says whether the pack declares the capability as a governed write.
func (p *Pack) IsGovernedWrite(capability string) bool {
	if !p.usable() {
		return false
	}
	_, ok := p.governed[capability]
	return ok
}
