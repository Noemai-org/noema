package accounts

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// ProofLabel is the label of the proof's signature: the signed bytes are the label, a 0x00 byte, then the JCS form of the proof without its signature.
const ProofLabel = "noema/fresh-sign-in-proof/v1"

// FreshRequest asks for a proof that the person signed in again for one action. The session token comes from the cookie, and the origin from the route.
type FreshRequest struct {
	Token      string
	Origin     Origin
	Password   string
	Code       string
	ActionHash string
	// Source is the caller's network source, set by the route; failed attempts are counted for one account and one source.
	Source string
}

// ProofCheck is what the caller expects the proof to be bound to: its own session, its own origin and the one action it is about to do.
type ProofCheck struct {
	SessionID  string
	Origin     Origin
	ActionHash string
}

// FreshSignIn checks the password again (and the second factor, for an enrolled account) on a live session and issues a signed, single-use proof bound to that
// session, that origin and that one action hash. The service signs who the person is and which action; it never decides anything about the action.
func (s *Service) FreshSignIn(ctx context.Context, r FreshRequest) (contracts.FreshSignInProofV1, error) {
	if !actionHashRe.MatchString(r.ActionHash) || !s.lengthsOK("", r.Password) {
		return contracts.FreshSignInProofV1{}, ErrRefused
	}
	rec, err := s.live(ctx, r.Token, r.Origin)
	if err != nil {
		return contracts.FreshSignInProofV1{}, err
	}
	now := s.d.Clock.Now()
	acc, found, err := s.d.Accounts.ByID(ctx, rec.AccountID)
	if err != nil {
		return contracts.FreshSignInProofV1{}, fmt.Errorf("accounts: read: %w", err)
	}
	methods, ok, err := s.authenticate(ctx, acc, found, hashToken(r.Source), r.Password, r.Code, now)
	if err != nil {
		return contracts.FreshSignInProofV1{}, err
	}
	if !ok {
		return contracts.FreshSignInProofV1{}, ErrRefused
	}
	id, err := s.d.IDs.ID("fsp")
	if err != nil {
		return contracts.FreshSignInProofV1{}, fmt.Errorf("accounts: id: %w", err)
	}
	p := contracts.FreshSignInProofV1{SchemaVersion: contracts.FreshSignInProofV1SchemaVersion10, ProofId: id, AccountId: rec.AccountID,
		WorkspaceId: contracts.CommonV2TenantId(rec.WorkspaceID), SessionId: contracts.CommonV2SessionId(rec.ID), Origin: contracts.FreshSignInProofV1Origin(rec.Origin),
		ActionHash: contracts.CommonV2Hash(r.ActionHash), AuthMethods: methods, Source: "noema_account", SingleUse: true, IssuedAt: stamp(now),
		ExpiresAt: stamp(now.Add(s.d.Settings.ProofLifetime))}
	msg, err := proofMessage(p)
	if err != nil {
		return contracts.FreshSignInProofV1{}, err
	}
	sig, err := s.d.Signer.Sign(ctx, msg)
	if err != nil {
		return contracts.FreshSignInProofV1{}, fmt.Errorf("accounts: sign: %w", err)
	}
	p.Signature = contracts.FreshSignInProofV1Signature{KeyId: s.d.Signer.KeyID(), Value: sig}
	return p, nil
}

// proofMessage is the bytes the signature covers: the label, 0x00, and the JCS form of the proof without its signature.
func proofMessage(p contracts.FreshSignInProofV1) ([]byte, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("accounts: proof: %w", err)
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("accounts: proof: %w", err)
	}
	delete(body, "signature")
	canon, err := crypto.CanonicalJSON(body)
	if err != nil {
		return nil, fmt.Errorf("accounts: proof: %w", err)
	}
	return crypto.SigningMessage(ProofLabel, canon), nil
}

// VerifyProof checks a proof against what the caller expects and uses it up. Every refusal is ErrRefused. It checks everything before it spends, so a proof presented
// for the wrong action is refused and not burned by the check (E24).
func (s *Service) VerifyProof(ctx context.Context, p contracts.FreshSignInProofV1, c ProofCheck) error {
	pub, known := s.d.ProofKeys[p.Signature.KeyId]
	if !known || !accountsKeyID.MatchString(p.Signature.KeyId) || !p.SingleUse || p.Source != "noema_account" || p.SchemaVersion != contracts.FreshSignInProofV1SchemaVersion10 {
		return ErrRefused
	}
	msg, err := proofMessage(p)
	if err != nil {
		return ErrRefused
	}
	sig, err := hex.DecodeString(p.Signature.Value)
	if err != nil || !ed25519.Verify(pub, msg, sig) {
		return ErrRefused
	}
	if !c.Origin.valid() || string(p.SessionId) != c.SessionID || string(p.Origin) != string(c.Origin) || c.ActionHash == "" || string(p.ActionHash) != c.ActionHash {
		return ErrRefused
	}
	sess, found, err := s.d.Sessions.SessionByID(ctx, c.SessionID)
	if err != nil {
		return fmt.Errorf("accounts: session: %w", err)
	}
	if !found || sess.Revoked || !s.d.Clock.Now().Before(sess.ExpiresAt) || sess.Origin != c.Origin || sess.AccountID != p.AccountId {
		return ErrRefused
	}
	issued, err1 := time.Parse(time.RFC3339, string(p.IssuedAt))
	expires, err2 := time.Parse(time.RFC3339, string(p.ExpiresAt))
	now := s.d.Clock.Now()
	if err1 != nil || err2 != nil || now.Before(issued) || !now.Before(expires) {
		return ErrRefused
	}
	first, err := s.d.Spent.Spend(ctx, p.ProofId, string(p.WorkspaceId), now)
	if err != nil {
		return fmt.Errorf("accounts: spend: %w", err)
	}
	if !first {
		return ErrRefused
	}
	return nil
}
