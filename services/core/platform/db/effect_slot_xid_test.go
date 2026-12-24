package db_test

// EXE-14 (REQ-EXE-009; INV-31, INV-37, AGENT-08), ruling A1006 of the Architect and A920 (REQ-SEC-004): the same-transaction check of `effect_slot_reserve` and `effect_slot_release` compared
// `grant_spend.xmin` with `pg_current_xact_id()::text::xid`. `pg_current_xact_id()` is an xid8: 64 bits, the epoch in the high 32. Cast through text to `xid` it raises "value out of range for type
// xid" as soon as the counter passes 2^32 - 1, so every reserve and every release would then refuse (fail closed, and every governed write stops). The direct cast `xid8::xid` keeps the low 32
// bits, which is what `xmin` holds. 0049 is merged and never edited; migration 0060 replaces the two functions. SYNTHETIC data only.
//
// Honest labels. TestEffectSlotFunctionsDoNotCastTheTransactionIdThroughText is the red of this change: it fails on a database migrated to 0049 and passes with 0060. The Postgres-semantics test
// documents the server's behaviour and passes either way. The non-superuser test is C1's finding 1 on noema#1364: it covers the effect slot's functions applied and used by the deployment's
// migration login, which is not a superuser; on 0049 it passes too, because no counter is near 2^32 in a test database, so it is a regression guard and not a red.

import (
	"strings"
	"testing"
)

func TestEffectSlotFunctionsDoNotCastTheTransactionIdThroughText(t *testing.T) {
	admin, _ := migratedDSN(t)
	for _, fn := range []string{"effect_slot_reserve(text, text, text, text, text)", "effect_slot_release(text, integer, text, text, text)"} {
		var def string
		if err := admin.QueryRow(ctx(t), `SELECT pg_get_functiondef($1::regprocedure)`, fn).Scan(&def); err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if strings.Contains(def, "::text::xid") {
			t.Errorf("%s still casts the transaction id through text (A1006): it fails once the transaction counter passes 2^32 - 1", fn)
		}
		if !strings.Contains(def, "pg_current_xact_id()::pg_catalog.xid") {
			t.Errorf("%s does not compare xmin with the direct cast pg_current_xact_id()::pg_catalog.xid", fn)
		}
	}
}

func TestPostgresKeepsTheLowBitsOfATransactionIdOnTheDirectCastAndRefusesTheTextCast(t *testing.T) {
	admin, _ := migratedDSN(t)
	for _, c := range []struct {
		xid8 string
		want int64
	}{{"4294967295", 4294967295}, {"4294967296", 0}, {"4294967297", 1}, {"18446744073709551615", 4294967295}} {
		var got int64
		if err := admin.QueryRow(ctx(t), `SELECT ($1::text::xid8)::pg_catalog.xid::text::bigint`, c.xid8).Scan(&got); err != nil || got != c.want {
			t.Errorf("xid8 %s on the direct cast: %d, %v; want %d", c.xid8, got, err, c.want)
		}
	}
	_, err := admin.Exec(ctx(t), `SELECT ('4294967296'::xid8)::text::xid`)
	wantCode(t, err, "22003", "the cast of an xid8 past 2^32 - 1 through text")
}

func TestEffectSlotReservesAndReleasesAsTheNonSuperuserMigrationLogin(t *testing.T) {
	admin, _ := emitterMigrator(t)
	w := newSlotWorldOn(t, admin, admin.Config().ConnString())
	slotInUnknown(t, w, "slot_1")
	w.newDecision(t, "dec_old", "grt_old")
	if err := w.finding(w.outA, t, "fnd_1", "slot_1", 1); err != nil {
		t.Fatalf("Outcome records the finding: %v", err)
	}
	w.newDecisionRef(t, "dec_new", "grt_new", "slot_1", 1, "fnd_1")
	if err := w.release(w.execA, t, "slot_1", 1, "grt_new", "dec_new", "fnd_1"); err != nil {
		t.Fatalf("release in the spend transaction of a new grant, functions owned by the non-superuser migration login: %v", err)
	}
	r, err := w.reserve(t, w.execA, "slot_1", refCap, "lk_9", "grt_7", "dec_new")
	if err != nil || r != (slotResult{2, "RESERVED", false, "RESERVED"}) {
		t.Fatalf("after a release the epoch advances: %+v %v", r, err)
	}
	var owner string
	if err := admin.QueryRow(ctx(t), `SELECT pg_get_userbyid(proowner) FROM pg_proc WHERE oid = 'effect_slot_reserve(text, text, text, text, text)'::regprocedure`).Scan(&owner); err != nil || !strings.HasPrefix(owner, "emmig_") {
		t.Fatalf("the function is owned by %q (%v); want the non-superuser migration login", owner, err)
	}
}
