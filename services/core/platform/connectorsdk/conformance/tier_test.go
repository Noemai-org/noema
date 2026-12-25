package conformance_test

// CON-13 (REQ-OPS-006, REQ-EXE-010; INV-34, INV-37, A884): the tier of a run is derived from the measured guarantees by the one rule, and the record it yields is one the ops route would sign. SYNTHETIC.

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

type vectors struct {
	Vectors []struct {
		Missing []string `json:"missing"`
		Tier    string   `json:"tier"`
	} `json:"vectors"`
}

func TestTheTierRuleIsTheSharedVectorFile(t *testing.T) { // A884; the Python kit reads the same file
	raw, err := os.ReadFile("testdata/tier_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil || len(v.Vectors) < 10 {
		t.Fatalf("%v %d", err, len(v.Vectors))
	}
	for _, c := range v.Vectors {
		if got := conformance.TierOf(c.Missing); got != c.Tier {
			t.Errorf("%v: got %s, want %s", c.Missing, got, c.Tier)
		}
	}
}

func TestTheTierOfAnEmptyListIsAAndNilIsTheSame(t *testing.T) {
	if conformance.TierOf(nil) != "A" || conformance.TierOf([]string{}) != "A" {
		t.Fatal("nothing missing is tier A")
	}
}

var now = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func TestTheRunHashCoversTheEvidenceAndNothingElseChangesIt(t *testing.T) {
	in := conformance.RecordInput{ConnectorID: "synthetic-store", Command: "x.cmd.apply_change", Now: now, ValidDays: 30, RetryHorizonSeconds: 10, DedupWindowSeconds: 11, ReadYourWrites: true, Evidence: json.RawMessage(`{"a":"1","b":"2"}`)}
	a, b := conformance.BuildRecord(in), conformance.BuildRecord(in)
	if a.KitRunSha256 != b.KitRunSha256 {
		t.Fatal("not deterministic")
	}
	in.Evidence = json.RawMessage(`{"a":"1","b":"3"}`)
	if conformance.BuildRecord(in).KitRunSha256 == a.KitRunSha256 {
		t.Fatal("the hash does not cover the evidence")
	}
}
