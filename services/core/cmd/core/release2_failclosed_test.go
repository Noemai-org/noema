package main

// TRU-RELEASE-2 (REQ-TRU-017 (b) and (d), REQ-TRU-009; INV-17, INV-03, INV-12; A1787, A1833; SYNTHETIC): the approval invariants of TRU-23 (no self-approval, authority shown in force, no grant on a revoked
// approver) ship in the SAME merge as the fail-closed standing of TRU-24, so no standing source, or one that cannot answer, never lets an approval stand. The route is the first half; the grant path
// (orchestrator/portadapters/trust/release2_failclosed_test.go) is the second; the third is the composition: a real tenant that has ASSISTED or GOVERNED set and no real source stops the core from starting.

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

type failingSource struct{}

func (failingSource) Standing(context.Context, string, string) (confirm.Standing, error) {
	return "", errors.New("the identity provider cannot answer")
}

type panickingSource struct{}

func (panickingSource) Standing(context.Context, string, string) (confirm.Standing, error) {
	panic("a source that panics")
}

type unknownValueSource struct{ v confirm.Standing }

func (s unknownValueSource) Standing(context.Context, string, string) (confirm.Standing, error) {
	return s.v, nil
}

func TestEveryApprovalIsRefusedWhenNoStandingSourceCanAnswer(t *testing.T) { // REQ-TRU-017 (b), INV-17, A1787
	var typedNil *stFake // a nil pointer inside the interface: it is "no source" too, and must not crash the route
	sources := []struct {
		name string
		src  confirm.StandingSource
	}{
		{"none composed", nil},
		{"a typed nil", typedNil},
		{"a source that fails", failingSource{}},
		{"a source that panics", panickingSource{}},
		{"an empty value", unknownValueSource{""}},
		{"an unknown value", unknownValueSource{"MAYBE"}},
	}
	for _, s := range sources {
		for _, requirement := range []string{"SELF", "MAKER_CHECKER", "ROLE:approver"} {
			for _, response := range []string{"ACCEPT", "DECLINE"} {
				r := newStRigSource(t, requirement, s.src)
				role, who := session.RoleApprover, "prn_apr"
				if requirement == "SELF" {
					role, who = session.RoleEndUser, confRequester
				}
				code, body := r.answer(role, who, response)
				if code == http.StatusAccepted || r.rc.calls != 0 || len(r.continued) != 0 {
					t.Errorf("%s, %s %s: %d %s (store calls %d, continuations %d): an approval stood with no source able to answer", s.name, requirement, response, code, body, r.rc.calls, len(r.continued))
				}
			}
		}
	}
}
