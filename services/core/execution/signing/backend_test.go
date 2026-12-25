package signing_test

// SEC-24, A2130 (REQ-SEC-005): the three ports Execution and Outcome sign through (a receipt, a verdict, a Record event) say whether their keys are in a managed key service, so the composition sets the
// digest form from the signer it actually composed, and from nothing else. A key-file Ring is never managed; a ServiceSigner is managed exactly when the signer it wraps is.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/signer"
)

type backendSigner struct{ backend string }

func (backendSigner) KeyID() string                                { return "core-execution.ed25519.1" }
func (backendSigner) Algorithm() string                            { return "ed25519" }
func (backendSigner) Sign(context.Context, []byte) (string, error) { return "", nil }
func (b backendSigner) Backend() string                            { return b.backend }

type noBackendSigner struct{ backendSigner }

func TestAServiceSignerIsManagedExactlyWhenTheSignerItWrapsIs(t *testing.T) {
	if !signer.HasManagedBackend(signing.ServiceSigner{S: backendSigner{backend: "managed"}}) {
		t.Fatal("a service signer over a managed signer does not read as managed")
	}
	if signer.HasManagedBackend(signing.ServiceSigner{S: backendSigner{backend: "file"}}) {
		t.Fatal("a service signer over another backend reads as managed")
	}
	if signer.HasManagedBackend(signing.ServiceSigner{S: struct{ signer.Signer }{}}) {
		t.Fatal("a service signer over a signer that says nothing reads as managed")
	}
	if signer.HasManagedBackend(signing.ServiceSigner{}) {
		t.Fatal("an empty service signer reads as managed")
	}
	if signer.HasManagedBackend(&signing.Ring{}) {
		t.Fatal("a key-file ring reads as managed")
	}
	_ = noBackendSigner{}
}
