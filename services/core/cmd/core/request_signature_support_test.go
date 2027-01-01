package main

// A2276: a request row that a test seeds with a plain INSERT carries Trust's signature over its body, as the Writer's row does, so that the stores (which verify) take its answer. The body is rebuilt
// from the values the INSERT names, and the expiry is given as a time truncated to the microsecond the database keeps. SYNTHETIC keys.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

// requestSignature is the (signature, key ID) of the body of the request row a test inserts.
func requestSignature(t testing.TB, k *granttest.Keys, tenant, id, principal, requester, intent, binding, packet, capability, requirement string, expires time.Time) (string, string) {
	t.Helper()
	sig, err := grants.SignConfirmationRequestBody(context.Background(), k, grants.ConfirmationRequestBody{TenantID: tenant, PrincipalID: principal, RequesterID: requester, IntentID: intent, ConfirmationRequestID: id, BindingHash: binding, ApprovalPacketHash: packet, CapabilityID: capability,
		ApproverRequirement: requirement, ExpiresAt: grants.RequestExpiry(expires)})
	if err != nil {
		t.Fatalf("sign the seeded request: %v", err)
	}
	return sig.Value, sig.KeyId
}
