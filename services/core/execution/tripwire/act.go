package tripwire

// Acting on a firing (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-03, INV-07; A835, A866, A1002, interim): the tripwire engages the scope of each rule that fired, as the execution power, and records an
// event. It engages and never clears (only an operator does), and it engages before it records: a brake that could not be written down stays engaged.

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// Engager engages one scope of the named tenant, which must be the tenant of the execution login it holds, and says whether the scope was already engaged. It has no way to clear.
type Engager interface {
	Engage(ctx context.Context, tenantID string, scope brake.Scope) (previous bool, err error)
}

// Recorder appends TRIPWIRE_FIRED, written by core-execution (A1002, A1768), naming the rule and the scope. alreadyEngaged is what the scope was before; the event has no member for it.
type Recorder interface {
	Incident(ctx context.Context, f Firing, alreadyEngaged bool) error
}

// Act does both acts once for a list of firings and keeps nothing; the observer's Sweep is the one that remembers what is still owed. It engages the scope of every firing, in order, and records each that was engaged. An engage that fails is not recorded as an incident and does not stop the others from
// being engaged; a record that fails does not undo an engage. Every failure is returned, joined.
func Act(ctx context.Context, e Engager, r Recorder, firings []Firing) error {
	var errs []error
	for _, f := range firings {
		previous, err := e.Engage(ctx, f.TenantID, f.Scope)
		if err != nil {
			errs = append(errs, fmt.Errorf("tripwire: rule %s: the scope could not be engaged: %w", f.RuleID, err))
			continue
		}
		if err := r.Incident(ctx, f, previous); err != nil {
			errs = append(errs, fmt.Errorf("tripwire: rule %s: the incident could not be recorded: %w", f.RuleID, err))
		}
	}
	return errors.Join(errs...)
}
