package connect_test

// PGE-02 (REQ-PGE-003, R39 of 2 Jan 2027): every failure reason the flow can write is in the failure_reason enum of connection-event-payload, so no Record event is refused for a reason of ours.

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"testing"
)

func TestEveryFailureReasonOfTheFlowIsInTheContractsEnum(t *testing.T) {
	src, err := os.ReadFile("connect.go")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../../contracts/schemas/connection-event-payload.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Properties struct {
			FailureReason struct {
				Enum []string `json:"enum"`
			} `json:"failure_reason"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`\w+\s+Reason = "([a-z_]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(found) < 8 {
		t.Fatalf("found only %d reasons in connect.go", len(found))
	}
	for _, m := range found {
		if !slices.Contains(d.Properties.FailureReason.Enum, m[1]) {
			t.Errorf("the reason %q is not in the failure_reason enum", m[1])
		}
	}
}
