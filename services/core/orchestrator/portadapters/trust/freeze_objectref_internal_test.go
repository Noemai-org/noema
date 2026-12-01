package trustport

// RES-02 / EXP-01 (A783; REQ-RES-002, INV-20): the object reference of a freeze row. The Record holds only `<prefix>_<id>` references, a step names its target as a resource reference, and the
// two must meet at one reference or a recorded freeze never stops a step. No database is needed. All data is SYNTHETIC.

import (
	"strings"
	"testing"
)

func TestAResourceReferenceGetsADeterministicRecordReference(t *testing.T) {
	a := freezeObjectRef("fin.transaction:TX88213")
	if !recordRefRe.MatchString(a) || !strings.HasPrefix(a, "frz_") || len(a) != len("frz_")+32 {
		t.Fatalf("reference %q is not a frz_ reference of 32 hex digits the Record accepts", a)
	}
	if b := freezeObjectRef("fin.transaction:TX88213"); a != b {
		t.Errorf("the same target gave %q and %q", a, b)
	}
	if c := freezeObjectRef("fin.transaction:TX99999"); a == c {
		t.Errorf("two targets gave one reference %q", a)
	}
}

func TestATargetThatIsAlreadyARecordReferenceIsItsOwn(t *testing.T) {
	if got := freezeObjectRef("tx_FrzTarget01"); got != "tx_FrzTarget01" {
		t.Errorf("got %q, want the target itself", got)
	}
}

func TestNoTargetShapeIsMistakenForAnotherTargetsReference(t *testing.T) {
	// a resource reference never has the Record's shape (it holds a dot and a colon), so the two branches never meet.
	for _, target := range []string{"fin.transaction:TX88213", "a.b:c", "x:y"} {
		if recordRefRe.MatchString(target) {
			t.Errorf("%q has the Record's shape", target)
		}
	}
}
