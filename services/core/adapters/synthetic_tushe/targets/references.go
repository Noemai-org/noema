package targets

import (
	"context"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// ReferenceReads is the read side of the case system that a read of its logged references needs: the record find, the find of the targets of a subject and the read of one target.
type ReferenceReads interface {
	FindComplaints(ctx context.Context, q adapters.RecordQuery) (adapters.ComplaintPage, error)
	FindCases(ctx context.Context, q adapters.CaseQuery) (adapters.CasePage, error)
	GetCase(ctx context.Context, tenantID, caseID string) (adapters.CaseRecord, error)
}

// References is Outcome's read-only view of the references logged on a target of the case system (EXE-05, A1949; REQ-VER-001, REQ-EXE-003; INV-04, INV-12, INV-14, INV-19): what a write of the
// archetype LOG_REFERENCE leaves behind. It implements verifier.TargetReader over the adapter's record find, its target find and its one-target read. It has no write method and no retry, and it
// names no kind of reference: which capability logs one, and under which entity a pack reads it, is the pack's. The logged record names its target only, so the principal, the subject and the epoch
// are the target's (A185). It carries no status and no creating intent, because the source gives none for it: the target's own are never passed off as the reference's.
type References struct {
	Records ReferenceReads
}

var _ verifier.TargetReader = References{}

// loggedReference is one record as the source gives it: its own id, the target it is logged on, its key and its tenant.
type loggedReference struct{ id, targetRef, key, tenantID string }

type referencePage struct {
	items    []loggedReference
	complete bool
	next     string
}

// find is the one place that asks the adapter, under the adapter's own name for the record.
func (r References) find(ctx context.Context, q adapters.RecordQuery) (referencePage, error) {
	page, err := r.Records.FindComplaints(ctx, q)
	if err != nil {
		return referencePage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := referencePage{complete: page.Complete, next: page.NextCursor, items: make([]loggedReference, 0, len(page.Items))}
	for _, i := range page.Items {
		out.items = append(out.items, loggedReference{id: i.ComplaintRef, targetRef: i.CaseID, key: i.IdempotencyKey, tenantID: i.TenantID})
	}
	return out, nil
}

// FindRecords reads references by the key they were logged under, or by the subject whose targets hold them, within one principal's targets. A read is refused when it names neither, and a read by
// subject when it names no principal (INV-12).
func (r References) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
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

// byKey is the adapter's page of the key, with its completeness marker and cursor. The target of each reference is read; one of another tenant, or one that names no principal or subject, is refused.
func (r References) byKey(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	page, err := r.find(ctx, adapters.RecordQuery{TenantID: q.TenantID, IdempotencyKey: q.IdempotencyKey, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, err
	}
	out := verifier.TargetPage{Complete: page.complete, NextCursor: page.next, Items: make([]verifier.TargetRecord, 0, len(page.items))}
	for _, item := range page.items {
		target, err := r.Records.GetCase(ctx, q.TenantID, item.targetRef)
		if err != nil {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
		}
		rec, err := item.record(q.TenantID, target)
		if err != nil {
			return verifier.TargetPage{}, err
		}
		out.Items = append(out.Items, rec)
	}
	return out, nil
}

// bySubject is one page of the principal's targets of the subject, each with its references; its cursor is the target list's. When the list of one target is not complete the page says so and gives
// no cursor, so the read as a whole can never be taken as complete (INV-19).
func (r References) bySubject(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	targets, err := r.Records.FindCases(ctx, adapters.CaseQuery{TenantID: q.TenantID, PrincipalID: q.PrincipalID, TransactionRef: q.SubjectRef, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: targets.Complete, NextCursor: targets.NextCursor, Items: []verifier.TargetRecord{}}
	for _, target := range targets.Items {
		if target.PrincipalID != q.PrincipalID || target.TransactionRef != q.SubjectRef {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
		}
		page, err := r.find(ctx, adapters.RecordQuery{TenantID: q.TenantID, CaseID: target.CaseID})
		if err != nil {
			return verifier.TargetPage{}, err
		}
		for _, item := range page.items {
			rec, err := item.record(q.TenantID, target)
			if err != nil {
				return verifier.TargetPage{}, err
			}
			out.Items = append(out.Items, rec)
		}
		if !page.complete {
			return verifier.TargetPage{Items: out.Items}, nil
		}
	}
	return out, nil
}

// record is the reference with the principal, subject and epoch of its target. A reference or a target of another tenant, a reference of another target, or a target that names no principal or no
// subject is refused, never filled in.
func (l loggedReference) record(tenantID string, target adapters.CaseRecord) (verifier.TargetRecord, error) {
	if l.tenantID != tenantID || target.TenantID != tenantID || l.targetRef != target.CaseID || target.PrincipalID == "" || target.TransactionRef == "" {
		return verifier.TargetRecord{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	}
	return verifier.TargetRecord{ID: l.id, TenantID: l.tenantID, PrincipalID: target.PrincipalID, IdempotencyKey: l.key, SubjectRef: target.TransactionRef, Epoch: target.Epoch}, nil
}
