package candidaterank

import "time"

// Quantity is an amount in minor units with its currency. Stub for the red head of PLT-10: the tests in comparators_test.go fail until the green commit.
type Quantity struct {
	Minor    int64
	Currency string
}

// Window is a closed interval of instants.
type Window struct{ From, To time.Time }

// QuantityTolerance is the quantity comparator. Stub.
func QuantityTolerance(wanted *Quantity, candidate Quantity, toleranceBP int64) int64 { return -1 }

// TimeWindow is the time-window comparator. Stub.
func TimeWindow(w *Window, at time.Time, toleranceSeconds int64) int64 { return -1 }

// BooleanMatch is the boolean comparator. Stub.
func BooleanMatch(wanted, candidate *bool) int64 { return -1 }

// EnumEquality is the enum-equality comparator. Stub.
func EnumEquality(wanted, candidate *string) int64 { return -1 }
