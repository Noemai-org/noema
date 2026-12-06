package plan

import (
	"encoding/json"
	"os"
	"testing"
)

// REQ-ENV-011: the loader's list of kinds is the v3 contract's, and every kind the proxy produces is one of them.
func TestTheKindsAreTheContracts(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/fault-plan.v3.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs struct {
			Fault struct {
				Properties struct {
					Kind struct {
						Enum []string `json:"enum"`
					} `json:"kind"`
				} `json:"properties"`
			}
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	enum := schema.Defs.Fault.Properties.Kind.Enum
	if len(enum) != len(allKinds) {
		t.Fatalf("the contract has %d kinds, the loader %d", len(enum), len(allKinds))
	}
	for _, k := range enum {
		if !allKinds[k] {
			t.Errorf("the loader lacks %s", k)
		}
	}
	for k := range proxyKinds {
		if !allKinds[k] {
			t.Errorf("%s is not a kind of the contract", k)
		}
	}
}
