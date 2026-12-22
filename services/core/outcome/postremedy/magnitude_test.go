package postremedy

import "testing"

// REQ-VER-007, A1114: an incident's magnitude is an integer of 1 to 2^53-1 (IncidentOpenedPayload); the check is compared as text and holds at both ends.
func TestMagnitudeInRangeHoldsAtBothEnds(t *testing.T) {
	for m, want := range map[int64]bool{-1: false, 0: false, 1: true, 2: true, 999: true, 1000000000000000: true, 9007199254740990: true, 9007199254740991: true, 9007199254740992: false,
		9007199254740999: false, 9223372036854775807: false} {
		if got := magnitudeInRange(m); got != want {
			t.Errorf("magnitudeInRange(%d) = %v, want %v", m, got, want)
		}
	}
}
