package payloadguard

import "unicode"

// SharedRun reports whether s breaks either rule of the shared digit guard (tools/contracts/digit_run.py; A154, A194, A231, A317 to A328 interim; A2224(b)) that the v2 majors of the public
// contracts hold at their free-text members: a run of more than four digits of any script across separators (this package's own definition, the one Mask and the guard use), or ten digits or
// more joined by separators or ASCII commas. "NGN 20,000,000" and "ending 2144" pass; "1,234,567,890" and five digits across a space, a dash or a zero-width character do not. It is a test
// of a string; it masks nothing and has no exemption (a typed ID, a hash or a money string is the caller's own rule).
func SharedRun(s string) bool {
	if Mask(s) != s {
		return true
	}
	digits := 0
	for _, r := range s {
		switch {
		case unicode.IsDigit(r):
			if digits++; digits >= 10 {
				return true
			}
		case r == ',' || joinsDigits(r):
		default:
			digits = 0
		}
	}
	return false
}

// joinsDigits is the separator set of the shared guard (digit_run.SEPARATOR_CATEGORIES and SEPARATOR_CODE_POINTS).
func joinsDigits(r rune) bool {
	if unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp, unicode.Cf, unicode.Mn, unicode.Mc, unicode.Me, unicode.Pd, unicode.Ps, unicode.Pe) {
		return true
	}
	switch r {
	case 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x1C, 0x1D, 0x1E, 0x1F, 0x85, 0x2E, 0x2D, 0x2F, 0x5F, 0x3A, 0x2212, 0xB7, 0x30FB, 0xFF0E, 0xFF0F, 0xFF1A, 0xFF3F:
		return true
	}
	return false
}
