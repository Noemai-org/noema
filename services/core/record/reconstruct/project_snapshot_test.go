package reconstruct

// REC-14 slice 2 (b) (A1752, the default recorded in status/REC-14.md point 3(b); REQ-AUD-001, REQ-AUD-004; INV-10, INV-11, INV-21): the reconstruction shows the evidence snapshot the decision
// used, by the two members the sealed snapshot already carries: its ID and the hash of its evidence set. Nothing else of the sealed document is served, and a member the event does not
// carry stays absent (never filled in). SYNTHETIC data only.

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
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

// REQ-AUD-001: the snapshot ID is served as written, and the hash of its evidence set as the contract admits a fact: reconstruction.v3 and v4 refuse a string with five digits in a row (A278), so
// a run of digits in a digest is masked like that of any other string (A331). Served as written, the whole body would break its contract.
func TestTheSealedSnapshotShowsItsIDAndItsEvidenceSetHash(t *testing.T) {
	f := factsOf(t, sealed(map[string]any{"snapshot_id": snapID, "evidence_set_hash": snapHash, "evidence_ids": []any{"evd_a", "evd_b"}}))
	if f["snapshot_id"] != snapID {
		t.Errorf("snapshot_id %v, want %s", f["snapshot_id"], snapID)
	}
	if want := mask(snapHash); f["evidence_set_hash"] != want || want == snapHash {
		t.Errorf("evidence_set_hash %v, want %s", f["evidence_set_hash"], want)
	}
	short := "sha256:" + strings.Repeat("abc1", 16)
	if f := factsOf(t, sealed(map[string]any{"evidence_set_hash": short})); f["evidence_set_hash"] != short {
		t.Errorf("a digest with no long run of digits: %v, want it as written", f["evidence_set_hash"])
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

// REQ-AUD-003, A278: whatever the digest, no fact of any event that carries one holds a run of digits the contract refuses.
func TestNoDigestFactHoldsARunOfDigitsTheContractRefuses(t *testing.T) {
	five := regexp.MustCompile(`[0-9](?:[:]*[0-9]){4}`)
	for i := range 200 {
		sum := sha256.Sum256([]byte{byte(i)})
		digest := "sha256:" + hex.EncodeToString(sum[:])
		for event, key := range map[string]string{"CONTEXT_SNAPSHOT_SEALED": "evidence_set_hash", "APPROVAL_PACKET_ISSUED": "approval_packet_hash", "APPROVAL_GRANTED": "approval_packet_hash",
			"APPROVAL_EXPIRED": "approval_packet_hash", "CONNECTOR_QUALIFIED": "qualification_hash"} {
			evs := sealed(map[string]any{key: digest})
			evs[0].eventType = event
			got, _ := factsOf(t, evs)[key].(string)
			if got == "" || five.MatchString(got) {
				t.Fatalf("%s %s = %q for %s; want it shown, with no five digits in a row", event, key, got, digest)
			}
		}
	}
}
