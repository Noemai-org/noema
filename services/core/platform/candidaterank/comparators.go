package candidaterank

import (
	"math/big"
	"time"
)

// The comparators a pack's ranking features are made of (PLT-10, N6 and N12 to N14; REQ-UND-001; INV-14, INV-21). A comparator knows a kind of value, never a vertical's field: which attribute of a candidate
// feeds which comparator, with what weight and tolerance, is the pack's data. Each returns a feature in basis points, 0 to UnitBP, in exact integer arithmetic. The Python ranker (UND-19) runs the same
// shared vectors (contracts/fixtures/comparator_vectors.json) and must give the same numbers. Name match is not here: it is the matcher's.

// Quantity is an amount in minor units with its currency.
type Quantity struct {
	Minor    int64
	Currency string
}

// Window is a closed interval of instants: both ends are inside it.
type Window struct{ From, To time.Time }

// QuantityTolerance is UnitBP at the wanted quantity, falling in a straight line to 0 at the tolerance (a share of the wanted quantity, in basis points), floored; 0 when nothing was wanted, when no
// currency was named, or when the currencies differ.
func QuantityTolerance(wanted *Quantity, candidate Quantity, toleranceBP int64) int64 {
	if wanted == nil || wanted.Currency == "" || wanted.Currency != candidate.Currency {
		return 0
	}
	w := big.NewInt(wanted.Minor)
	distance := new(big.Int).Sub(big.NewInt(candidate.Minor), w)
	distance.Abs(distance)
	// distance / (tolerance/UnitBP x wanted), scaled by UnitBP on both sides: no division is made before the last.
	scaledDistance := new(big.Int).Mul(distance, big.NewInt(UnitBP))
	scaledTolerance := new(big.Int).Mul(big.NewInt(toleranceBP), w)
	return ramp(scaledDistance, scaledTolerance)
}

// TimeWindow is UnitBP inside the window (both ends included), ramping to 0 at the tolerance outside it, in whole microseconds; 0 when no window was wanted.
func TimeWindow(w *Window, at time.Time, toleranceSeconds int64) int64 {
	if w == nil {
		return 0
	}
	if !at.Before(w.From) && !at.After(w.To) {
		return UnitBP
	}
	gap := w.From.Sub(at)
	if at.After(w.To) {
		gap = at.Sub(w.To)
	}
	micros := big.NewInt(int64(gap / time.Microsecond))
	tolerance := new(big.Int).Mul(big.NewInt(toleranceSeconds), big.NewInt(int64(time.Second/time.Microsecond)))
	return ramp(micros, tolerance)
}

// BooleanMatch is UnitBP when the candidate's value is the wanted one. With nothing wanted it is UnitBP when the candidate's value is true. A candidate whose value is unknown (nil) scores 0.
func BooleanMatch(wanted, candidate *bool) int64 {
	if candidate == nil {
		return 0
	}
	if wanted == nil {
		if *candidate {
			return UnitBP
		}
		return 0
	}
	if *wanted == *candidate {
		return UnitBP
	}
	return 0
}

// EnumEquality is UnitBP when a value was wanted and the candidate has exactly it (case matters); 0 for nothing wanted, an empty wanted value, an unknown candidate or any other value.
func EnumEquality(wanted, candidate *string) int64 {
	if wanted == nil || *wanted == "" || candidate == nil {
		return 0
	}
	if *wanted == *candidate {
		return UnitBP
	}
	return 0
}
