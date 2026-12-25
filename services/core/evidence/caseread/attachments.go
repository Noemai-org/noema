package caseread

import (
	"context"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// AttachmentReader is Outcome's read-only view of the evidence a case holds (A1316; REQ-VER-001; INV-04, INV-12, INV-14, AGENT-13). It implements verifier.TargetReader over the adapter's evidence
// find and its one-case read. It has no write method and no retry. A record is the attachment as a generic target record: its ID is the attachment id, its subject the case it is attached to, and its
// attributes are the case and the hash of the payload.
type AttachmentReader struct {
	Records Lists
}

var _ verifier.TargetReader = AttachmentReader{}

// The attribute names are the pack's attachment fields (its evidence descriptors); the verifier types them by the descriptor.
const attrPayloadHash = "payload_hash"

// FindRecords reads attachments by the key they were written under, or by the case they belong to (the query's subject). Its page is the adapter's page, with its completeness marker: an
// incomplete page is never read as absence (INV-19). Principal scope (INV-12): the evidence of a case is read only after the case itself is, and a case of another tenant is refused while a
// case of another principal gives no records on a read by subject. The payload text is hashed here and never leaves this function (AGENT-13): the hash is the same one the plan's payload param is
// disclosed under, the canonical hash of the text actually received, never the target's own claim.
func (r AttachmentReader) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	if r.Records == nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	}
	rq := adapters.RecordQuery{TenantID: q.TenantID, Cursor: q.Cursor}
	switch {
	case q.IdempotencyKey != "":
		rq.IdempotencyKey = q.IdempotencyKey
	case q.SubjectRef != "":
		rq.CaseID = q.SubjectRef
	default:
		return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	}
	page, err := r.Records.FindEvidence(ctx, rq)
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: page.Complete, NextCursor: page.NextCursor, Items: make([]verifier.TargetRecord, 0, len(page.Items))}
	principals := map[string]string{}
	for _, e := range page.Items {
		held := e.CaseID // what holds the attachment
		principal, seen := principals[held]
		if !seen {
			c, err := readTarget(ctx, r.Records, q.TenantID, held)
			if err != nil {
				return verifier.TargetPage{}, err
			}
			if c.TenantID != q.TenantID || c.CaseID != held || c.PrincipalID == "" {
				return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
			}
			principal = c.PrincipalID
			principals[held] = principal
		}
		if q.PrincipalID != "" && principal != q.PrincipalID {
			continue
		}
		hash, err := crypto.HashOf(e.Payload)
		if err != nil {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadMalformed}
		}
		out.Items = append(out.Items, verifier.TargetRecord{ID: e.AttachmentID, TenantID: e.TenantID, PrincipalID: principal, IdempotencyKey: e.IdempotencyKey, SubjectRef: held,
			Attributes: map[string]string{"case": held, attrPayloadHash: hash}})
	}
	return out, nil
}

// ReferenceReader is Outcome's read-only view of the references logged on a target of the case system (EXE-05, A1949; REQ-VER-001, REQ-EXE-003; INV-04, INV-12, INV-14, INV-19): what a write of the
// archetype LOG_REFERENCE leaves behind. It implements verifier.TargetReader over the adapter's record find, its target find and its one-target read. It has no write method and no retry, and it
// names no kind of reference: which capability logs one, and under which entity a pack reads it, is the pack's. The logged record names its target only, so the principal, the subject and the epoch
// are the target's (A185). It carries no status and no creating intent, because the source gives none for it: the target's own are never passed off as the reference's.
type ReferenceReader struct {
	Records Lists
}

var _ verifier.TargetReader = ReferenceReader{}

// FindRecords reads references by the key they were logged under, or by the subject whose targets hold them, within one principal's targets. A read is refused when it names neither, and a read by
// subject when it names no principal (INV-12).
func (r ReferenceReader) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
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
func (r ReferenceReader) byKey(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	items, complete, next, err := portread.LoggedReferences(ctx, r.Records, adapters.RecordQuery{TenantID: q.TenantID, IdempotencyKey: q.IdempotencyKey, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: complete, NextCursor: next, Items: make([]verifier.TargetRecord, 0, len(items))}
	for _, item := range items {
		target, err := readTarget(ctx, r.Records, q.TenantID, item.TargetRef)
		if err != nil {
			return verifier.TargetPage{}, err
		}
		rec, err := referenceRecord(item, q.TenantID, target)
		if err != nil {
			return verifier.TargetPage{}, err
		}
		out.Items = append(out.Items, rec)
	}
	return out, nil
}

// bySubject is one page of the principal's targets of the subject, each with its references; its cursor is the target list's. When the list of one target is not complete the page says so and gives
// no cursor, so the read as a whole can never be taken as complete (INV-19).
func (r ReferenceReader) bySubject(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	targets, err := r.Records.FindCases(ctx, adapters.CaseQuery{TenantID: q.TenantID, PrincipalID: q.PrincipalID, TransactionRef: q.SubjectRef, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: targets.Complete, NextCursor: targets.NextCursor, Items: []verifier.TargetRecord{}}
	for _, target := range targets.Items {
		if target.PrincipalID != q.PrincipalID || target.TransactionRef != q.SubjectRef {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
		}
		items, complete, _, err := portread.LoggedReferences(ctx, r.Records, adapters.RecordQuery{TenantID: q.TenantID, CaseID: target.CaseID})
		if err != nil {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
		}
		for _, item := range items {
			rec, err := referenceRecord(item, q.TenantID, target)
			if err != nil {
				return verifier.TargetPage{}, err
			}
			out.Items = append(out.Items, rec)
		}
		if !complete {
			return verifier.TargetPage{Items: out.Items}, nil
		}
	}
	return out, nil
}

// referenceRecord is the reference with the principal, subject and epoch of its target. A reference or a target of another tenant, a reference of another target, or a target that names no principal or no
// subject is refused, never filled in.
func referenceRecord(l portread.LoggedReference, tenantID string, target adapters.CaseRecord) (verifier.TargetRecord, error) {
	if l.TenantID != tenantID || target.TenantID != tenantID || l.TargetRef != target.CaseID || target.PrincipalID == "" || target.TransactionRef == "" {
		return verifier.TargetRecord{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	}
	return verifier.TargetRecord{ID: l.ID, TenantID: l.TenantID, PrincipalID: target.PrincipalID, IdempotencyKey: l.Key, SubjectRef: target.TransactionRef, Epoch: target.Epoch}, nil
}

// readTarget reads the one target a record names. A failed read is a *verifier.ReadError of its kind (INV-19).
func readTarget(ctx context.Context, records Lists, tenantID, ref string) (adapters.CaseRecord, error) {
	c, err := records.GetCase(ctx, tenantID, ref)
	if err != nil {
		return c, &verifier.ReadError{Kind: kindOf(err)}
	}
	return c, nil
}
