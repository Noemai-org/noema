package approvalpacket

import (
	"unicode"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// The shared digit guard (tools/contracts/digit_run.py) has two rules: five digits of any script across separators (payloadguard's own definition) and ten digits or more joined by
// separators or ASCII commas (A317 to A328, interim). A version 4 packet holds both at its free-text members (A2224(b)); a breach is ErrDigitRun.

// sharedDigitRun reports whether s breaks either rule of the shared digit guard that version 4 packets hold at their free-text members: a run of more than four digits (the one definition
// payloadguard.Mask uses) or ten digits or more joined by separators or ASCII commas.
func sharedDigitRun(s string) bool {
	if payloadguard.Mask(s) != s {
		return true
	}
	digits := 0
	for _, r := range s {
		switch {
		case unicode.IsDigit(r):
			digits++
			if digits >= 10 {
				return true
			}
		case r == ',' || isJoin(r):
		default:
			digits = 0
		}
	}
	return false
}

// isJoin is the separator set of the shared digit guard (digit_run.SEPARATOR_CATEGORIES and SEPARATOR_CODE_POINTS), the set payloadguard joins digits by.
func isJoin(r rune) bool {
	if unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp, unicode.Cf, unicode.Mn, unicode.Mc, unicode.Me, unicode.Pd, unicode.Ps, unicode.Pe) {
		return true
	}
	switch r {
	case 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x1C, 0x1D, 0x1E, 0x1F, 0x85, 0x2E, 0x2D, 0x2F, 0x5F, 0x3A, 0x2212, 0xB7, 0x30FB, 0xFF0E, 0xFF0F, 0xFF1A, 0xFF3F:
		return true
	}
	return false
}

// v4Text refuses a version 4 packet whose free-text member breaks the shared digit guard.
func v4Text(p contracts.ApprovalPacketV4) error {
	texts := []string{p.Action.Summary, p.Action.Target, p.NextStep.OnApprove, p.NextStep.OnDecline}
	if p.Value != nil {
		for _, d := range p.Value.Derivation {
			texts = append(texts, d.Label)
		}
	}
	for _, s := range texts {
		if sharedDigitRun(s) {
			return ErrDigitRun
		}
	}
	return nil
}
