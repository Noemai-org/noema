package recorder

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// issuedGrant is one grant the Writer has issued, in the form the Writer stores and records: the fields of decision_grant and of GRANT_ISSUED, the signed document without its sig, and
// the grant itself, a decision-grant.v1 or, for a governed step, a decision-grant.v2 (A1116, A1086). Exactly one of v1 and v2 is set.
type issuedGrant struct {
	id, capabilityID        string
	planStep                int64
	expiresAt               string
	expires                 time.Time
	nonce                   string
	policyID, policyVersion string
	sigKeyID, sigValue      string
	doc                     []byte
	v1                      *contracts.DecisionGrantV1
	v2                      *contracts.DecisionGrantV2
}

// issue issues the grant of one step of an ALLOW: a decision-grant.v2 when the step carries a Slot (a governed write; its slot key slotkey.Derive forms) or an Agent (BEN-39 P5b; the
// actor kind AGENT and the delegation, signed), a v1 grant otherwise.
// Every refusal of Issue, and ErrSlot for a slot that cannot be bound, fails the step and with it the whole write.
func (w *Writer) issue(ctx context.Context, d decide.Decision, s grants.Step) (issuedGrant, error) {
	var out issuedGrant
	var sig contracts.CommonV1Sig
	var err error
	if s.Slot != nil || s.Agent != nil { // a governed step or an agent's step (BEN-39 P5b): a v2 grant, which carries the slot and the actor
		var g contracts.DecisionGrantV2
		if g, err = w.Issuer.IssueStepV2(ctx, d, s); err != nil {
			return issuedGrant{}, err
		}
		out.v2, sig = &g, g.Sig
		out.id, out.capabilityID, out.planStep, out.expiresAt, out.nonce, out.policyVersion = string(g.GrantId), string(g.CapabilityId), g.PlanStep, string(g.ExpiresAt), g.Nonce, g.PolicyVersion
		out.doc, err = signedPart(g)
	} else {
		var g contracts.DecisionGrantV1
		if g, err = w.Issuer.Issue(ctx, d, s); err != nil {
			return issuedGrant{}, err
		}
		out.v1, sig = &g, g.Sig
		out.id, out.capabilityID, out.planStep, out.expiresAt, out.nonce, out.policyVersion = string(g.GrantId), string(g.CapabilityId), g.PlanStep, string(g.ExpiresAt), g.Nonce, g.PolicyVersion
		out.doc, err = signedPart(g)
	}
	if err != nil {
		return issuedGrant{}, fmt.Errorf("%smarshal grant: %w", errPrefix, err)
	}
	if out.expires, err = time.Parse(time.RFC3339, out.expiresAt); err != nil {
		return issuedGrant{}, fmt.Errorf("%sgrant expiry: %w", errPrefix, err)
	}
	out.policyID, out.policyVersion, _ = strings.Cut(out.policyVersion, "@")
	out.sigKeyID, out.sigValue = sig.KeyId, sig.Value
	return out, nil
}
