package proposalgateway

// ING-01 release 2 (design v4.3 §5.3; A2068, A2214, A2215): the rig's agent signs a proposal under Noema's RFC 9421 profile, from RFC 9421 itself (§2.5, §3.1,
// §3.3.4, §4.1, §4.2) and RFC 9530 (§2), independently of the verifier. Every key, token, address and nonce is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// tPublicAddress stands for Noema's configured public address of the deployment (A2214). SYNTHETIC.
const tPublicAddress = "https://noema.synthetic.example"

// nonceDouble is the port double of one tenant's nonce memory (the Postgres memory is edge/agentnonce, tested on a real database): each pair once.
type nonceDouble struct {
	mu   sync.Mutex
	seen map[string]bool
	fail error
}

func (m *nonceDouble) Claim(_ context.Context, keyID, nonce string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	if m.seen[keyID+" "+nonce] {
		return proposalsig.ErrNonceUsed
	}
	m.seen[keyID+" "+nonce] = true
	return nil
}

// tenantVerifiers is the door's RFC 9421 check for the rig's one tenant, on a nonce double.
func tenantVerifiers(t testing.TB, clk clock.Clock, mem *nonceDouble) TenantVerifiers {
	t.Helper()
	v, err := proposalsig.NewVerifier(proposalsig.VerifierConfig{PublicAddress: tPublicAddress, FreshnessWindow: window, Skew: skew, Clock: clk, Nonces: mem})
	if err != nil {
		t.Fatal(err)
	}
	return TenantVerifiers{tTenant: v}
}

var nonceSeq struct {
	sync.Mutex
	n int
}

// freshNonce is a new SYNTHETIC nonce for each signature, in the contract's format (22 to 128 base64url characters).
func freshNonce() string {
	nonceSeq.Lock()
	defer nonceSeq.Unlock()
	nonceSeq.n++
	return fmt.Sprintf("bm9uY2Utc3ludGgtcmVsMi%010d", nonceSeq.n)
}

// signed9421 is a POST the agent signed under the profile with key k under kid, over this path, body and token, sent to the public address.
func (w *world) signed9421(k *ecdsa.PrivateKey, kid, path string, body []byte) Inbound {
	w.t.Helper()
	r, err := http.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	r.Host = strings.TrimPrefix(tPublicAddress, "https://")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+w.token)
	sum := sha256.Sum256(body)
	r.Header.Set("Content-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	created, expires := w.clk.Now().Unix(), w.clk.Now().Add(30*time.Second).Unix()
	components := []string{"@method", "@target-uri", "content-digest", "content-type", "authorization"}
	quoted := make([]string, len(components))
	var base strings.Builder
	for i, c := range components {
		quoted[i] = `"` + c + `"`
		val := r.Header.Get(c)
		switch c {
		case "@method":
			val = http.MethodPost
		case "@target-uri":
			val = tPublicAddress + path
		}
		fmt.Fprintf(&base, "%s: %s\n", quoted[i], val)
	}
	params := "(" + strings.Join(quoted, " ") + ")" + fmt.Sprintf(`;keyid="%s";created=%d;expires=%d;nonce="%s";tag="noema-agent-v1"`, kid, created, expires, freshNonce())
	base.WriteString(`"@signature-params": ` + params)
	r.Header.Set(proposalsig.SignatureInputHeader, "noema="+params)
	r.Header.Set(proposalsig.SignatureHeader, "noema=:"+base64.StdEncoding.EncodeToString(p256(w.t, k, []byte(base.String())))+":")
	return Inbound{Request: r, Agent: w.agent, Method: http.MethodPost, Path: path, Header: r.Header, Body: body}
}

// p256 is RFC 9421 §3.3.4: ECDSA P-256 over SHA-256 of the base, r and s as 32-byte big-endian integers, s in its low form.
func p256(t testing.TB, k *ecdsa.PrivateKey, base []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(base)
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	if half := new(big.Int).Rsh(elliptic.P256().Params().N, 1); s.Cmp(half) > 0 {
		s.Sub(elliptic.P256().Params().N, s)
	}
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out
}

// kidOf is the keyid an inbound request was signed under, as the door reads it: the profile's for a proposal, the legacy header's for a status read.
func kidOf(t testing.TB, in Inbound) string {
	t.Helper()
	if in.Method == http.MethodPost {
		kid, _, err := proposalsig.Peek(in.Header)
		if err != nil {
			t.Fatal(err)
		}
		return kid
	}
	p, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
	if err != nil {
		t.Fatal(err)
	}
	return p.Kid
}
