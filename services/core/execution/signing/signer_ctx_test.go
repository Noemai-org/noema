package signing_test

// SEC-24 step 1 (A2013; REQ-SEC-005, REQ-AUD-006; INV-03; SoT §47.4; SYNTHETIC keys, AGENT-25). Written before Sign took a context: a call to a key service must carry the caller's deadline and
// cancellation (AGENTS §7), so the one Signer interface takes a ctx and every caller passes the one it holds. A cancelled context signs nothing.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
)

type ctxKey struct{}

// ctxSigner is a SYNTHETIC Signer that records the context it was called with and the number of calls.
type ctxSigner struct {
	id    string
	seen  *context.Context
	calls *int
}

func (c ctxSigner) KeyID() string     { return c.id }
func (c ctxSigner) Algorithm() string { return "ed25519" }
func (c ctxSigner) Sign(ctx context.Context, _ []byte) (string, error) {
	*c.calls++
	*c.seen = ctx
	return strings.Repeat("ab", 64), nil
}

// A2013: the caller's context reaches the Signer, through every signing function of the package.
func TestTheCallersContextReachesTheSigner(t *testing.T) {
	var seen context.Context
	var calls int
	s := ctxSigner{id: "core-execution.ed25519.1", seen: &seen, calls: &calls}
	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
	doc := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1"}
	canon := []byte(`{"a":"b"}`)
	for name, call := range map[string]func() error{
		"SignWith":    func() error { _, err := signing.SignWith(ctx, s, signing.ReceiptTag, doc); return err },
		"SignJCSWith": func() error { _, err := signing.SignJCSWith(ctx, s, signing.ReceiptTag, canon); return err },
	} {
		seen = nil
		if err := call(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if seen == nil || seen.Value(ctxKey{}) != "marker" {
			t.Errorf("%s did not pass the caller's context to the Signer", name)
		}
	}
	r := ringOf(t, "core-execution", 1)
	if _, _, _, err := r.SignReceipt(ctx, doc); err != nil {
		t.Fatal(err)
	}
}

// INV-03 (fail closed): a context that is already cancelled gives no signature and the Signer is never asked.
func TestACancelledContextSignsNothing(t *testing.T) {
	var seen context.Context
	var calls int
	s := ctxSigner{id: "core-execution.ed25519.1", seen: &seen, calls: &calls}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	doc := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1"}
	if _, err := signing.SignWith(ctx, s, signing.ReceiptTag, doc); !errors.Is(err, context.Canceled) {
		t.Fatalf("SignWith on a cancelled context: err=%v, want context.Canceled", err)
	}
	if calls != 0 {
		t.Fatalf("the Signer was called %d times on a cancelled context", calls)
	}
	r := ringOf(t, "core-execution", 1)
	if _, _, _, err := r.SignReceipt(ctx, doc); !errors.Is(err, context.Canceled) {
		t.Fatalf("SignReceipt on a cancelled context: err=%v", err)
	}
	if _, _, _, err := r.SignRecordEvent(ctx, map[string]any{"schema_version": "1.0"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("SignRecordEvent on a cancelled context: err=%v", err)
	}
}
