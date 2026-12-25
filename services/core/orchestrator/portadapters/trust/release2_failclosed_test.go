package trustport_test

// TRU-RELEASE-2 (REQ-TRU-017 (d), REQ-TRU-009; INV-17, INV-03; A1787, A1833; SYNTHETIC): the grant path with a standing source that is missing, cannot answer, panics or answers with a value that is not ACTIVE: an
// approved confirmation is never Given (so no grant rests on it), whatever the requirement.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type r2Failing struct{}

func (r2Failing) Standing(context.Context, string, string) (confirm.Standing, error) {
	return "", errors.New("the identity provider cannot answer")
}

type r2Panicking struct{}

func (r2Panicking) Standing(context.Context, string, string) (confirm.Standing, error) {
	panic("a source that panics")
}

type r2Value struct{ v confirm.Standing }

func (s r2Value) Standing(context.Context, string, string) (confirm.Standing, error) { return s.v, nil }

func TestNoStandingSourceThatCannotAnswerEverGivesAGrantGround(t *testing.T) { // REQ-TRU-017 (d), INV-17, INV-03
	var typedNil *cpStanding
	sources := []struct {
		name string
		src  confirm.StandingSource
	}{
		{"none composed", nil},
		{"a typed nil", typedNil},
		{"a source that fails", r2Failing{}},
		{"a source that panics", r2Panicking{}},
		{"an empty value", r2Value{""}},
		{"an unknown value", r2Value{"MAYBE"}},
		{"a revoked value", r2Value{confirm.StandingRevoked}},
	}
	for _, s := range sources {
		for _, requirement := range []string{"MAKER_CHECKER", "SELF"} {
			answer := cpAccept("prn_2", "approver")
			if requirement == "SELF" {
				answer = cpAccept("prn_1")
			}
			w := cpBuildStanding(t, requirement, &cpStore{req: cpAnswered(requirement, answer), found: true}, s.src)
			got, err := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
			if got.Status == intake.ConfirmationGiven || got.EventID != "" {
				t.Errorf("%s, %s: %+v %v: an approval was Given with no source able to show the authority in force", s.name, requirement, got, err)
			}
		}
	}
}
