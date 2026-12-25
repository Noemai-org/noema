package tripwire

// The sweep (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-03, INV-07; A835, A1002): it acts on the rules that fired, one firing at a time, and keeps what is still owed. A firing is owed two acts, in this
// order: the engage, then the record of it. Each act is done once: a firing whose engage failed is engaged later, also after its window; a firing whose record failed is recorded later and is not
// engaged again, so that a retry never undoes an operator's clear.

import (
	"context"
	"errors"
	"fmt"
)

// owed is a firing with an act still to do.
type owed struct {
	firing  Firing
	engaged bool // the scope was engaged; only the record is owed
	already bool // what the scope was before this firing engaged it
}

// Sweep takes the rules that fire now and does every act owed, theirs and those of earlier sweeps, in order. Every failure is returned, joined, and what failed stays owed; one rule's failure does
// not stop another's. Two sweeps never run at the same time.
func (o *Observer) Sweep(ctx context.Context, e Engager, r Recorder) error {
	o.sweeping.Lock()
	defer o.sweeping.Unlock()
	o.takeFirings()
	var errs []error
	keep := o.owed[:0]
	for _, w := range o.owed {
		if err := w.act(ctx, e, r); err != nil {
			errs = append(errs, err)
			keep = append(keep, w)
		}
	}
	o.owed = keep
	return errors.Join(errs...)
}

// takeFirings moves the rules that fire now to the owed list and remembers the events they fired on. A rule whose engage is still owed is not added twice.
func (o *Observer) takeFirings() {
	o.mu.Lock()
	defer o.mu.Unlock()
	firings, newest := o.firingsLocked()
	for _, f := range firings {
		o.fired[f.RuleID] = newest[f.RuleID]
		if !o.engageOwed(f.RuleID) {
			o.owed = append(o.owed, owed{firing: f})
		}
	}
}

func (o *Observer) engageOwed(ruleID string) bool {
	for _, w := range o.owed {
		if w.firing.RuleID == ruleID && !w.engaged {
			return true
		}
	}
	return false
}

func (w *owed) act(ctx context.Context, e Engager, r Recorder) error {
	if !w.engaged {
		previous, err := e.Engage(ctx, w.firing.TenantID, w.firing.Scope)
		if err != nil {
			return fmt.Errorf("tripwire: rule %s: the scope could not be engaged: %w", w.firing.RuleID, err)
		}
		w.engaged, w.already = true, previous
	}
	if err := r.Incident(ctx, w.firing, w.already); err != nil {
		return fmt.Errorf("tripwire: rule %s: the incident could not be recorded: %w", w.firing.RuleID, err)
	}
	return nil
}
