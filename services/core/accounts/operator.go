package accounts

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// OperatorTokenConfig is the Founder's values for the proof-to-operator exchange (R54). None has a default. The issuer is the name the operator verifier expects; the permissions are what each
// role may do as an operator; AMR maps the contract's sign-in methods to the words the operator policy allows; only the origins named here may exchange.
type OperatorTokenConfig struct {
	Issuer         string
	Lifetime       time.Duration
	Permissions    map[Role][]string
	AMR            map[string]string
	AllowedOrigins []Origin
}

// Validate refuses a config with any value missing.
func (c OperatorTokenConfig) Validate() error {
	switch {
	case c.Issuer == "" || c.Lifetime <= 0:
		return errors.New("accounts: the operator token's issuer and lifetime are Founder values with no default")
	case len(c.Permissions) == 0:
		return errors.New("accounts: the operator token's permissions by role are a Founder value with no default")
	case c.AMR["password"] == "" || c.AMR["second_factor"] == "":
		return errors.New("accounts: the operator token's AMR words for password and second_factor are required")
	case len(c.AllowedOrigins) == 0:
		return errors.New("accounts: the origins that may exchange a proof are a Founder value with no default")
	}
	return nil
}

// ExchangeRequest is a session and a fresh sign-in proof bound to the action hash of one operator act.
type ExchangeRequest struct {
	Token  string
	Origin Origin
	Proof  contracts.FreshSignInProofV1
}

// OperatorToken is a minted token and when it ends.
type OperatorToken struct {
	Token     string
	ExpiresAt time.Time
}

// OperatorToken exchanges a fresh sign-in proof for a decision-bound step-up token (R54). The token is a compact JWS signed under the accounts key (alg EdDSA, kid the accounts key ID) with
// the claim names of trust/operator: its action_hash is the proof's, its jti is the proof's ID (so the operator side spends it once too), its auth_time is when the person signed in again,
// its permissions come from the roles of the session and nothing else. The operator verifier, not this service, decides whether it trusts this key, and only for sandbox tenants. The proof is
// spent here, after every check that does not spend it, so a refused exchange does not burn it. Accounts never decides the act and never sees it: only its hash.
func (s *Service) OperatorToken(ctx context.Context, r ExchangeRequest) (OperatorToken, error) {
	cfg := s.d.Operator
	if cfg == nil || !slices.Contains(cfg.AllowedOrigins, r.Origin) {
		return OperatorToken{}, ErrRefused
	}
	rec, err := s.live(ctx, r.Token, r.Origin)
	if err != nil {
		return OperatorToken{}, err
	}
	var perms []string
	for _, role := range rec.Roles {
		for _, p := range cfg.Permissions[role] {
			if !slices.Contains(perms, p) {
				perms = append(perms, p)
			}
		}
	}
	if len(perms) == 0 || !actionHashRe.MatchString(string(r.Proof.ActionHash)) {
		return OperatorToken{}, ErrRefused
	}
	amr := make([]string, 0, len(r.Proof.AuthMethods))
	for _, m := range r.Proof.AuthMethods {
		word := cfg.AMR[string(m)]
		if word == "" {
			return OperatorToken{}, ErrRefused
		}
		amr = append(amr, word)
	}
	authTime, err := time.Parse(time.RFC3339, string(r.Proof.IssuedAt))
	if err != nil {
		return OperatorToken{}, ErrRefused
	}
	if err := s.VerifyProof(ctx, r.Proof, ProofCheck{SessionID: rec.ID, Origin: r.Origin, ActionHash: string(r.Proof.ActionHash)}); err != nil {
		return OperatorToken{}, err
	}
	now := s.d.Clock.Now()
	exp := now.Add(cfg.Lifetime)
	header, err := json.Marshal(map[string]string{"alg": "EdDSA", "kid": s.d.Signer.KeyID()})
	if err != nil {
		return OperatorToken{}, fmt.Errorf("accounts: operator token: %w", err)
	}
	claims, err := json.Marshal(map[string]any{"iss": cfg.Issuer, "aud": "operator", "sub": rec.AccountID, "tenant_id": rec.WorkspaceID, "jti": r.Proof.ProofId, "iat": now.Unix(), "exp": exp.Unix(),
		"auth_time": authTime.Unix(), "amr": amr, "permissions": perms, "action_hash": string(r.Proof.ActionHash)})
	if err != nil {
		return OperatorToken{}, fmt.Errorf("accounts: operator token: %w", err)
	}
	enc := base64.RawURLEncoding
	input := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sigHex, err := s.d.Signer.Sign(ctx, []byte(input))
	if err != nil {
		return OperatorToken{}, fmt.Errorf("accounts: sign: %w", err)
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil {
		return OperatorToken{}, fmt.Errorf("accounts: sign: %w", err)
	}
	s.event("operator_token_minted", rec.AccountID, "")
	return OperatorToken{Token: input + "." + enc.EncodeToString(sig), ExpiresAt: exp}, nil
}
