package read_test

// UI-08 console health, the Record's two sections (REQ-UI-003, REQ-AUD-003, REQ-SEC-004; INV-12, A1903; health.record_verification, health.anchoring): the read gives the newest stored verification
// result of the login's own tenant, nil when none is stored (never a zero result), in the same read-only transaction as the rest of the screen. All data is SYNTHETIC.

import (
	"testing"
	"time"
)

func TestTheHealthReadCarriesTheNewestStoredVerificationOfTheLoginsOwnTenant(t *testing.T) { // REQ-AUD-005, INV-12
	w := newHealthWorld(t)
	h, err := w.console[tenantA].Health(ctx(t), w.clk, 50)
	if err != nil {
		t.Fatal(err)
	}
	if h.Verification != nil {
		t.Fatalf("nothing stored reads %+v, want nil (never a zero result)", h.Verification)
	}
	run := func(tenant, at, chain string, events int, anchor string, anchors, findings int, seq, newest string) {
		t.Helper()
		var s, n any
		if seq != "" {
			s, n = seq, newest
		}
		if _, err := w.admin.Exec(ctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
			VALUES ($1,$2::timestamptz,$3,$4,$5,$6,$7,$8::bigint,$9::timestamptz)`, tenant, at, chain, events, anchor, anchors, findings, s, n); err != nil {
			t.Fatal(err)
		}
	}
	run(tenantA, "2026-12-26T08:00:00Z", "BREAK", 90, "FINDINGS", 2, 1, "4", "2026-12-25T00:00:00Z")
	run(tenantA, "2026-12-25T08:00:00Z", "OK", 100, "OK", 3, 0, "7", "2026-12-24T00:00:00Z") // the newest by id, though stamped earlier
	run(tenantB, "2026-12-26T08:30:00Z", "ERROR", 0, "NOT_CHECKED", 0, 0, "", "")
	h, err = w.console[tenantA].Health(ctx(t), w.clk, 50)
	if err != nil {
		t.Fatal(err)
	}
	v := h.Verification
	if v == nil || v.Chain != "OK" || v.EventsChecked != 100 || v.Anchor != "OK" || v.AnchorsRead != 3 || v.Findings != 0 ||
		!v.VerifiedAt.Equal(time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)) || v.NewestMatchedAt == nil || !v.NewestMatchedAt.Equal(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("A reads %+v, want the newest by id: chain OK, 100 events, anchors OK 3, no findings", v)
	}
	b, err := w.console[tenantB].Health(ctx(t), w.clk, 50)
	if err != nil {
		t.Fatal(err)
	}
	if b.Verification == nil || b.Verification.Chain != "ERROR" || b.Verification.Anchor != "NOT_CHECKED" || b.Verification.NewestMatchedAt != nil {
		t.Errorf("B reads %+v, want its own ERROR result with no matched anchor", b.Verification)
	}
}
