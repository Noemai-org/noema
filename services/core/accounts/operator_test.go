package accounts_test

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
)

// R54: the proof-to-operator exchange. A fresh sign-in proof of the person's own session, bound to the action hash of one operator act, is exchanged once for a short-lived operator token
// signed under the accounts key, with the claim names of trust/operator. The values below are test inputs, never defaults (AGENT-16).
func operatorConfig() accounts.OperatorTokenConfig {
	return accounts.OperatorTokenConfig{
		Issuer: "https://accounts.example.invalid", Lifetime: 5 * time.Minute,
		Permissions:    map[accounts.Role][]string{accounts.RoleAdministrator: {"brake.clear", "mode.change"}},
		AMR:            map[string]string{"password": "pwd", "second_factor": "otp"},
		AllowedOrigins: []accounts.Origin{accounts.OriginDeveloper},
	}
}

func operatorKit(t *testing.T, cfg *accounts.OperatorTokenConfig) (*kit, accounts.Issued) {
	t.Helper()
	k, _ := with(t, func(d *accounts.Deps) { d.Operator = cfg })
	a := k.Store.Accounts[AccountID]
	a.Roles = []accounts.Role{accounts.RoleAdministrator}
	k.Store.Accounts[AccountID] = a
	is, err := k.Service.SignIn(context.Background(), accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginDeveloper})
	if err != nil {
		t.Fatal(err)
	}
	return k, is
}

func exchange(t *testing.T, k *kit, is accounts.Issued, action string) accounts.ExchangeRequest {
	t.Helper()
	p, err := k.Service.FreshSignIn(context.Background(), accounts.FreshRequest{Token: is.Token, Origin: accounts.OriginDeveloper, Password: Password, Code: SecondCode, ActionHash: action})
	if err != nil {
		t.Fatalf("fresh: %v", err)
	}
	return accounts.ExchangeRequest{Token: is.Token, Origin: accounts.OriginDeveloper, Proof: p}
}

func parts(t *testing.T, tok string) (header, claims map[string]any, signingInput string, sig []byte) {
	t.Helper()
	p := strings.Split(tok, ".")
	if len(p) != 3 {
		t.Fatalf("token: %q", tok)
	}
	dec := base64.RawURLEncoding.Strict()
	hb, _ := dec.DecodeString(p[0])
	cb, _ := dec.DecodeString(p[1])
	sig, err := dec.DecodeString(p[2])
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(hb, &header)
	_ = json.Unmarshal(cb, &claims)
	return header, claims, p[0] + "." + p[1], sig
}

func TestTheProofIsExchangedOnceForAnOperatorTokenWithTheOperatorClaims(t *testing.T) {
	cfg := operatorConfig()
	k, is := operatorKit(t, &cfg)
	req := exchange(t, k, is, ActionHash)
	got, err := k.Service.OperatorToken(context.Background(), req)
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	h, c, input, sig := parts(t, got.Token)
	if len(h) != 2 || h["alg"] != "EdDSA" || h["kid"] != accountsKey {
		t.Fatalf("header: %v", h)
	}
	if !ed25519.Verify(k.Public, []byte(input), sig) {
		t.Fatal("the token is not signed under the accounts key")
	}
	want := map[string]any{"iss": cfg.Issuer, "aud": "operator", "sub": AccountID, "tenant_id": Workspace, "jti": req.Proof.ProofId, "action_hash": ActionHash}
	for k, v := range want {
		if c[k] != v {
			t.Errorf("claim %s = %v, want %v", k, c[k], v)
		}
	}
	iat, exp := int64(c["iat"].(float64)), int64(c["exp"].(float64))
	if iat != Start.Unix() || exp-iat != int64(cfg.Lifetime.Seconds()) {
		t.Errorf("iat %d exp %d", iat, exp)
	}
	if auth := int64(c["auth_time"].(float64)); auth != Start.Unix() {
		t.Errorf("auth_time %d is not the proof's issue time", auth)
	}
	if amr, _ := json.Marshal(c["amr"]); string(amr) != `["pwd","otp"]` {
		t.Errorf("amr %s", amr)
	}
	if p, _ := json.Marshal(c["permissions"]); string(p) != `["brake.clear","mode.change"]` {
		t.Errorf("permissions %s", p)
	}
	if !got.ExpiresAt.Equal(Start.Add(cfg.Lifetime)) {
		t.Errorf("expires %v", got.ExpiresAt)
	}
	if strings.Contains(got.Token, hex.EncodeToString(k.Public)) {
		t.Error("a key is in the token")
	}
	if _, err := k.Service.OperatorToken(context.Background(), req); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("the proof was exchanged twice: %v", err)
	}
}

func TestTheExchangeRefusesWithoutConfigAnAllowedOriginOrAProofOfTheSession(t *testing.T) {
	ctx := context.Background()
	cfg := operatorConfig()
	k, is := operatorKit(t, &cfg)
	good := exchange(t, k, is, ActionHash)

	k0, is0 := operatorKit(t, nil)
	if _, err := k0.Service.OperatorToken(ctx, exchange(t, k0, is0, ActionHash)); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("no operator config: %v", err)
	}
	bad := good
	bad.Proof.AccountId = "acc_01JTESTOTHER0000000000000B"
	if _, err := k.Service.OperatorToken(ctx, bad); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a proof of another account (its signature no longer holds): %v", err)
	}
	bad = good
	bad.Origin = accounts.OriginConsole
	if _, err := k.Service.OperatorToken(ctx, bad); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an origin the Founder did not allow: %v", err)
	}
	bad = good
	bad.Token = "another-token"
	if _, err := k.Service.OperatorToken(ctx, bad); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("no session: %v", err)
	}
	if _, err := k.Service.OperatorToken(ctx, good); err != nil {
		t.Fatalf("a refused exchange must not burn the proof: %v", err)
	}
}

func TestARoleWithNoPermissionsGetsNoToken(t *testing.T) {
	cfg := operatorConfig()
	k, _ := with(t, func(d *accounts.Deps) { d.Operator = &cfg })
	is, err := k.Service.SignIn(context.Background(), accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginDeveloper}) // ops and approver roles
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Service.OperatorToken(context.Background(), exchange(t, k, is, ActionHash)); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a non-administrator got an operator token: %v", err)
	}
}

func TestTheOperatorConfigHasNoDefaults(t *testing.T) {
	for name, edit := range map[string]func(*accounts.OperatorTokenConfig){
		"issuer": func(c *accounts.OperatorTokenConfig) { c.Issuer = "" }, "lifetime": func(c *accounts.OperatorTokenConfig) { c.Lifetime = 0 },
		"permissions": func(c *accounts.OperatorTokenConfig) { c.Permissions = nil }, "amr": func(c *accounts.OperatorTokenConfig) { c.AMR = map[string]string{"password": "pwd"} },
		"origins": func(c *accounts.OperatorTokenConfig) { c.AllowedOrigins = nil },
	} {
		c := operatorConfig()
		edit(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := operatorConfig().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestAnOriginTheFounderDidNotAllowCannotExchangeEvenWithItsOwnSessionAndProof(t *testing.T) {
	cfg := operatorConfig()
	k, _ := with(t, func(d *accounts.Deps) { d.Operator = &cfg })
	a := k.Store.Accounts[AccountID]
	a.Roles = []accounts.Role{accounts.RoleAdministrator}
	k.Store.Accounts[AccountID] = a
	is, err := k.Service.SignIn(context.Background(), accounts.SignInRequest{Email: Email, Password: Password, Code: SecondCode, Origin: accounts.OriginConsole})
	if err != nil {
		t.Fatal(err)
	}
	p, err := k.Service.FreshSignIn(context.Background(), accounts.FreshRequest{Token: is.Token, Origin: accounts.OriginConsole, Password: Password, Code: SecondCode, ActionHash: ActionHash})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Service.OperatorToken(context.Background(), accounts.ExchangeRequest{Token: is.Token, Origin: accounts.OriginConsole, Proof: p}); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("console was not an allowed origin: %v", err)
	}
}

func TestTheTokenCarriesTheHashTheProofWasBoundTo(t *testing.T) {
	cfg := operatorConfig()
	k, is := operatorKit(t, &cfg)
	got, err := k.Service.OperatorToken(context.Background(), exchange(t, k, is, OtherHash))
	if err != nil {
		t.Fatal(err)
	}
	if _, c, _, _ := parts(t, got.Token); c["action_hash"] != OtherHash {
		t.Fatalf("action_hash %v", c["action_hash"])
	}
}
