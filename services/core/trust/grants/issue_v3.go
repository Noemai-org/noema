package grants

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// decision-grant.v3 (A2130, A2016; AGENT-15) is decision-grant.v2 with one change, the form of `sig`: the signature is over crypto.DigestSigningMessage(crypto.GrantLabelV2, canon), a message of fixed
// size however large the grant is, so a key service whose limit is smaller than the largest grant the contract allows can sign it. Every member is v2's (the slot and the agent members stay optional), so a
// v3 grant is built as the v2 grant of the same step and carried over member for member. A v1 or v2 grant is never re-signed and is verified as it always was.

const schemaV3 = "3.0"

// IssuedGrant is the grant of one step in the form the active signer's rule gave it. Exactly one member is set.
type IssuedGrant struct {
	V1 *contracts.DecisionGrantV1
	V2 *contracts.DecisionGrantV2
	V3 *contracts.DecisionGrantV3
}

// IssueV3 builds, signs and returns the decision-grant.v3 of one write plan step of an ALLOW decision, whatever the step is (a person's, a governed one, an agent's). It makes the refusals of Issue and
// IssueV2, in the same order, and ErrSlot for a slot that cannot be bound.
func (i *Issuer) IssueV3(ctx context.Context, d decide.Decision, s Step) (contracts.DecisionGrantV3, error) {
	if err := ctx.Err(); err != nil {
		return contracts.DecisionGrantV3{}, fmt.Errorf("grants: no grant: %w", err)
	}
	p, err := i.begin(d, s)
	if err != nil {
		return contracts.DecisionGrantV3{}, err
	}
	return i.issueV3With(ctx, s, p)
}

// IssueStep issues the grant of a step in the form the ACTIVE signer needs (platform/signer.DigestFormFor): major 3 for a managed signer, or for a signer whose limit the full-form message would exceed;
// otherwise the grant the step has always been issued, a v2 for a governed or an agent's step and a v1 for any other. Nothing but the signer and the size of the message decides.
func (i *Issuer) IssueStep(ctx context.Context, d decide.Decision, s Step) (IssuedGrant, error) {
	if err := ctx.Err(); err != nil {
		return IssuedGrant{}, fmt.Errorf("grants: no grant: %w", err)
	}
	p, err := i.begin(d, s)
	if err != nil {
		return IssuedGrant{}, err
	}
	needsV2 := s.Slot != nil || s.Agent != nil
	fullLen := 0
	if l, ok := i.signer.(signer.Limited); ok && !signer.IsManaged(i.signer) && l.MessageLimit() > 0 {
		if fullLen, err = fullMessageLen(s, p, needsV2); err != nil {
			return IssuedGrant{}, err
		}
	}
	switch {
	case signer.DigestFormFor(i.signer, fullLen):
		g, err := i.issueV3With(ctx, s, p)
		if err != nil {
			return IssuedGrant{}, err
		}
		return IssuedGrant{V3: &g}, nil
	case needsV2:
		g, err := i.issueV2With(ctx, s, p, s.Slot)
		if err != nil {
			return IssuedGrant{}, err
		}
		return IssuedGrant{V2: &g}, nil
	default:
		g, err := i.issueV1With(ctx, s, p)
		if err != nil {
			return IssuedGrant{}, err
		}
		return IssuedGrant{V1: &g}, nil
	}
}

// fullMessageLen is the length of the message the full form of the step's grant would sign.
func fullMessageLen(s Step, p parts, needsV2 bool) (int, error) {
	if needsV2 {
		g, err := buildV2(s, p, s.Slot)
		if err != nil {
			return 0, err
		}
		canon, err := canonicalOf(g)
		if err != nil {
			return 0, fmt.Errorf("%w: %v", ErrStep, err)
		}
		return len(crypto.GrantV2SigningMessage(canon)), nil
	}
	canon, err := canonical(buildV1(s, p))
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrStep, err)
	}
	return len(crypto.GrantSigningMessage(canon)), nil
}

// v3Of carries a v2 grant over to major 3: the same members, the new version, no signature yet. The strict read of the generated v3 type refuses anything the contract does not define.
func v3Of(g contracts.DecisionGrantV2) (contracts.DecisionGrantV3, error) {
	g.SchemaVersion = schemaV3
	raw, err := json.Marshal(g)
	if err != nil {
		return contracts.DecisionGrantV3{}, err
	}
	var out contracts.DecisionGrantV3
	if err := out.UnmarshalJSON(raw); err != nil {
		return contracts.DecisionGrantV3{}, err
	}
	return out, nil
}

func (i *Issuer) issueV3With(ctx context.Context, s Step, p parts) (contracts.DecisionGrantV3, error) {
	v2, err := buildV2(s, p, s.Slot)
	if err != nil {
		return contracts.DecisionGrantV3{}, err
	}
	g, err := v3Of(v2)
	if err != nil {
		return contracts.DecisionGrantV3{}, fmt.Errorf("%w: %v", ErrStep, err)
	}
	canon, err := canonicalOf(g)
	if err != nil {
		return contracts.DecisionGrantV3{}, fmt.Errorf("%w: %v", ErrStep, err)
	}
	sig, err := i.signer.Sign(ctx, crypto.DigestSigningMessage(crypto.GrantLabelV2, canon))
	if err != nil {
		return contracts.DecisionGrantV3{}, fmt.Errorf("grants: sign: %w", err)
	}
	g.Sig = contracts.CommonV3Sig{KeyId: i.signer.KeyID(), Value: sig}
	raw, err := json.Marshal(g)
	if err != nil {
		return contracts.DecisionGrantV3{}, fmt.Errorf("grants: %w", err)
	}
	var checked contracts.DecisionGrantV3
	if err := json.Unmarshal(raw, &checked); err != nil {
		return contracts.DecisionGrantV3{}, fmt.Errorf("%w: %v", ErrStep, err)
	}
	return g, nil
}

// VerifyGrantV3 checks the signature of a decision-grant.v3: the key ID must be an ACTIVE key of Trust, the signature Ed25519 over the digest message of the grant's canonical form without sig, and the
// body must name the tenant it carries. The version must be major 3 exactly (digits, a dot, digits), so a document of another major, or one that only looks like major 3, is ErrSignature, and a
// signature over the full form never verifies here.
func (v *Verifier) VerifyGrantV3(g contracts.DecisionGrantV3) error {
	if kind, ok := sigverify.KindForVersion(sigverify.FamilyGrant, g.SchemaVersion); !ok || kind != sigverify.GrantV2Digest || !hasMajor(g.SchemaVersion, "3.") {
		return ErrSignature
	}
	canon, err := canonicalOf(g)
	if err != nil {
		return ErrSignature
	}
	return v.authorise(sigverify.GrantV2Digest, string(g.TenantId), contracts.CommonV1Sig(g.Sig), canon)
}
