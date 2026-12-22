package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/testpg"
)

// SYNTHETIC. REQ-ENV-013, REQ-CAP-007, INV-31, INV-32, INV-33, INV-37: mock_record's behaviour behind the Action Connector contract, against a real PostgreSQL.

const recredit = "tel.cap.recredit_bundle_charge"

func key(i int) string { return fmt.Sprintf("idk_v1_%064x", i) }

func newStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	st, err := Open(ctx, testpg.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	return st
}

func params(subject string, amount any) map[string]any {
	return map[string]any{"subject": subject, "amount_minor": amount, "currency": "NGN"}
}

// request is a re-credit of the whole of the failed bundle BND-3001.
func request(i int, version string) ApplyRequest {
	return ApplyRequest{TenantID: "ten_synthetic01", Command: recredit, Params: params("BND-3001", 150000.0), IdempotencyKey: key(i), ExpectedVersion: version, SlotKey: "tel.bundle:BND-3001"}
}

func apply(t *testing.T, st *Store, r ApplyRequest) ApplyResult {
	t.Helper()
	res, err := st.Apply(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func effects(t *testing.T, st *Store) int {
	t.Helper()
	tr, err := st.Truth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(tr.Effects)
}

func TestARecreditMarksTheBundleAndIsReadBack(t *testing.T) {
	st := newStore(t)
	r := apply(t, st, request(1, "v1"))
	if r.Result != "APPLIED" || r.Effect == nil || r.Effect.Command != recredit || r.Effect.AppliedAt == "" {
		t.Fatalf("got %+v", r)
	}
	s, ok, err := st.ReadState(context.Background(), "bundle", "BND-3001")
	if err != nil || !ok || s.VersionToken != "v2" || s.AsOf == "" || len(s.Corrections) != 1 || s.Corrections[0].IdempotencyKey != key(1) {
		t.Fatalf("got %+v %v %v", s, ok, err)
	}
	if s.Facts["recredited_minor"] != 150000.0 || s.Facts["provisioning_status"] != "FAILED" {
		t.Fatalf("facts %v", s.Facts)
	}
}

func TestASubjectIsReadOnlyUnderItsOwnKind(t *testing.T) {
	st := newStore(t)
	for _, c := range []struct {
		kind, id string
		want     bool
	}{{"subscriber", "SUB-4001", true}, {"bundle", "BND-3001", true}, {"subscriber", "BND-3001", false}, {"bundle", "SUB-4001", false}, {"bundle", "BND-9999", false}} {
		if _, ok, err := st.ReadState(context.Background(), c.kind, c.id); err != nil || ok != c.want {
			t.Fatalf("%s %s: %v %v", c.kind, c.id, ok, err)
		}
	}
}

func TestOnlyAFailedBundleIsRecreditedAndNeverAboveItsCharge(t *testing.T) {
	st := newStore(t)
	for i, c := range []struct {
		subject, code string
		amount        any
		currency      string
	}{
		{"BND-3002", "ORIGINAL_EFFECT_CONFIRMED", 150000.0, "NGN"},
		{"BND-3003", "SUBJECT_NOT_ELIGIBLE", 150000.0, "NGN"},
		{"SUB-4001", "SUBJECT_NOT_ELIGIBLE", 150000.0, "NGN"},
		{"BND-9999", "SUBJECT_NOT_FOUND", 150000.0, "NGN"},
		{"BND-3001", "MAGNITUDE_EXCEEDS_BOUND", 150001.0, "NGN"},
		{"BND-3001", "PARAMETER_INVALID", 0.0, "NGN"},
		{"BND-3001", "PARAMETER_INVALID", -1.0, "NGN"},
		{"BND-3001", "PARAMETER_INVALID", "150000", "NGN"},
		{"BND-3001", "PARAMETER_INVALID", 150000.0, "USD"},
		{"BND-3001", "PARAMETER_INVALID", 150000.0, ""},
	} {
		r := request(i+1, "v1")
		r.Params = map[string]any{"subject": c.subject, "amount_minor": c.amount, "currency": c.currency}
		r.SlotKey = "tel.bundle:" + c.subject
		if got := apply(t, st, r); got.Result != "REFUSED" || got.Code != c.code {
			t.Fatalf("%s %v %s: got %+v, want %s", c.subject, c.amount, c.currency, got, c.code)
		}
	}
	extra := request(90, "v1")
	extra.Params["note"] = "SYNTHETIC"
	if got := apply(t, st, extra); got.Code != "PARAMETER_INVALID" {
		t.Fatalf("an undeclared parameter: %+v", got)
	}
	unknown := request(91, "v1")
	unknown.Command = "tel.cap.send_airtime"
	if got := apply(t, st, unknown); got.Code != "UNKNOWN_COMMAND" {
		t.Fatalf("%+v", got)
	}
	if n := effects(t, st); n != 0 {
		t.Fatalf("%d effects after refusals", n)
	}
}

func TestTheSameKeyAndPayloadIsADuplicateAndAnyChangeIsAConflict(t *testing.T) {
	st := newStore(t)
	first := apply(t, st, request(1, "v1"))
	again := apply(t, st, request(1, "v1"))
	if again.Result != "DUPLICATE" || again.Existing == nil || first.Effect == nil || *again.Existing != *first.Effect {
		t.Fatalf("got %+v", again)
	}
	otherTenant, otherAmount, otherSlot := request(1, "v1"), request(1, "v1"), request(1, "v1")
	otherTenant.TenantID = "ten_synthetic02"
	otherAmount.Params = params("BND-3001", 1.0)
	otherSlot.SlotKey = "tel.bundle:other"
	for name, r := range map[string]ApplyRequest{"tenant": otherTenant, "amount": otherAmount, "slot": otherSlot} {
		if got := apply(t, st, r); got.Result != "REFUSED" || got.Code != "IDEMPOTENCY_CONFLICT" {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	if n := effects(t, st); n != 1 {
		t.Fatalf("%d effects", n)
	}
}

// One remedy per original (INV-33): neither a new key, nor a new slot, nor a part amount buys a second re-credit.
func TestOneOriginalIsRecreditedOnce(t *testing.T) {
	st := newStore(t)
	part := request(1, "v1")
	part.Params = params("BND-3001", 1000.0)
	if got := apply(t, st, part); got.Result != "APPLIED" {
		t.Fatalf("%+v", got)
	}
	sameSlot, newSlot := request(2, "v2"), request(3, "v2")
	sameSlot.Params, newSlot.Params = params("BND-3001", 1000.0), params("BND-3001", 1000.0)
	newSlot.SlotKey = "tel.bundle:BND-3001.late"
	if got := apply(t, st, sameSlot); got.Code != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("%+v", got)
	}
	if got := apply(t, st, newSlot); got.Code != "ALREADY_CORRECTED" {
		t.Fatalf("%+v", got)
	}
	otherSubject := request(4, "v1")
	otherSubject.Params = params("BND-3004", 1000.0)
	if got := apply(t, st, otherSubject); got.Code != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("one slot, two originals: %+v", got)
	}
}

func TestAStaleVersionChangesNothingAndNamesTheCurrentOne(t *testing.T) {
	st := newStore(t)
	got := apply(t, st, request(1, "v7"))
	if got.Result != "VERSION_CONFLICT" || got.CurrentVersion != "v1" || effects(t, st) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestTheDatabaseRefusesASecondEffectAndAnyRewrite(t *testing.T) {
	st := newStore(t)
	apply(t, st, request(1, "v1"))
	insert := `INSERT INTO effects (idempotency_key, payload_hash, command, subject, slot_key, effect_ref, applied_at) VALUES `
	for name, q := range map[string]string{
		"second for the original": insert + `('k2','h','` + recredit + `','BND-3001','s2','e2','t')`,
		"second for the slot":     insert + `('k3','h','` + recredit + `','BND-3004','tel.bundle:BND-3001','e3','t')`,
		"update":                  `UPDATE effects SET subject = 'BND-3004'`,
		"delete":                  `DELETE FROM effects`,
		"truncate":                `TRUNCATE effects`,
		"delete a record":         `DELETE FROM records WHERE record_id = 'BND-3002'`,
	} {
		if _, err := st.pool.Exec(context.Background(), q); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

func TestManyCallersMakeOneEffect(t *testing.T) {
	st := newStore(t)
	var wg sync.WaitGroup
	results := make(chan string, 40)
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			n := 1 // half share one key, half bring their own
			if i%2 == 1 {
				n = 100 + i
			}
			res, err := st.Apply(context.Background(), request(n, "v1"))
			if err != nil {
				results <- "error " + err.Error()
				return
			}
			results <- res.Result + " " + res.Code
		}(i)
	}
	wg.Wait()
	close(results)
	applied := 0
	for r := range results {
		if strings.HasPrefix(r, "error") {
			t.Fatal(r)
		}
		if strings.HasPrefix(r, "APPLIED") {
			applied++
		}
	}
	if applied != 1 || effects(t, st) != 1 {
		t.Fatalf("applied %d, effects %d", applied, effects(t, st))
	}
}

// INV-37: while an apply of the key is still running, its absence is not authoritative.
func TestAbsenceIsNotAuthoritativeWhileTheKeyIsInFlight(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	hold, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }() // releases the row if the test fails first
	if _, err := hold.Exec(ctx, `SELECT 1 FROM records WHERE record_id = 'BND-3001' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	done := make(chan ApplyResult, 1)
	go func() {
		res, _ := st.Apply(ctx, request(1, "v1")) // takes the key's lock, then waits for the record
		done <- res
	}()
	waitForBlockedApply(t, st)
	for i := 0; i < 2; i++ {
		f, err := st.FindEffect(ctx, key(1))
		if err != nil || f.Result != "NOT_YET_KNOWN" || f.Effect != nil || f.AsOf != "" {
			t.Fatalf("got %+v %v", f, err)
		}
	}
	if f, err := st.FindEffect(ctx, key(2)); err != nil || f.Result != "ABSENT_AUTHORITATIVE" || f.AsOf == "" {
		t.Fatalf("a key nobody sent: %+v %v", f, err)
	}
	if err := hold.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if res := <-done; res.Result != "APPLIED" {
		t.Fatalf("%+v", res)
	}
	if f, err := st.FindEffect(ctx, key(1)); err != nil || f.Result != "FOUND" || f.Effect == nil {
		t.Fatalf("%+v %v", f, err)
	}
}

func waitForBlockedApply(t *testing.T, st *Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		var n int
		if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestMigrateAndSeedTwiceChangeNothing(t *testing.T) {
	st := newStore(t)
	apply(t, st, request(1, "v1"))
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s, _, err := st.ReadState(context.Background(), "bundle", "BND-3001"); err != nil || s.VersionToken != "v2" {
		t.Fatalf("seeding rewrote a record: %+v %v", s, err)
	}
}
