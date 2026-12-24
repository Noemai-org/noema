package reconstruct

// REC-14 slice 2 (b) (A1752, the default recorded in status/REC-14.md point 3(b); REQ-AUD-001, REQ-AUD-004; INV-10, INV-11, INV-21): the reconstruction shows the evidence snapshot the decision
// used, by the two members the sealed snapshot already carries: its ID and the hash of its evidence set. Nothing else of the sealed document is served, and a member the event does not
// carry stays absent (never filled in). SYNTHETIC data only.

import (
	"strings"
	"testing"
)

const (
	snapID   = "evs_01J9X3000000000000000000AB"
	snapHash = "sha256:0123456789012345678901234567890123456789012345678901234567890123" // 64 hex characters, with runs of digits that masking would cut
)

func sealed(payload map[string]any) []stored {
	return []stored{{id: "recev_01", eventType: "CONTEXT_SNAPSHOT_SEALED", objectRef: snapID, writtenBy: "core-evidence", at: "2026-12-10T09:00:00Z", payload: payload}}
}

func factsOf(t *testing.T, evs []stored) map[string]any {
	t.Helper()
	items, err := project(evs)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want one item, got %d", len(items))
	}
	return items[0].value["facts"].(map[string]any)
}

// REQ-AUD-001: the snapshot ID and the hash of its evidence set are served, exactly as written.
func TestTheSealedSnapshotShowsItsIDAndItsEvidenceSetHash(t *testing.T) {
	f := factsOf(t, sealed(map[string]any{"snapshot_id": snapID, "evidence_set_hash": snapHash, "evidence_ids": []any{"evd_a", "evd_b"}}))
	if f["snapshot_id"] != snapID {
		t.Errorf("snapshot_id %v, want %s", f["snapshot_id"], snapID)
	}
	if f["evidence_set_hash"] != snapHash {
		t.Errorf("evidence_set_hash %v, want %s (a digest is served as written, never masked)", f["evidence_set_hash"], snapHash)
	}
}

// INV-10: only the two members are served; the evidence IDs and the rest of the sealed document are not facts of the reconstruction.
func TestNothingElseOfTheSealedSnapshotIsServed(t *testing.T) {
	f := factsOf(t, sealed(map[string]any{"snapshot_id": snapID, "evidence_set_hash": snapHash, "evidence_ids": []any{"evd_a"}, "tenant_id": "ten_x", "sealed_at": "2026-12-10T09:00:00Z"}))
	for k := range f {
		if k != "snapshot_id" && k != "evidence_set_hash" {
			t.Errorf("the fact %q of the sealed snapshot was served", k)
		}
	}
}

// A member the event does not carry stays absent (no default, no filling in).
func TestAMemberTheSnapshotDoesNotCarryStaysAbsent(t *testing.T) {
	f := factsOf(t, sealed(map[string]any{"snapshot_id": snapID}))
	if _, ok := f["evidence_set_hash"]; ok {
		t.Errorf("evidence_set_hash was served though the event has none: %v", f)
	}
	f = factsOf(t, sealed(map[string]any{}))
	if len(f) != 0 {
		t.Errorf("facts of an empty payload: %v", f)
	}
}

// REQ-AUD-003: a hash that is not a digest is refused, never served as text.
func TestAnEvidenceSetHashThatIsNotADigestIsRefused(t *testing.T) {
	for _, bad := range []string{"", "sha256:ABC", "md5:" + strings.Repeat("a", 32), snapHash + "0", strings.ToUpper(snapHash), "sha256:" + strings.Repeat("g", 64)} {
		if _, err := project(sealed(map[string]any{"evidence_set_hash": bad})); err == nil {
			t.Errorf("evidence_set_hash %q was accepted", bad)
		}
	}
}

// A snapshot ID the Record does not cite as an object, and that holds a long run of digits, is masked like any other string (A331).
func TestASnapshotIDTheRecordDoesNotCiteIsMasked(t *testing.T) {
	evs := sealed(map[string]any{"snapshot_id": "evs_00000000000000000000009876"})
	f := factsOf(t, evs)
	got, _ := f["snapshot_id"].(string)
	if got == "evs_00000000000000000000009876" || !strings.HasSuffix(got, "9876") {
		t.Errorf("an uncited snapshot ID with a long run of digits was served as %q", got)
	}
}
