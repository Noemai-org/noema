package trustpg2_test

// TRU-RELEASE-2c, A2138 (4) (REQ-TRU-009, REQ-SEC-001, REQ-AUD-001; INV-12): an approval token from the identity provider may carry either signature form, and both forms are one token with one once-only id.
// So when one form has approved a request, the OTHER form of the same token on another request is REFUSED AS A REPLAY (EL on #1839, P2 1): the unique index on the id is the single-use check, never the
// signature bytes. The tokens are verified by the real approval verifier; the answers are stored by the real store on a real database. Keys and tokens are SYNTHETIC, made in the test.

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

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/approval"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

var twinEpoch = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

func twinB64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func TestTheHighSTwinOfASpentApprovalTokenOnAnotherRequestIsRefusedAsAReplay(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{"k1": &key.PublicKey}, Issuer: "x-issuer", MaxLifetime: 5 * time.Minute, Skew: 30 * time.Second, Clock: clock.NewManual(twinEpoch)})
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": "k1", "typ": "JWT"})
	cb, _ := json.Marshal(map[string]any{"iss": "x-issuer", "aud": "approver", "sub": "apr_1", "tenant_id": "ten_aa", "jti": "jti_twin_ap", "iat": twinEpoch.Unix(), "exp": twinEpoch.Add(5 * time.Minute).Unix(),
		"auth_time": twinEpoch.Add(-time.Minute).Unix(), "amr": []string{"pwd", "hwk"}, "binding_hash": "sha256:aa", "decision_id": "dec_1", "packet_hash": "sha256:bb"})
	signing := twinB64(hb) + "." + twinB64(cb)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	n := elliptic.P256().Params().N
	low := s
	if s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		low = new(big.Int).Sub(n, s)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	low.FillBytes(sig[32:])
	tok := signing + "." + twinB64(sig)
	high := make([]byte, 64)
	copy(high, sig[:32])
	new(big.Int).Sub(n, low).FillBytes(high[32:])
	twin := signing + "." + twinB64(high)
	if strings.EqualFold(twin, tok) {
		t.Fatal("the twin is the token")
	}
	first, err := v.Verify(tok)
	if err != nil {
		t.Fatalf("the low-S token: %v", err)
	}
	second, err := v.Verify(twin)
	if err != nil {
		t.Fatalf("the high-S twin: %v", err)
	}
	if first.JTI == "" || first.JTI != second.JTI {
		t.Fatalf("the once-only ids are %q and %q, want one", first.JTI, second.JTI)
	}

	w := newReqWorld(t)
	one, err := w.a.Open(reqCtx(t), w.newReq("sha256:e1", time.Hour, ""))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, one)
	in := trustpg2.AnswerInput{TenantID: "ten_aa", ApproverKind: "approver", RequestID: one, ApproverID: "prn_2", Roles: []string{"approver"}, Response: confirm.Accept, ApprovalJTI: first.JTI, Approval: w.approval(t, one)}
	if _, err := w.a.Answer(reqCtx(t), in); err != nil {
		t.Fatalf("the first spelling approves the request: %v", err)
	}
	other, err := w.a.Open(reqCtx(t), w.newReq("sha256:e2", time.Hour, one))
	if err != nil {
		t.Fatal(err)
	}
	w.packet(t, other)
	in.RequestID, in.ApprovalJTI, in.Approval = other, second.JTI, w.approval(t, other)
	if _, err := w.a.Answer(reqCtx(t), in); !errors.Is(err, trustpg2.ErrApprovalReplayed) {
		t.Fatalf("the high-S twin of a spent approval token on another request: %v, want ErrApprovalReplayed", err)
	}
	if got := w.rows(t, "confirmation_answer"); got != 1 {
		t.Errorf("%d answers, want 1: a replay records nothing", got)
	}
}
