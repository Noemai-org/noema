package rowreader_test

// EXP-01 (REQ-AUD-002, REQ-SEC-004; INV-11, INV-12; SoT 38.3): the resource a decision's facts are about is read from the stored rows of the caller's tenant. SYNTHETIC rows.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
)

func TestTheSubjectOfADecisionIsTheResourceItsFactsAreRead(t *testing.T) {
	sub := explanation.Subject{TenantID: tenantA, PrincipalID: principal}
	if got, err := newWorld(t, goodRows()).s.SubjectOf(t.Context(), sub, decision); err != nil || got != string(txnRef) {
		t.Errorf("%q, %v; want %q", got, err, txnRef)
	}
	none := goodRows()
	none.SubjectRef = ""
	if got, err := newWorld(t, none).s.SubjectOf(t.Context(), sub, decision); err != nil || got != "" {
		t.Errorf("nothing resolved: %q, %v", got, err)
	}
	other := goodRows()
	other.DecisionID = "dec_other01"
	if got, err := newWorld(t, other).s.SubjectOf(t.Context(), sub, decision); got != "" || !errors.Is(err, rowreader.ErrMismatch) {
		t.Errorf("the rows of another decision: %q, %v; want ErrMismatch", got, err)
	}
	w := newWorld(t, goodRows())
	w.r.err = errors.New("synthetic: no store")
	if got, err := w.s.SubjectOf(t.Context(), sub, decision); got != "" || err == nil {
		t.Errorf("a store that fails: %q, %v; want an error", got, err)
	}
	for name, s := range map[string]explanation.Subject{"no tenant": {PrincipalID: principal}, "no person": {TenantID: tenantA}} {
		if got, err := newWorld(t, goodRows()).s.SubjectOf(t.Context(), s, decision); got != "" || !errors.Is(err, rowreader.ErrBadRequest) {
			t.Errorf("%s: %q, %v; want ErrBadRequest", name, got, err)
		}
	}
	if got, err := newWorld(t, goodRows()).s.SubjectOf(t.Context(), sub, "not a decision"); got != "" || !errors.Is(err, rowreader.ErrBadRequest) {
		t.Errorf("a malformed decision: %q, %v; want ErrBadRequest", got, err)
	}
}
