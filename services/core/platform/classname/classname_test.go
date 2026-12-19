package classname_test

// DEBT-72 slice A (rulings A1067, A1099, A1544; AGENT-15; REQ-STM-002; INV-14, INV-21). The four renamed classification names have one neutral table, read by Trust and by the explainer.
// SYNTHETIC names only. The old names come from the generated enums.v1 constants, the new names from the generated enums.v3 constants, never from the code under test.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/classname"
)

var renamed = []struct{ old, now string }{
	{string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED), string(contracts.EnumsV3TransactionClassificationORIGINAPPLIEDCOUNTERPARTUNCONFIRMED)},
	{string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), string(contracts.EnumsV3TransactionClassificationFINALITYPENDING)},
	{string(contracts.EnumsV1TransactionClassificationREVERSALPENDING), string(contracts.EnumsV3TransactionClassificationCOMPENSATIONPENDING)},
	{string(contracts.EnumsV1TransactionClassificationREVERSEDCONFIRMED), string(contracts.EnumsV3TransactionClassificationCOMPENSATIONCONFIRMED)},
}

var unchanged = []string{
	string(contracts.EnumsV3TransactionClassificationSUCCESSCONFIRMED), string(contracts.EnumsV3TransactionClassificationREJECTEDCONFIRMED),
	string(contracts.EnumsV3TransactionClassificationPOSSIBLEDUPLICATE), string(contracts.EnumsV3TransactionClassificationPARTIAL),
	string(contracts.EnumsV3TransactionClassificationEXECUTIONOUTCOMEUNKNOWN), string(contracts.EnumsV3TransactionClassificationCONTRADICTORYSTATE),
	string(contracts.EnumsV3TransactionClassificationEVENTORDERUNCERTAIN), string(contracts.EnumsV3TransactionClassificationINSUFFICIENTEVIDENCE),
}

// A1067: each old name reads as its new name; each new name reads as itself.
func TestCurrentReadsEachRenamedNameUnderBothSpellings(t *testing.T) {
	for _, r := range renamed {
		for _, in := range []string{r.old, r.now} {
			got, ok := classname.Current(in)
			if !ok || got != r.now {
				t.Errorf("Current(%q) = %q, %v; want %q, true", in, got, ok, r.now)
			}
		}
	}
}

// REQ-STM-002: the unchanged eight read as themselves in both directions.
func TestTheUnchangedEightAreTheirOwnNameBothWays(t *testing.T) {
	for _, n := range unchanged {
		if got, ok := classname.Current(n); !ok || got != n {
			t.Errorf("Current(%q) = %q, %v; want itself", n, got, ok)
		}
		if got, ok := classname.Old(n); !ok || got != n {
			t.Errorf("Old(%q) = %q, %v; want itself", n, got, ok)
		}
	}
}

// AGENT-15: Old gives the name a v1 snapshot lists, from either spelling.
func TestOldGivesTheNameContextSnapshotV1Lists(t *testing.T) {
	for _, r := range renamed {
		for _, in := range []string{r.old, r.now} {
			got, ok := classname.Old(in)
			if !ok || got != r.old {
				t.Errorf("Old(%q) = %q, %v; want %q, true", in, got, ok, r.old)
			}
		}
	}
}

// The set is closed: nothing else is a classification, whatever its spelling.
func TestAnythingElseIsRefusedInBothDirections(t *testing.T) {
	oldTwo, newTwo := renamed[1].old, renamed[1].now
	for _, in := range []string{"", " ", "OUTCOME_UNKNOWN", "success_confirmed", newTwo + " ", " " + newTwo, oldTwo + "\n", strings.ToLower(oldTwo), oldTwo[:len(oldTwo)-1], oldTwo + "_X", "UNKNOWN"} {
		if got, ok := classname.Current(in); ok || got != "" {
			t.Errorf("Current(%q) = %q, %v; want \"\", false", in, got, ok)
		}
		if got, ok := classname.Old(in); ok || got != "" {
			t.Errorf("Old(%q) = %q, %v; want \"\", false", in, got, ok)
		}
	}
}

// A1067: exactly twelve names are accepted by Current, and they are exactly the twelve of enums.v3; exactly twelve by Old, the twelve of enums.v1.
func TestTheClosedSetsAreTheTwelveOfEachEnumVersion(t *testing.T) {
	v3 := append(append([]string{}, unchanged...), renamed[0].now, renamed[1].now, renamed[2].now, renamed[3].now)
	v1 := append(append([]string{}, unchanged...), renamed[0].old, renamed[1].old, renamed[2].old, renamed[3].old)
	if len(v3) != 12 || len(v1) != 12 {
		t.Fatalf("test table is not twelve: %d, %d", len(v3), len(v1))
	}
	for _, n := range v3 {
		if got, ok := classname.Current(n); !ok || got != n {
			t.Errorf("Current(%q) = %q, %v; every enums.v3 name must read as itself", n, got, ok)
		}
	}
	for _, n := range v1 {
		if _, ok := classname.Current(n); !ok {
			t.Errorf("Current(%q) refused an enums.v1 name", n)
		}
		if got, ok := classname.Old(n); !ok || got != n {
			t.Errorf("Old(%q) = %q, %v; every enums.v1 name must read as itself", n, got, ok)
		}
	}
}

// Idempotence: Current and Old are stable under repetition.
func TestBothDirectionsAreIdempotent(t *testing.T) {
	for _, r := range renamed {
		c, _ := classname.Current(r.old)
		c2, _ := classname.Current(c)
		o, _ := classname.Old(r.now)
		o2, _ := classname.Old(o)
		if c != c2 || o != o2 {
			t.Errorf("not idempotent for %q: %q %q, %q %q", r.old, c, c2, o, o2)
		}
	}
}

// Compile-time: the new names are the members of the contract type a context-snapshot.v2 writes.
var _ contracts.EnumsV3TransactionClassification = contracts.EnumsV3TransactionClassificationFINALITYPENDING
