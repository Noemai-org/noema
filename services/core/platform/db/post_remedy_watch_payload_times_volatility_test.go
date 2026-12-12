package db_test

// OUT-06 follow-up of noema#1508 (nit 1 of C1's read of 0067; REQ-VER-007; INV-21; migration 0069; SYNTHETIC): post_remedy_watch_payload_times casts a text to timestamptz, and PostgreSQL
// treats that cast as STABLE (it depends on the TimeZone setting). The function reads no clock and no table, but its label must be the honest one: a function labelled IMMUTABLE may be
// constant-folded or used in an index, and neither is safe for a cast that is not immutable.

import "testing"

func TestThePayloadTimesFunctionIsLabelledStableBecauseItsCastIsNotImmutable(t *testing.T) {
	w := newPRWWorld(t)
	var volatility string
	if err := w.admin.QueryRow(ctx(t), `SELECT provolatile::text FROM pg_proc WHERE pronamespace = 'public'::regnamespace AND proname = 'post_remedy_watch_payload_times' AND pronargs = 1`).Scan(&volatility); err != nil {
		t.Fatal(err)
	}
	if volatility != "s" {
		t.Fatalf("post_remedy_watch_payload_times is labelled %q, want \"s\" (STABLE)", volatility)
	}
}
