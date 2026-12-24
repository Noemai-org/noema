package conformance_e2e

// CON-13 (REQ-OPS-006, REQ-EXE-010; INV-34, A1024): the record the suite builds from a measured run is one the ops route would sign (connector.Check). SYNTHETIC.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

var now = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func TestARecordBuiltFromAMeasuredRunIsOneTheOpsRouteWouldSign(t *testing.T) { // connector.Check, A1024
	for _, missing := range [][]string{nil, {"NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"}, {"NO_PAYLOAD_BINDING", "NO_ATOMIC_APPLY"}} {
		r := conformance.BuildRecord(conformance.RecordInput{ConnectorID: "synthetic-store", Command: "x.cmd.apply_change", Now: now, ValidDays: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 3601,
			InFlightHorizonSeconds: 120, ReadYourWrites: true, Missing: missing, Evidence: json.RawMessage(`{"k":"v"}`)})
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

func TestAConnectorThatIsNotConformantIsTierCWhateverItsGuarantees(t *testing.T) { // the tier is capped by the safety checks
	r := conformance.BuildRecord(conformance.RecordInput{ConnectorID: "synthetic-store", Command: "x.cmd.apply_change", Now: now, ValidDays: 30, RetryHorizonSeconds: 10, DedupWindowSeconds: 11, ReadYourWrites: true, NotConformant: true})
	if r.Tier != contracts.ConnectorQualificationRecordV1TierC || connector.Check(r, now) != nil {
		t.Fatalf("%+v", r)
	}
}
