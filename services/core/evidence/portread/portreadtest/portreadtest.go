// Package portreadtest gives the composition's tests a real portread.Reader over a small SYNTHETIC case list (EXE-18). It lives here because only execution and evidence may import the adapters.
// Tests only: nothing in a deployable imports it.
package portreadtest

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
)

// oneCase answers any case query with one record of the subject asked for, at epoch 1.
type oneCase struct {
	adapters.Case
	status string
}

func (o oneCase) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	return adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{CaseID: "c1", TenantID: q.TenantID, PrincipalID: q.PrincipalID, TransactionRef: q.TransactionRef, Status: o.status, Epoch: 1}}}, nil
}

// OneCaseIn is a reader whose case list holds one record, in the given status.
func OneCaseIn(status, subjectKind string) *portread.Reader {
	return &portread.Reader{Cases: oneCase{status: status}, ReadTimeout: time.Second, SubjectKind: subjectKind}
}
