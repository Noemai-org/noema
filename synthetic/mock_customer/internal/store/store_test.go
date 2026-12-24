package store

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/testpg"
)

// SYNTHETIC. REQ-ENV-009, REQ-CAP-007, INV-33, INV-37: mock_customer's behaviour behind the Action Connector contract, against a real PostgreSQL.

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

func probe(i int, version string) ApplyRequest {
	return ApplyRequest{Command: probeCommand, Params: probeParams(probeSubject), IdempotencyKey: key(i), ExpectedVersion: version, SlotKey: probeSlot}
}

func TestMigrateTwiceChangesNothing(t *testing.T) {
	st := newStore(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestApplyThenReadShowsTheEffectAndANewVersion(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	r, err := st.Apply(ctx, probe(1, "v1"))
	if err != nil || r.Result != "APPLIED" || r.Effect == nil {
		t.Fatalf("got %+v %v", r, err)
	}
	s, ok, err := st.ReadState(ctx, probeSubject)
	if err != nil || !ok || s.VersionToken != "v2" || len(s.Corrections) != 1 || s.Corrections[0].AppliedAt == "" || s.AsOf == "" {
		t.Fatalf("got %+v %v %v", s, ok, err)
	}
}

func TestTheSameKeyAndPayloadIsADuplicateAndChangesNothing(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if _, err := st.Apply(ctx, probe(1, "v1")); err != nil {
		t.Fatal(err)
	}
	r, err := st.Apply(ctx, probe(1, "v1"))
	if err != nil || r.Result != "DUPLICATE" || r.Existing == nil {
		t.Fatalf("got %+v %v", r, err)
	}
	if s, _, _ := st.ReadState(ctx, probeSubject); s.VersionToken != "v2" || len(s.Corrections) != 1 {
		t.Fatalf("a duplicate changed the state: %+v", s)
	}
}

func TestTheSameKeyWithAnotherPayloadIsRefused(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if _, err := st.Apply(ctx, probe(1, "v1")); err != nil {
		t.Fatal(err)
	}
	other := probe(1, "v1")
	other.SlotKey = "other-slot"
	if r, err := st.Apply(ctx, other); err != nil || r.Result != "REFUSED" || r.Code != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("got %+v %v", r, err)
	}
}

func TestAStaleVersionIsAConflictAndAppliesNothing(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if r, err := st.Apply(ctx, probe(1, "v9")); err != nil || r.Result != "VERSION_CONFLICT" || r.CurrentVersion != "v1" {
		t.Fatalf("got %+v %v", r, err)
	}
	s, _, _ := st.ReadState(ctx, probeSubject)
	if s.VersionToken != "v1" || len(s.Corrections) != 0 {
		t.Fatalf("a conflict applied something: %+v", s)
	}
}

func TestASecondKeyForTheSameSlotIsRefused(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if _, err := st.Apply(ctx, probe(1, "v1")); err != nil {
		t.Fatal(err)
	}
	if r, err := st.Apply(ctx, probe(2, "v2")); err != nil || r.Result != "REFUSED" || r.Code != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("got %+v %v", r, err)
	}
}

func TestAnUnknownCommandAndAnUnknownSubjectAreRefused(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	bad := probe(1, "v1")
	bad.Command = "ref.cap.transfer"
	if r, err := st.Apply(ctx, bad); err != nil || r.Result != "REFUSED" || r.Code != "UNKNOWN_COMMAND" {
		t.Fatalf("got %+v %v", r, err)
	}
	gone := probe(1, "v1")
	gone.Params = probeParams("NO-SUCH-SUBJECT")
	if r, err := st.Apply(ctx, gone); err != nil || r.Result != "REFUSED" || r.Code != "SUBJECT_NOT_FOUND" {
		t.Fatalf("got %+v %v", r, err)
	}
}

func TestFindEffectIsFoundOrAuthoritativelyAbsentNeverUnknown(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if r, err := st.FindEffect(ctx, key(1)); err != nil || r.Result != "ABSENT_AUTHORITATIVE" || r.AsOf == "" || r.Effect != nil {
		t.Fatalf("got %+v %v", r, err)
	}
	if _, err := st.Apply(ctx, probe(1, "v1")); err != nil {
		t.Fatal(err)
	}
	if r, err := st.FindEffect(ctx, key(1)); err != nil || r.Result != "FOUND" || r.Effect == nil || r.Effect.Command != probeCommand || r.Effect.AppliedAt == "" {
		t.Fatalf("got %+v %v", r, err)
	}
}

func TestTwentyConcurrentCallersToOneSlotYieldExactlyOneEffect(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make([]string, 20)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := st.Apply(ctx, probe(100+i, "v1"))
			if err != nil {
				results[i] = "ERROR " + err.Error()
				return
			}
			results[i] = r.Result
		}(i)
	}
	wg.Wait()
	applied := 0
	for _, r := range results {
		if r == "APPLIED" {
			applied++
		} else if r != "REFUSED" && r != "VERSION_CONFLICT" {
			t.Fatalf("unexpected result %q", r)
		}
	}
	if applied != 1 {
		t.Fatalf("%d effects applied, want 1: %v", applied, results)
	}
}

func TestTheDatabaseRefusesToChangeOrDeleteWhatWasApplied(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if _, err := st.Apply(ctx, probe(1, "v1")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE effects SET command = 'x'`); err == nil {
		t.Fatal("an effect was updated")
	}
	if _, err := st.pool.Exec(ctx, `DELETE FROM effects`); err == nil {
		t.Fatal("an effect was deleted")
	}
	if _, err := st.pool.Exec(ctx, `DELETE FROM records`); err == nil {
		t.Fatal("a record was deleted")
	}
}

func TestTruthShowsEveryRecordAndEffect(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	if _, err := st.Apply(ctx, probe(1, "v1")); err != nil {
		t.Fatal(err)
	}
	tr, err := st.Truth(ctx)
	if err != nil || len(tr.Effects) != 1 || tr.Records[probeSubject]["_version"] != "v2" {
		t.Fatalf("got %+v %v", tr, err)
	}
}

// While a write with that key is in flight, find_effect never says ABSENT_AUTHORITATIVE: the write can still commit (Codex P1 on noema#1198; INV-37, A894).
func TestFindEffectIsNotYetKnownWhileAWriteWithThatKeyIsInFlight(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	blocker, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(ctx) }() // released below
	if _, err := blocker.Exec(ctx, `SELECT 1 FROM records WHERE record_id = $1 FOR UPDATE`, probeSubject); err != nil {
		t.Fatal(err)
	}
	done := make(chan ApplyResult, 1)
	go func() {
		r, err := st.Apply(ctx, probe(1, "v1"))
		if err != nil {
			t.Error(err)
		}
		done <- r
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	got, err := st.FindEffect(ctx, key(1))
	if err != nil || got.Result != "NOT_YET_KNOWN" || got.Effect != nil || got.AsOf != "" {
		t.Fatalf("in flight: %+v %v", got, err)
	}
	if err := blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.Result != "APPLIED" {
		t.Fatalf("%+v", r)
	}
	if got, err := st.FindEffect(ctx, key(1)); err != nil || got.Result != "FOUND" {
		t.Fatalf("after: %+v %v", got, err)
	}
}

// Each read is one REPEATABLE READ snapshot: the version, the facts and the corrections are never from different moments (Codex P2 on noema#1198; A894).
func TestAReadStateNeverMixesTwoMoments(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	st.hookBetweenReads = func() { time.Sleep(15 * time.Millisecond) } // set before any reader starts: the field is not synchronised
	stop := make(chan struct{})
	var bad atomic.Int64
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				s, ok, err := st.ReadState(ctx, probeSubject)
				if err != nil || !ok {
					bad.Add(1)
					return
				}
				if s.VersionToken != fmt.Sprintf("v%d", len(s.Corrections)+1) {
					bad.Add(1)
				}
			}
		}()
	}
	time.Sleep(50 * time.Millisecond)
	if r, err := st.Apply(ctx, probe(1, "v1")); err != nil || r.Result != "APPLIED" {
		t.Fatalf("%+v %v", r, err)
	}
	time.Sleep(150 * time.Millisecond)
	close(stop)
	wg.Wait()
	if n := bad.Load(); n != 0 {
		t.Fatalf("%d reads mixed two moments", n)
	}
}

// action-connector.v1 allows at most 64 corrections on a read: the 65th effect on a record is refused, so the read stays whole (Codex P2 on noema#1198).
func TestARecordNeverCarriesMoreCorrectionsThanTheContractAllows(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	for i := 100; i < 164; i++ {
		if _, err := st.pool.Exec(ctx, `INSERT INTO effects (idempotency_key, payload_hash, command, subject, slot_key, effect_ref, applied_at) VALUES ($1, 'h', $2, $3, $4, $5, '2026-12-05T10:00:00Z')`,
			key(i), probeCommand, probeSubject, fmt.Sprintf("slot-%d", i), fmt.Sprintf("fill-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	r, err := st.Apply(ctx, probe(1, "v1"))
	if err != nil || r.Result != "REFUSED" || r.Code != "CORRECTION_LIMIT" {
		t.Fatalf("%+v %v", r, err)
	}
	s, _, err := st.ReadState(ctx, probeSubject)
	if err != nil || len(s.Corrections) != 64 || s.VersionToken != "v1" {
		t.Fatalf("%d %s %v", len(s.Corrections), s.VersionToken, err)
	}
}
