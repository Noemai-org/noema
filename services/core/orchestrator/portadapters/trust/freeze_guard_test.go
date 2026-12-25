package trustport

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// REQ-RES-002, INV-20, REQ-AUD-003: the Record refuses a string with five digits in a row unless the whole string is one of its IDs, and a minted ID has such a run now and then. The freeze row keeps
// each evidence ID as a string of its own, so no freeze is lost for the digits its evidence happened to get. Found by the free rehearsal of US-13. SYNTHETIC.
func TestAFreezeIsRecordedWhateverDigitsItsEvidenceIDHas(t *testing.T) {
	e, err := freezeSetEvent(reconcile.FreezeSet{TenantID: "ten_demo", CorrelationID: "corr_guard01", Target: "sim.transaction:txn_guard01", RulesetID: "syn.rules@1", RuleID: "S-1",
		Cause: reconcile.CauseCompensation, Evidence: []string{"evr_01MANCBJXD5W8F8QNTZSE26761/syn_entity", "evr_01MANCBMY6T1QBMXYBHZDW396B"}, EvidenceContentHash: "sha256:3334b911a3a9095b1a3d23025f5af7533ba16a12fa97113b35288974157f0d81"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(e.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := payloadguard.Check(raw); err != nil {
		t.Errorf("the Record refuses the freeze: %v", err)
	}
	var got struct {
		Evidence []struct {
			ID     string `json:"evidence_id"`
			Entity string `json:"entity"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Evidence) != 2 || got.Evidence[0].ID != "evr_01MANCBJXD5W8F8QNTZSE26761" || got.Evidence[0].Entity != "syn_entity" ||
		got.Evidence[1].ID != "evr_01MANCBMY6T1QBMXYBHZDW396B" || got.Evidence[1].Entity != "" {
		t.Errorf("evidence %+v, %v; want each ID and what it was read as", got.Evidence, err)
	}
}
