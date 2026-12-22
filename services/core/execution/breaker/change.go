package breaker

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Change is one state change of a circuit as CIRCUIT_STATE_CHANGED records it (record-event 4.8, A1548): the states, the closed reason and the window's calls and failures at the moment
// of the change, taken before the change empties the window. It carries no target data.
type Change struct {
	From, To       State
	Reason         contracts.RecordEventV4CircuitChangeReason
	WindowCalls    int
	WindowFailures int
}

// ChangeNotify records one Change, under the same rule as Notify: an error undoes a change that would let calls through.
type ChangeNotify func(Change) error

// ChangeRecorder records one circuit's Change, under the same rule as Recorder.
type ChangeRecorder func(k Key, c Change) error

// NewReporting is New with a notification that carries the whole Change.
func NewReporting(clk clock.Clock, p Params, pol Policy, onChange ChangeNotify) (*Breaker, error) {
	if onChange == nil {
		return nil, errors.New(errPrefix + "a recorder of the changes is required")
	}
	return newBreaker(clk, p, pol, onChange)
}

// NewSetReporting is NewSet with a recorder that carries the whole Change.
func NewSetReporting(clk clock.Clock, limits map[string]Params, pol Policy, rec ChangeRecorder) (*Set, error) {
	if rec == nil {
		return nil, errors.New(errPrefix + "a recorder of CIRCUIT_STATE_CHANGED is required")
	}
	s, err := NewSet(clk, limits, pol, func(Key, State, State) error { return nil })
	if err != nil {
		return nil, err
	}
	s.report = rec
	return s, nil
}
