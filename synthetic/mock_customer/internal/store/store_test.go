package store

import (
	"context"
	"fmt"
	"sync"
	"testing"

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
