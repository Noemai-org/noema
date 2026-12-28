package trustport_test

import (
	"context"
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// REQ-AMB-001, INV-06, A1971: a required slot the stored intent holds as open is null to the predicate, so the evaluation reaches the question about it. An intent with an open slot can only be asked
// about or handed off (decide.Admit), so the answer never leads to a write. A slot that is said to be resolved, or of which nothing is said, and has no value stays an error.
func TestWriteRuleReadsAnOpenRequiredSlotAsNull(t *testing.T) {
	for _, c := range []struct {
		name, predicate string
		status          decide.SlotStatus
		value           string
		want, fails     bool
	}{
		{name: "ambiguous", predicate: "kind == 'A' or tag != null", status: decide.SlotAmbiguous},
		{name: "unresolved", predicate: "kind == 'A'", status: decide.SlotUnresolved},
		{name: "absent", predicate: "kind != null", status: decide.SlotAbsent},
		{name: "open, and the rest of the predicate asks for a write", predicate: "kind == 'A' or kind == null", status: decide.SlotUnresolved, want: true},
		{name: "open, and yet a value is given: the value is not read", predicate: "kind == 'A'", status: decide.SlotAmbiguous, value: "A"},
		{name: "resolved without a value", predicate: "kind == 'A'", status: decide.SlotResolved, fails: true},
		{name: "nothing is said of the slot", predicate: "kind == 'A'", fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := wrRule(t, map[string]trustpack.WriteWhen{"n": wrNode(c.predicate)})
			a := wrIntent("n", map[string]string{"kind": c.value})
			a.View.RequiredSlots = map[string]decide.SlotStatus{}
			if c.status != "" {
				a.View.RequiredSlots["kind"] = c.status
			}
			got, err := r.MayWrite(context.Background(), a)
			if got != c.want || errors.Is(err, trustport.ErrWriteUnevaluable) != c.fails || (err != nil) != c.fails {
				t.Fatalf("MayWrite = %v, %v; want %v, refused %v", got, err, c.want, c.fails)
			}
		})
	}
}
