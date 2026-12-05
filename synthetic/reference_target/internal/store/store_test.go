package store

import (
	"fmt"
	"testing"
	"time"
)

// SYNTHETIC. REQ-ENV-009, REQ-CAP-007, INV-33, INV-37: the target's behaviour behind the Action Connector contract.

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { c.t = c.t.Add(time.Second); return c.t }

const (
	keyA = "idk_v1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	keyB = "idk_v1_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func newStore() *Store {
	return New(&fixedClock{t: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}, map[string]map[string]any{"R-1": {"status": "OPEN"}})
}

func setAttr(key, ver string) ApplyRequest {
	return ApplyRequest{Command: CmdSetAttribute, Params: map[string]any{"subject": "R-1", "name": "status", "value": "CLOSED"}, IdempotencyKey: key, ExpectedVersion: ver, SlotKey: "ref.attr:R-1"}
}

func TestApplyThenReadShowsTheEffectAndANewVersion(t *testing.T) {
	s := newStore()
	r := s.Apply(setAttr(keyA, "v1"))
	if r.Result != "APPLIED" || r.Effect == nil {
		t.Fatalf("got %+v", r)
	}
	st, ok := s.ReadState("R-1")
	if !ok || st.VersionToken != "v2" || st.Facts["status"] != "CLOSED" || len(st.AppliedCorrections) != 1 {
		t.Fatalf("got %+v", st)
	}
}

func TestTheSameKeyAndPayloadIsADuplicateAndChangesNothing(t *testing.T) {
	s := newStore()
	s.Apply(setAttr(keyA, "v1"))
	r := s.Apply(setAttr(keyA, "v1"))
	if r.Result != "DUPLICATE" || r.Existing == nil {
		t.Fatalf("got %+v", r)
	}
	if st, _ := s.ReadState("R-1"); st.VersionToken != "v2" {
		t.Fatalf("a duplicate changed the version: %s", st.VersionToken)
	}
}

func TestTheSameKeyWithAnotherPayloadIsRefused(t *testing.T) {
	s := newStore()
	s.Apply(setAttr(keyA, "v1"))
	other := setAttr(keyA, "v2")
	other.Params["value"] = "OTHER"
	if r := s.Apply(other); r.Result != "REFUSED" || r.Code != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("got %+v", r)
	}
}

func TestAStaleVersionIsAConflictAndAppliesNothing(t *testing.T) {
	s := newStore()
	if r := s.Apply(setAttr(keyA, "v9")); r.Result != "VERSION_CONFLICT" {
		t.Fatalf("got %+v", r)
	}
	if st, _ := s.ReadState("R-1"); st.VersionToken != "v1" || st.Facts["status"] != "OPEN" {
		t.Fatalf("a conflict applied something: %+v", st)
	}
}

func TestASecondEffectInTheSameSlotIsRefusedUnderAnotherKey(t *testing.T) {
	s := newStore()
	s.Apply(setAttr(keyA, "v1"))
	if r := s.Apply(setAttr(keyB, "v2")); r.Result != "REFUSED" || r.Code != "REMEDY_SLOT_TAKEN" {
		t.Fatalf("got %+v", r)
	}
}

func TestAnUnknownCommandAndAnUnknownSubjectAreRefused(t *testing.T) {
	s := newStore()
	bad := setAttr(keyA, "v1")
	bad.Command = "ref.cap.transfer"
	if r := s.Apply(bad); r.Result != "REFUSED" || r.Code != "UNKNOWN_COMMAND" {
		t.Fatalf("got %+v", r)
	}
	gone := setAttr(keyA, "v1")
	gone.Params["subject"] = "R-404"
	if r := s.Apply(gone); r.Result != "REFUSED" || r.Code != "SUBJECT_NOT_FOUND" {
		t.Fatalf("got %+v", r)
	}
}

func TestFindEffectIsFoundOrAuthoritativelyAbsentNeverUnknown(t *testing.T) {
	s := newStore()
	if r := s.FindEffect(keyA); r.Result != "ABSENT_AUTHORITATIVE" || r.AsOf == "" || r.Effect != nil {
		t.Fatalf("got %+v", r)
	}
	s.Apply(setAttr(keyA, "v1"))
	if r := s.FindEffect(keyA); r.Result != "FOUND" || r.Effect == nil || r.Effect.IdempotencyKey != keyA {
		t.Fatalf("got %+v", r)
	}
}

func TestOneHundredConcurrentAppliesToOneSlotYieldExactlyOneEffect(t *testing.T) {
	s := newStore()
	done := make(chan string, 100)
	for i := 0; i < 100; i++ {
		go func(i int) {
			key := fmt.Sprintf("idk_v1_%064x", i)
			done <- s.Apply(setAttr(key, "v1")).Result
		}(i)
	}
	applied := 0
	for i := 0; i < 100; i++ {
		if <-done == "APPLIED" {
			applied++
		}
	}
	if applied != 1 {
		t.Fatalf("%d effects applied, want 1", applied)
	}
}
