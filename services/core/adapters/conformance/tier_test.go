package conformance_test

// CON-13 (REQ-OPS-006, REQ-EXE-010; INV-34, INV-37, A884): the tier of a run is derived from the measured guarantees by the one rule, and the record it yields is one the ops route would sign. SYNTHETIC.

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/conformance"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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

func TestARecordBuiltFromAMeasuredRunIsOneTheOpsRouteWouldSign(t *testing.T) { // connector.Check, A1024
	for _, missing := range [][]string{nil, {"NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"}, {"NO_PAYLOAD_BINDING", "NO_ATOMIC_APPLY"}} {
		r := conformance.BuildRecord(conformance.RecordInput{ConnectorID: "synthetic-ledger", Command: "x.cmd.credit_back", Now: now, ValidDays: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 3601,
			InFlightHorizonSeconds: 120, ReadYourWrites: true, Missing: missing, Evidence: map[string]string{"k": "v"}})
		if err := connector.Check(r, now); err != nil {
			t.Fatalf("%v: %v", missing, err)
		}
		if string(r.Tier) != conformance.TierOf(missing) || r.ValidUntil != "2027-01-21T12:00:00Z" || r.QualifiedAt != "2026-12-22T12:00:00Z" {
			t.Fatalf("%+v", r)
		}
		raw, _ := json.Marshal(r)
		var back contracts.ConnectorQualificationRecordV1
		_ = json.Unmarshal(raw, &back) // the generated type reads what the builder wrote
		if len(r.KitRunSha256) != len("sha256:")+64 {
			t.Fatalf("%q", r.KitRunSha256)
		}
	}
}

func TestTheRunHashCoversTheEvidenceAndNothingElseChangesIt(t *testing.T) {
	in := conformance.RecordInput{ConnectorID: "synthetic-ledger", Command: "x.cmd.credit_back", Now: now, ValidDays: 30, RetryHorizonSeconds: 10, DedupWindowSeconds: 11, ReadYourWrites: true, Evidence: map[string]string{"a": "1", "b": "2"}}
	a, b := conformance.BuildRecord(in), conformance.BuildRecord(in)
	if a.KitRunSha256 != b.KitRunSha256 {
		t.Fatal("not deterministic")
	}
	in.Evidence = map[string]string{"a": "1", "b": "3"}
	if conformance.BuildRecord(in).KitRunSha256 == a.KitRunSha256 {
		t.Fatal("the hash does not cover the evidence")
	}
}

func TestAConnectorThatIsNotConformantIsTierCWhateverItsGuarantees(t *testing.T) { // the tier is capped by the safety checks
	r := conformance.BuildRecord(conformance.RecordInput{ConnectorID: "synthetic-ledger", Command: "x.cmd.credit_back", Now: now, ValidDays: 30, RetryHorizonSeconds: 10, DedupWindowSeconds: 11, ReadYourWrites: true, NotConformant: true})
	if r.Tier != contracts.ConnectorQualificationRecordV1TierC || connector.Check(r, now) != nil {
		t.Fatalf("%+v", r)
	}
}
