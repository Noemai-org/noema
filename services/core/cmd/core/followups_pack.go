package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

// packOf is the pack a plain follow-up runs in (INP-01, A1361; REQ-INP-004, REQ-INT-001; INV-02, INV-12, INV-16): the messages route takes none, so for a tenant bound to several it is the pack of the
// tenant's set that holds the conversation's own admitted intent. It is never taken from the message or from a model. A tenant that needs no declaration is asked nothing. "" is a pack that cannot be
// told (the conversation has no admitted intent, or its pack is no longer in the set), which the gateway's admission refuses.
func (f *followUps) packOf(packs *packRegistry) inputgateway.PackOf {
	if packs == nil {
		return nil
	}
	return func(ctx context.Context, id inputgateway.Identity, ref string) (string, error) {
		if _, err := packs.Select(id.TenantID, ""); err == nil {
			return "", nil
		}
		prior, reader, err := f.open(ctx, id, ref)
		switch {
		case errors.Is(err, resume.ErrNotFound):
			return f.withoutIntent(ctx, id, ref)
		case errors.Is(err, resume.ErrTerminal): // it was this person's own, and it has ended: the message starts a new one, in the same pack
			corr, _ := chainOfInvestigation(ref)
			if prior, err = reader.Latest(ctx, corr); err != nil {
				return "", err
			}
		case err != nil:
			return "", err
		}
		parts, _ := packs.PartsOf(id.TenantID, prior.IntentNode)
		return parts.Ref, nil
	}
}
