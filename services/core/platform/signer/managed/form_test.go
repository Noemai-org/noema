package managed

// SEC-24, A2130 (REQ-SEC-005): the managed signer declares what the writers read to choose the digest form: its backend and its configured message limit.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signer"
)

var (
	_ signer.Backended = (*Signer)(nil)
	_ signer.Limited   = (*Signer)(nil)
)

func TestTheManagedSignerDeclaresItsBackendAndItsLimit(t *testing.T) {
	r := newRig(t, nil)
	if !signer.IsManaged(r.s) {
		t.Fatal("the managed signer does not read as managed")
	}
	if r.s.MessageLimit() != settings().MaxMessageBytes {
		t.Fatalf("limit %d, configured %d", r.s.MessageLimit(), settings().MaxMessageBytes)
	}
	if !signer.DigestFormFor(r.s, 1) {
		t.Fatal("a managed signer must take the digest form even for a tiny message")
	}
}
