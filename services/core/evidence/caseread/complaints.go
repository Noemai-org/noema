package caseread

import (
	"context"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// ComplaintReader is Outcome's read-only view of the complaint references of the case system (EXE-05; REQ-VER-001, REQ-EXE-003; INV-04, INV-12, INV-14, INV-19). It implements
// verifier.TargetReader over the adapter's complaint find, its case find and its one-case read. It has no write method and no retry. The target's complaint row names its case only, so the
// principal, the subject and the epoch are the ones of that case (a case is the subject and epoch, A185). The record carries no status and no creating intent, because the target gives none for
// a complaint: the case's own are never passed off as the complaint's.
type ComplaintReader struct {
	Records Lists
}

var _ verifier.TargetReader = ComplaintReader{}

// FindRecords reads complaints by the key they were logged under, or by the subject whose cases hold them, within one principal's cases. A read is refused when it names neither, and a read by
// subject when it names no principal (INV-12).
func (r ComplaintReader) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	switch {
	case r.Records == nil:
		return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	case q.IdempotencyKey != "":
		return r.byKey(ctx, q)
	case q.SubjectRef != "" && q.PrincipalID != "":
		return r.bySubject(ctx, q)
	}
	return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
}

// byKey is the adapter's page of the key, with its completeness marker and cursor. The case of each complaint is read; one of another tenant, or one that names no principal or subject, is refused.
func (r ComplaintReader) byKey(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	page, err := r.Records.FindComplaints(ctx, adapters.RecordQuery{TenantID: q.TenantID, IdempotencyKey: q.IdempotencyKey, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: page.Complete, NextCursor: page.NextCursor, Items: make([]verifier.TargetRecord, 0, len(page.Items))}
	for _, item := range page.Items {
		c, err := r.Records.GetCase(ctx, q.TenantID, item.CaseID)
		if err != nil {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
		}
		rec, err := complaintRecord(q.TenantID, item, c)
		if err != nil {
			return verifier.TargetPage{}, err
		}
		out.Items = append(out.Items, rec)
	}
	return out, nil
}

// bySubject is one page of the principal's cases of the subject, each with its complaints; its cursor is the case list's. When the complaint list of one case is not complete the page says so
// and gives no cursor, so the read as a whole can never be taken as complete (INV-19).
func (r ComplaintReader) bySubject(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	cases, err := r.Records.FindCases(ctx, adapters.CaseQuery{TenantID: q.TenantID, PrincipalID: q.PrincipalID, TransactionRef: q.SubjectRef, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: cases.Complete, NextCursor: cases.NextCursor, Items: []verifier.TargetRecord{}}
	for _, c := range cases.Items {
		if c.PrincipalID != q.PrincipalID || c.TransactionRef != q.SubjectRef {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
		}
		page, err := r.Records.FindComplaints(ctx, adapters.RecordQuery{TenantID: q.TenantID, CaseID: c.CaseID})
		if err != nil {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
		}
		for _, item := range page.Items {
			rec, err := complaintRecord(q.TenantID, item, c)
			if err != nil {
				return verifier.TargetPage{}, err
			}
			out.Items = append(out.Items, rec)
		}
		if !page.Complete {
			return verifier.TargetPage{Items: out.Items}, nil
		}
	}
	return out, nil
}

// complaintRecord is one complaint with the principal, subject and epoch of its case. A complaint or a case of another tenant, a complaint of another case, or a case that names no principal or
// no subject is refused, never filled in.
func complaintRecord(tenantID string, item adapters.ComplaintRecord, c adapters.CaseRecord) (verifier.TargetRecord, error) {
	if item.TenantID != tenantID || c.TenantID != tenantID || item.CaseID != c.CaseID || c.PrincipalID == "" || c.TransactionRef == "" {
		return verifier.TargetRecord{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	}
	return verifier.TargetRecord{ID: item.ComplaintRef, TenantID: item.TenantID, PrincipalID: c.PrincipalID, IdempotencyKey: item.IdempotencyKey, SubjectRef: c.TransactionRef, Epoch: c.Epoch}, nil
}
