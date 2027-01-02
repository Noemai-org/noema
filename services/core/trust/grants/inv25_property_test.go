package grants_test

// TST-03 (REQ-TST-002, PERD 45.2): INV-25 (the grant half) as a property. Over any outcome a decision can have, and with or without a confirmation event named on the step, a grant is
// issued exactly when the decision is an ALLOW. A CONFIRM never issues a grant by itself, and naming a confirmation on the step does not turn a non-ALLOW into one.
// The binding-hash half (an approval whose hash must equal the confirmation request's) lives in the approvals route (TRU-23, noema#1629). Data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func TestINV25AGrantIsIssuedExactlyForAnAllowWhateverTheStepNames(t *testing.T) {
	i := issuer(t, keys(t))
	outcomes := []decide.Outcome{decide.Allow, decide.Confirm, decide.Reject, decide.Wait, decide.Clarify, decide.Escalate}
	rapid.Check(t, func(rt *rapid.T) {
		o := rapid.SampledFrom(outcomes).Draw(rt, "outcome")
		s := step()
		if rapid.Bool().Draw(rt, "names a confirmation") {
			s.ConfirmationEventID = "cfe_" + rapid.StringMatching(`[A-Za-z0-9]{4,12}`).Draw(rt, "confirmation")
		}
		g, err := i.Issue(context.Background(), decision(t, o), s)
		if o == decide.Allow {
			if err != nil || g.GrantId == "" {
				rt.Fatalf("an ALLOW issued no grant: %v", err)
			}
			return
		}
		if !errors.Is(err, grants.ErrNotAllow) || g.GrantId != "" {
			rt.Fatalf("%s issued a grant: %v %+v", o, err, g)
		}
	})
}
