package modestore_test

// TRU-RELEASE-2c, A2138 (4) (REQ-TRU-017, REQ-SEC-001, REQ-AUD-001; INV-12): an operator token from the identity provider may carry either signature form. Both forms are one token with one once-only
// id, so when one of them has been spent the other is REFUSED AS A REPLAY: the single-use check is keyed on the id and never on the signature bytes (EL on #1839, P2 1). The tokens are verified by
// the real operator verifier and spent by the real store on a real database. Keys and tokens are SYNTHETIC, made in the test.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const twinKid, twinIssuer = "k1", "x-operator-idp" // SYNTHETIC

var twinEpoch = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

func twinB64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// twinMint signs claims with ES256 in the low-S spelling, as the identity provider may.
func twinMint(t *testing.T, key *ecdsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	hb, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": twinKid, "typ": "JWT"})
	cb, _ := json.Marshal(claims)
	signing := twinB64(hb) + "." + twinB64(cb)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	n := elliptic.P256().Params().N
	if s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		s = new(big.Int).Sub(n, s)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + twinB64(sig)
}

// twinOf is the same token with the other spelling of its signature (s becomes N minus s).
func twinOf(t *testing.T, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("signature: %v", err)
	}
	s := new(big.Int).SetBytes(sig[32:])
	new(big.Int).Sub(elliptic.P256().Params().N, s).FillBytes(sig[32:])
	return parts[0] + "." + parts[1] + "." + twinB64(sig)
}

func TestTheHighSTwinOfASpentOperatorTokenIsRefusedAsAReplay(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v, err := operator.NewVerifier(operator.Config{Keys: map[string]*ecdsa.PublicKey{twinKid: &key.PublicKey}, Issuer: twinIssuer, MaxLifetime: 10 * time.Minute, Skew: 30 * time.Second,
		Policy: operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}}, Clock: clock.NewManual(twinEpoch)})
	if err != nil {
		t.Fatal(err)
	}
	asked := contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: capID, ExpectedVersion: 0, ReadEnabled: true, WriteMode: "ASSISTED"}
	hash, err := operator.ActionHash(tenantA, asked)
	if err != nil {
		t.Fatal(err)
	}
	tok := twinMint(t, key, map[string]any{"iss": twinIssuer, "aud": "operator", "sub": "op_synthetic_1", "tenant_id": tenantA, "jti": "jti_twin_1", "iat": twinEpoch.Unix(),
		"exp": twinEpoch.Add(10 * time.Minute).Unix(), "auth_time": twinEpoch.Add(-time.Minute).Unix(), "amr": []string{"pwd", "hwk"}, "permissions": []string{"mode.change"}, "action_hash": hash})
	twin := twinOf(t, tok)
	if twin == tok {
		t.Fatal("the twin is the token")
	}
	first, err := v.Verify(tok, tenantA, asked)
	if err != nil {
		t.Fatalf("the low-S token: %v", err)
	}
	second, err := v.Verify(twin, tenantA, asked)
	if err != nil {
		t.Fatalf("the high-S twin: %v", err)
	}
	if first.Operator.TokenID != second.Operator.TokenID || first.Operator.TokenID != "jti_twin_1" {
		t.Fatalf("the once-only ids are %q and %q, want one: jti_twin_1", first.Operator.TokenID, second.Operator.TokenID)
	}
	w := newWorld(t)
	if _, err := w.set(t, first.Operator, req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatalf("the first spelling: %v", err)
	}
	events := len(w.events(tenantA, "CONFIG_CHANGED"))
	// a change that needs no step-up, so that only the replay can refuse it
	_, err = w.set(t, second.Operator, req(capID, 1, false, modes.WriteOff))
	if modes.CodeOf(err) != modes.CodeTokenReplayed || !errors.Is(err, modes.ErrRefused) {
		t.Fatalf("the high-S twin of a spent token: %v, want a refusal as a replay", err)
	}
	if got := w.rows(tenantA, capID); len(got) != 1 || len(w.events(tenantA, "CONFIG_CHANGED")) != events {
		t.Errorf("a replay wrote %+v, %d events", got, len(w.events(tenantA, "CONFIG_CHANGED"))-events)
	}
	if got := w.spent(t, tenantA); len(got) != 1 {
		t.Errorf("spent %v, want the one id", got)
	}
}
