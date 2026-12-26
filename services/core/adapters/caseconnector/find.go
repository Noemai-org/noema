package caseconnector

import (
	"context"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// FindEffect looks for the effect of one key, in the scope of the planned write. It says FOUND only for the one record that carries the key and is of the grant's tenant, principal and subject.
// Everything else, an empty complete page included, is NOT_YET_KNOWN: this connector cannot say that the in-flight horizon has passed, so it never proves an absence (INV-37).
func (c *Connector) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	notYet := contracts.ActionConnectorV1FindEffectResponse(encode(contracts.ActionConnectorV1FindEffectResponseOption3{SchemaVersion: schema, Operation: "find_effect", Kind: "response", Result: "NOT_YET_KNOWN"}))
	tenant, subject, key := string(req.TenantId), string(req.SubjectRef), string(req.IdempotencyKey)
	if c.sys.Case == nil || c.sys.Clock == nil || c.principal == "" || tenant == "" || subject == "" || key == "" {
		return notYet
	}
	ref, at := c.effectOf(ctx, tenant, subject, key)
	if !effectRefRe.MatchString(ref) {
		return notYet
	}
	return encode(contracts.ActionConnectorV1FindEffectResponseOption1{SchemaVersion: schema, Operation: "find_effect", Kind: "response", Result: "FOUND",
		Effect: contracts.ActionConnectorV1Effect{Command: c.command, EffectRef: ref, AppliedAt: c.stampOr(at)}})
}

// effectOf gives the target's reference of the effect and its time, or "" when the target does not show exactly one.
func (c *Connector) effectOf(ctx context.Context, tenant, subject, key string) (ref, at string) {
	if c.command == CommandCreate {
		page, err := c.sys.Case.FindCases(ctx, adapters.CaseQuery{TenantID: tenant, IdempotencyKey: key})
		if err != nil || !whole(page.Complete, page.NextCursor) || len(page.Items) != 1 || page.Items[0].IdempotencyKey != key || !c.owned(page.Items[0], tenant, subject) {
			return "", ""
		}
		return page.Items[0].Reference, page.Items[0].CreatedAt
	}
	rec, err := c.subjectsCase(ctx, tenant, subject) // the case of a follow-up write is the grant's own, or there is nothing to say
	if err != nil {
		return "", ""
	}
	q := adapters.RecordQuery{TenantID: tenant, IdempotencyKey: key}
	switch {
	case c.command == CommandRoute && rec.RouteIdempotencyKey == key: // the case shows the key it was last routed under (A1316); it holds no time of the route
		return rec.Reference, ""
	case c.command == CommandEvidence && c.sys.Records != nil:
		page, err := c.sys.Records.FindEvidence(ctx, q)
		if err == nil && whole(page.Complete, page.NextCursor) && len(page.Items) == 1 && page.Items[0].IdempotencyKey == key && page.Items[0].TenantID == tenant && page.Items[0].CaseID == rec.CaseID {
			return page.Items[0].AttachmentID, page.Items[0].AttachedAt
		}
	case c.command == CommandComplaint && c.sys.Records != nil:
		page, err := c.sys.Records.FindComplaints(ctx, q)
		if err == nil && whole(page.Complete, page.NextCursor) && len(page.Items) == 1 && page.Items[0].IdempotencyKey == key && page.Items[0].TenantID == tenant && page.Items[0].CaseID == rec.CaseID {
			return page.Items[0].ComplaintRef, page.Items[0].LoggedAt
		}
	}
	return "", ""
}
