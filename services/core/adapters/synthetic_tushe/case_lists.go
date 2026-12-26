package synthetic_tushe

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// CaseListPorts are the two finds the lists are made from.
type CaseListPorts interface {
	FindCases(ctx context.Context, q adapters.CaseQuery) (adapters.CasePage, error)
	FindComplaints(ctx context.Context, q adapters.RecordQuery) (adapters.ComplaintPage, error)
}

// CaseLists answers the generic list port (EVD-07 slice 4; A1250, A1399, A1766) from the case system: the cases about a subject, and the complaints on a case. It holds everything the core no longer
// does: what a case and a complaint are called, and which of their fields are the id, the subject, the status, the epoch and the time. It judges nothing: every record is passed on as it came.
// The targets are the pack's, from the composition's settings; the two may name one source, so the kind tells them apart.
type CaseLists struct {
	Ports             CaseListPorts
	Cases, Complaints sourceread.Target
}

var _ sourceread.Lister = CaseLists{}

// List answers one request with one find. A read the port could not answer is its own error, unchanged.
func (s CaseLists) List(ctx context.Context, scope sourceread.Scope, req sourceread.ListRequest) (sourceread.List, error) {
	return sourceread.List{}, errors.New("synthetic_tushe: not built")
}
