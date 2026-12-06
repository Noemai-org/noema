package plan

import (
	"strings"
	"testing"
)

// A937: the proxy keeps six kinds. The seven the target must produce (two on the payment rail, five that nothing produces yet) are refused when a plan puts them on the proxy
// or on a connector target such as Fineract, so a run never goes on with a fault the proxy did not make (AGENT-12).
var targetKinds = []string{"status_lag", "contradictory_settlement", "apply_partial", "lying_ack", "outside_writer", "target_db_unavailable", "verification_flaps"}

func TestTheSevenTargetKindsAreRefusedOnTheProxyAndOnAConnectorTarget(t *testing.T) {
	env := sampleEnv(t)
	env.ConnectorTargets = map[string]string{"vellum_fineract": "mock-ledger"}
	for _, kind := range targetKinds {
		for name, fault := range map[string]string{
			"on a mock":             `{"target":"mock-ledger","operation":"get_transaction","kind":"` + kind + `"}`,
			"on a connector target": `{"target":"connector-target","connector_ref":"vellum_fineract","operation":"get_transaction","kind":"` + kind + `"}`,
		} {
			_, err := Parse([]byte(doc(fault, "")), env)
			if err == nil || !strings.Contains(err.Error(), "the proxy does not produce the kind "+kind) {
				t.Errorf("%s %s: want it refused as not the proxy's, got %v", kind, name, err)
			}
		}
	}
}

func TestTheSixProxyKindsAreTheOnesItProduces(t *testing.T) {
	want := map[string]bool{"commit_then_drop": true, "refuse_before_commit": true, "duplicate_command": true, "late_original_success": true, "stale_read": true, "reorder_events": true}
	if len(proxyKinds) != len(want) {
		t.Fatalf("the proxy keeps six kinds, has %d", len(proxyKinds))
	}
	for k := range want {
		if !proxyKinds[k] {
			t.Errorf("%s is not a proxy kind", k)
		}
	}
	for _, k := range targetKinds {
		if proxyKinds[k] {
			t.Errorf("%s is a target kind and must not be the proxy's", k)
		}
	}
}
