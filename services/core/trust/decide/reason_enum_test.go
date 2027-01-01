package decide_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// REQ-TRU-001, REQ-API-001; INV-03, INV-07 (A254, interim; PERD 23.3): the core reason codes Trust may write are exactly the closed list of contracts/schemas/enums.v7.json
// (CoreReasonCode). A code in one and not the other is a Decision Record the contract refuses or a code the contract allows that Trust cannot write.
func TestTheCoreReasonCodesTrustAcceptsAreExactlyTheContractsClosedList(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/enums.v7.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs struct {
			CoreReasonCode struct {
				Enum []string `json:"enum"`
			} `json:"CoreReasonCode"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	listed := schema.Defs.CoreReasonCode.Enum
	seen := map[string]bool{}
	for _, code := range listed {
		if seen[code] {
			t.Errorf("the contract lists %s twice", code)
		}
		seen[code] = true
		if _, err := decide.Core(code); err != nil {
			t.Errorf("the contract lists %s and Trust refuses it as a core code", code)
		}
	}
	for _, code := range []string{"TARGET_FROZEN", "CLOCK_BREACHED_UNROUTED", "DISPATCH_BUDGET_EXHAUSTED", "DECLINED_BY_APPROVER"} {
		if !seen[code] {
			t.Errorf("A254: the contract does not list %s", code)
		}
	}
	// a code the contract does not list is refused
	if _, err := decide.Core("NOT_A_CODE"); err == nil {
		t.Error("Trust accepts a code no contract lists")
	}
	if !seen["NO_RUNNABLE_CAPABILITY"] {
		t.Error("A531: the contract does not list NO_RUNNABLE_CAPABILITY")
	}
	if !seen["MISSING_SLOT"] {
		t.Error("A795: the contract does not list MISSING_SLOT")
	}
	if _, err := decide.Core("MISSING_SLOT"); err != nil {
		t.Errorf("A795: Trust refuses MISSING_SLOT as a core code: %v", err)
	}
	if !seen["ROUNDS_EXHAUSTED"] {
		t.Error("A814: the contract does not list ROUNDS_EXHAUSTED")
	}
	if _, err := decide.Core("ROUNDS_EXHAUSTED"); err != nil {
		t.Errorf("A814: Trust refuses ROUNDS_EXHAUSTED as a core code: %v", err)
	}
	if !seen["EVALUATION_FAILED"] {
		t.Error("A2315: the contract does not list EVALUATION_FAILED")
	}
	for _, code := range []string{"CAPABILITY_NOT_ENABLED", "SECURITY_SIGNAL"} {
		if !seen[code] {
			t.Errorf("A2381, A2410: the contract does not list %s", code)
		}
	}
	if len(listed) != 27 {
		t.Errorf("the contract lists %d core codes, want 27: the two of enums.v7 (CAPABILITY_NOT_ENABLED, SECURITY_SIGNAL) and the 25 of v6: the 17 of v1.2, the three of A254 (the fourth name of A254, DECLINED_BY_APPROVER, was already one of the 17; A280 confirms 20), NO_RUNNABLE_CAPABILITY of A531 MISSING_SLOT of A795 ROUNDS_EXHAUSTED of A814 and CAPABILITY_MODE_NOT_SET of A2285", len(listed))
	}
}
