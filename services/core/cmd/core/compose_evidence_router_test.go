package main

// A1000, A935 (INV-12): the Evidence port is one adapter per tenant. A read goes to the adapter of the session's tenant and to no other; a tenant with none, or a nil entry, is refused with
// ErrNoEvidenceForTenant and nothing is asked of any adapter. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

type recordingEvidence struct {
	ref   orchestrator.EvidenceRef
	err   error
	calls []string
}

func (r *recordingEvidence) Read(_ context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	r.calls = append(r.calls, s.TenantID+"/"+intentRef)
	return r.ref, r.err
}

func TestAReadGoesToTheAdapterOfTheSessionsTenantOnly(t *testing.T) { // INV-12
	a, b := &recordingEvidence{ref: orchestrator.EvidenceRef{SnapshotID: "snap_a"}}, &recordingEvidence{ref: orchestrator.EvidenceRef{SnapshotID: "snap_b"}}
	te := tenantEvidence{"ten_a": a, "ten_b": b}
	got, err := te.Read(context.Background(), orchestrator.Session{TenantID: "ten_b"}, "int_1@1")
	if err != nil || got.SnapshotID != "snap_b" {
		t.Fatalf("got %+v, %v; want ten_b's snapshot", got, err)
	}
	if len(a.calls) != 0 || len(b.calls) != 1 || b.calls[0] != "ten_b/int_1@1" {
		t.Errorf("ten_a asked %v, ten_b asked %v", a.calls, b.calls)
	}
}

func TestATenantWithNoAdapterOrANilOneIsRefusedAndNoOtherAdapterIsAsked(t *testing.T) { // INV-12
	a := &recordingEvidence{}
	te := tenantEvidence{"ten_a": a, "ten_nil": nil}
	for _, tenant := range []string{"ten_x", "ten_nil", ""} {
		if _, err := te.Read(context.Background(), orchestrator.Session{TenantID: tenant}, "int_1@1"); !errors.Is(err, ErrNoEvidenceForTenant) {
			t.Errorf("tenant %q: err %v; want ErrNoEvidenceForTenant", tenant, err)
		}
	}
	if len(a.calls) != 0 {
		t.Errorf("ten_a's adapter was asked %v for another tenant", a.calls)
	}
	if _, err := (tenantEvidence(nil)).Read(context.Background(), orchestrator.Session{TenantID: "ten_a"}, "x"); !errors.Is(err, ErrNoEvidenceForTenant) {
		t.Errorf("a nil router: err %v", err)
	}
}

func TestAnAdaptersErrorIsReturnedAsItIs(t *testing.T) { // AGENT-13: the router adds no text of its own
	boom := errors.New("boom")
	te := tenantEvidence{"ten_a": &recordingEvidence{err: boom}}
	if _, err := te.Read(context.Background(), orchestrator.Session{TenantID: "ten_a"}, "x"); !errors.Is(err, boom) {
		t.Errorf("err %v; want the adapter's own", err)
	}
}
