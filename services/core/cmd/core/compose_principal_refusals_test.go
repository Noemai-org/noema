package main

// TRU-RELEASE-2c, A2135 (REQ-SEC-001, REQ-AUD-001; INV-12): the refusal sink writes through the refused session's own tenant and no other, and a tenant with no store is an error, not another tenant's chain.
// SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

type recordingRefuser struct {
	got      []trustpg2.PrincipalRefusedInput
	deadline bool
	err      error
}

func (r *recordingRefuser) NotePrincipalRefused(ctx context.Context, in trustpg2.PrincipalRefusedInput) error {
	_, r.deadline = ctx.Deadline()
	r.got = append(r.got, in)
	return r.err
}

func TestTheRefusalIsWrittenThroughTheRefusedTenantsStoreOnly(t *testing.T) {
	a, b := &recordingRefuser{}, &recordingRefuser{}
	sink := tenantRefusals{by: map[string]principalRefuser{"ten_aa": a, "ten_bb": b}, timeout: time.Second}
	r := session.PrincipalRefusal{TenantID: "ten_bb", AuthnRef: "ses_" + "0123456789abcdef" + "0123456789abcdef", Reason: session.PrincipalRefusalColon, IDDigest: "sha256:synthetic", CorrelationID: "corr_Edge01"}
	if err := sink.PrincipalRefused(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if len(a.got) != 0 || len(b.got) != 1 || b.got[0].TenantID != "ten_bb" || b.got[0].CorrelationID != "corr_Edge01" || !b.deadline {
		t.Fatalf("a %+v, b %+v, deadline %v", a.got, b.got, b.deadline)
	}
	r.TenantID = "ten_zz"
	if err := sink.PrincipalRefused(context.Background(), r); !errors.Is(err, ErrNoRefusalStore) {
		t.Fatalf("a tenant with no store: %v", err)
	}
	if len(a.got) != 0 || len(b.got) != 1 {
		t.Fatal("another tenant's store was used")
	}
}

func TestTheSinkIsOnlyBuiltWhereTheConfirmationRouteIs(t *testing.T) {
	if principalRefusalSink(Components{}) != nil {
		t.Error("a sink with no route")
	}
	if principalRefusalSink(Components{Confirmations: &confirmationRouteConfig{Requests: confirmationStores{"ten_aa": trustpg2.Requests{}}}}) != nil {
		t.Error("a sink with no timeout")
	}
	if principalRefusalSink(Components{Confirmations: &confirmationRouteConfig{Requests: confirmationStores{}, Timeout: time.Second}}) != nil {
		t.Error("a sink with no store")
	}
	if principalRefusalSink(Components{Confirmations: &confirmationRouteConfig{Requests: confirmationStores{"ten_aa": trustpg2.Requests{}}, Timeout: time.Second}}) == nil {
		t.Error("no sink where the route is built")
	}
}
