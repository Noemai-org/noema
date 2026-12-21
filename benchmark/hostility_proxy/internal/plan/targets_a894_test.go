package plan

import (
	"strings"
	"testing"
)

// REQ-ENV-011, A894: `mock-record` is a target; `connector-target` names a connector by `connector_ref`, which the run's environment record resolves.

func connectorFault(extra string) string {
	return doc(`{"target":"connector-target","operation":"get_transaction","effect":"LATENCY","params":{"delay_ms":5}`+extra+`}`, "")
}

func TestA894MockRecordIsATarget(t *testing.T) {
	_, err := Parse([]byte(doc(f("mock-record", "get_nothing", "LATENCY", "{}", `{"delay_ms":5}`), "")), sampleEnv(t))
	if err == nil || !strings.Contains(err.Error(), "no route") {
		t.Fatalf("want the target known and only the route missing, got %v", err)
	}
}

func TestA894ConnectorTargetResolvesThroughTheEnvironmentRecord(t *testing.T) {
	env := sampleEnv(t)
	env.ConnectorTargets = map[string]string{"synthetic_ledger": "mock-ledger"}
	c, err := Parse([]byte(connectorFault(`,"connector_ref":"synthetic_ledger"`)), env)
	if err != nil {
		t.Fatalf("a resolved connector target must load: %v", err)
	}
	if c.Applied != 1 || c.faults[0].target != "mock-ledger" {
		t.Fatalf("the fault must apply to the resolved route target, got %d faults %+v", c.Applied, c.faults)
	}
}

func TestA894ConnectorTargetRefusals(t *testing.T) {
	env := sampleEnv(t)
	env.ConnectorTargets = map[string]string{"synthetic_ledger": "mock-ledger"}
	for name, tc := range map[string]struct{ in, want string }{
		"no connector_ref":      {connectorFault(""), "needs connector_ref"},
		"unresolved":            {connectorFault(`,"connector_ref":"other"`), "environment record"},
		"bad pattern":           {connectorFault(`,"connector_ref":"Bad/Ref"`), "connector_ref must match"},
		"ref on another target": {doc(`{"target":"mock-ledger","operation":"get_transaction","effect":"LATENCY","params":{"delay_ms":5},"connector_ref":"synthetic_ledger"}`, ""), "only on a connector-target"},
	} {
		if _, err := Parse([]byte(tc.in), env); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", name, tc.want, err)
		}
	}
}

func TestA894EnvironmentRecord(t *testing.T) {
	got, err := ParseEnvironment([]byte(`{"label":"SYNTHETIC","connector_targets":{"synthetic_ledger":"mock-ledger"}}`))
	if err != nil || got["synthetic_ledger"] != "mock-ledger" {
		t.Fatalf("got %v %v", got, err)
	}
	for _, bad := range []string{`{}`, `{"connector_targets":{"Bad Ref":"mock-ledger"}}`, `{"connector_targets":{"a":""}}`, `{"connector_targets":{},"x":1}`, `{"connector_targets":{}} {}`} {
		if _, err := ParseEnvironment([]byte(bad)); err == nil {
			t.Errorf("%s must be refused", bad)
		}
	}
}
