package synthetic_tushe

import (
	"context"
	"encoding/json"
	"time"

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
	if err := scope.Validate(); err != nil {
		return sourceread.List{}, err
	}
	if err := req.Validate(); err != nil {
		return sourceread.List{}, err
	}
	switch {
	case s.Ports == nil || s.Cases == s.Complaints: // two lists under one name: which was asked for cannot be told
	case req.Target == s.Cases:
		return s.cases(ctx, scope, req.SubjectRef)
	case req.Target == s.Complaints:
		return s.complaints(ctx, scope, req.SubjectRef)
	}
	return sourceread.List{}, &sourceread.ReadError{Failure: sourceread.FailureInvalid, RawCode: "REQUEST:TARGET"}
}

func (s CaseLists) cases(ctx context.Context, scope sourceread.Scope, subject string) (sourceread.List, error) {
	page, err := s.Ports.FindCases(ctx, adapters.CaseQuery{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, TransactionRef: subject})
	if err != nil {
		return sourceread.List{}, err
	}
	out := labelled(page.RawHash, page.Complete, page.NextCursor)
	for _, c := range page.Items {
		out.Records = append(out.Records, sourceread.Listed{ID: c.CaseID, SubjectRef: c.TransactionRef, TenantID: c.TenantID, PrincipalID: c.PrincipalID, Status: c.Status, Epoch: c.Epoch,
			At: latestOf(c.CreatedAt), Row: rowJSON(map[string]any{"case_id": c.CaseID, "reference": c.Reference, "status": c.Status, "owner_queue": c.OwnerQueue, "priority": c.Priority,
				"transaction_ref": c.TransactionRef, "reason_code": c.ReasonCode, "created_by_intent": c.CreatedByIntent, "epoch": c.Epoch, "created_at": c.CreatedAt})})
	}
	return out, nil
}

// complaints reads the complaints on one case. The system keeps no principal for a complaint, so none is said; the case it is on is the session's own.
func (s CaseLists) complaints(ctx context.Context, scope sourceread.Scope, caseID string) (sourceread.List, error) {
	page, err := s.Ports.FindComplaints(ctx, adapters.RecordQuery{TenantID: scope.TenantID, CaseID: caseID})
	if err != nil {
		return sourceread.List{}, err
	}
	out := labelled(page.RawHash, page.Complete, page.NextCursor)
	for _, c := range page.Items {
		out.Records = append(out.Records, sourceread.Listed{ID: c.ComplaintRef, SubjectRef: c.CaseID, TenantID: c.TenantID, At: latestOf(c.LoggedAt, c.ClockStartedAt),
			Row: rowJSON(map[string]any{"complaint_ref": c.ComplaintRef, "case_id": c.CaseID, "logged_at": c.LoggedAt, "clock_started_at": c.ClockStartedAt})})
	}
	return out, nil
}

// labelled is an answer with this connector's own label (AGENT-25): its case system is the stand-in.
func labelled(rawHash string, complete bool, next string) sourceread.List {
	return sourceread.List{Provenance: sourceread.Provenance{RawHash: rawHash, DataSource: "stand-in", Synthetic: true}, Complete: complete, NextCursor: next}
}

// latestOf is the latest of a record's instants, and the zero time when one of them is not an instant with a zone: the core then refuses the record.
func latestOf(texts ...string) (latest time.Time) {
	for _, s := range texts {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return time.Time{}
		}
		if at.After(latest) {
			latest = at
		}
	}
	return latest
}

// rowJSON is the record as evidence holds it. The members are strings and whole numbers, so it cannot fail; a row that could not be written would be empty, which the core refuses.
func rowJSON(members map[string]any) json.RawMessage {
	raw, err := json.Marshal(members)
	if err != nil {
		return nil
	}
	return raw
}
