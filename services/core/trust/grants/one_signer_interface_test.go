package grants_test

// SEC-21-2 (REQ-SEC-005; SoT §47.4; A1897 "do not create a second interface"). Trust, Execution and Outcome sign through one interface, platform/signer.Signer; grants.Signer is that
// interface and not a copy of it, so a key service written once serves every power.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func TestGrantsSignerIsThePlatformSigner(t *testing.T) {
	if reflect.TypeOf((*grants.Signer)(nil)).Elem() != reflect.TypeOf((*signer.Signer)(nil)).Elem() {
		t.Fatal("grants.Signer is not platform/signer.Signer: there are two signing interfaces")
	}
}
