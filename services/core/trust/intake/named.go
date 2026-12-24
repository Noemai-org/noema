package intake

import (
	"context"
	"errors"
	"slices"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// named is T7 for an intent whose message names one resource by its written reference (AMB-01; US-07, EC-A13; REQ-TRU-003; INV-06, INV-12). The resource the person named is the only one meant: nothing is
// searched for, ranked or offered instead. One that is theirs, and that the intent resolved to, stands as their own choice does (A1969), and T8 and T9 ask about it as about any target. One that is
// not theirs is T8's to refuse, whatever else of the intent is open: a resource of somebody else and one that does not exist take the same reads and give the same decision and trace. done is false
// when the intent names none, or one that is theirs while another part is still open: that part is then asked about.
func (e *evaluation) named(ctx context.Context) (res decide.StepResult, done bool) {
	a := *e.intent
	if a.NamedRef == "" {
		return decide.StepResult{}, false
	}
	if a.TargetRef == a.NamedRef {
		a.View.MaterialFlags = slices.DeleteFunc(slices.Clone(a.View.MaterialFlags), func(f string) bool { return f == contradictsPriorTurn }) // the new name is the answer to the contradiction
		if _, ok := decide.Admit(a.View).Resolved(); !ok {
			return decide.StepResult{}, false
		}
		e.intent = &a
		return decide.Continue(), true
	}
	a.TargetRef = a.NamedRef
	owned, err := e.owns(ctx, a)
	if err != nil {
		return decide.FailStep(err), true
	}
	if owned {
		return decide.StepResult{}, false
	}
	a.View = decide.IntentView{Version: e.version} // the target is known, only not theirs: what else is open is not asked about it
	e.intent, e.notTheirs = &a, true
	return decide.Continue(), true
}

// owns asks whether the session's principal owns the target of the intent. A target that is not there is not owned.
func (e *evaluation) owns(ctx context.Context, a AdmittedIntent) (bool, error) {
	s := e.req.Session
	owned, err := e.svc.Ports.Ownership.OwnsTarget(ctx, s.TenantID, s.PrincipalID, a)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return owned, err
}
