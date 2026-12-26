package targets

import (
	"context"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// CaseReads is the read side of the case system that a read of its attachments needs: the evidence find and the read of one case.
type CaseReads interface {
	FindEvidence(ctx context.Context, q adapters.RecordQuery) (adapters.EvidencePage, error)
	GetCase(ctx context.Context, tenantID, caseID string) (adapters.CaseRecord, error)
}

// Attachments is Outcome's read-only view of the evidence a case holds (A1316; REQ-VER-001; INV-04, INV-12, INV-14, AGENT-13). It implements verifier.TargetReader over the adapter's evidence
// find and its one-case read. It has no write method and no retry. A record is the attachment as a generic target record: its ID is the attachment id, its subject the case it is attached to, and its
// attributes are the case and the hash of the payload.
type Attachments struct {
	Records CaseReads
}

var _ verifier.TargetReader = Attachments{}

// The attribute names are the pack's attachment fields (its evidence descriptors); the verifier types them by the descriptor.
const (
	attrCase        = "case"
	attrPayloadHash = "payload_hash"
)

// FindRecords reads attachments by the key they were written under, or by the case they belong to (the query's subject). Its page is the adapter's page, with its completeness marker: an
// incomplete page is never read as absence (INV-19). Principal scope (INV-12): the evidence of a case is read only after the case itself is, and a case of another tenant is refused while a
// case of another principal gives no records on a read by subject. The payload text is hashed here and never leaves this function (AGENT-13): the hash is the same one the plan's payload param is
// disclosed under, the canonical hash of the text actually received, never the target's own claim.
func (r Attachments) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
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
		principal, seen := principals[e.CaseID]
		if !seen {
			c, err := r.Records.GetCase(ctx, q.TenantID, e.CaseID)
			if err != nil {
				return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
			}
			if c.TenantID != q.TenantID || c.CaseID != e.CaseID || c.PrincipalID == "" {
				return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
			}
			principal = c.PrincipalID
			principals[e.CaseID] = principal
		}
		if q.PrincipalID != "" && principal != q.PrincipalID {
			continue
		}
		hash, err := crypto.HashOf(e.Payload)
		if err != nil {
			return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadMalformed}
		}
		out.Items = append(out.Items, verifier.TargetRecord{ID: e.AttachmentID, TenantID: e.TenantID, PrincipalID: principal, IdempotencyKey: e.IdempotencyKey, SubjectRef: e.CaseID,
			Attributes: map[string]string{attrCase: e.CaseID, attrPayloadHash: hash}})
	}
	return out, nil
}
