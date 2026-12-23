package packdoc

import (
	"encoding/json"
	"os"
	"testing"
)

// PCK-06 (A896): the loader's bounds are the contract's bounds, read from the schema file, so the two cannot drift apart.
func TestPCK06TheBoundsAreTheContracts(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/policy-rule.v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			ControlRefs struct {
				MinItems    int  `json:"minItems"`
				MaxItems    int  `json:"maxItems"`
				UniqueItems bool `json:"uniqueItems"`
				Items       struct {
					MinLength int    `json:"minLength"`
					MaxLength int    `json:"maxLength"`
					Pattern   string `json:"pattern"`
				} `json:"items"`
			} `json:"control_refs"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	c := schema.Properties.ControlRefs
	if c.MinItems != 1 || c.MaxItems != maxControlRefs || !c.UniqueItems || c.Items.MinLength != 1 || c.Items.MaxLength != maxControlRefChars || c.Items.Pattern != `^[^\n\r]+$` {
		t.Fatalf("the contract says %+v; the loader holds %d references of %d characters", c, maxControlRefs, maxControlRefChars)
	}
}
