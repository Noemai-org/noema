package verifier_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// OUT-07 (N9, plan v1.36; REQ-VER-001, REQ-VER-002; INV-04, INV-14, INV-19): Outcome reads a generic target record, not a case. The core keys are the ones every target has (identity, tenant, principal, idempotency
// key, subject, status, the intent that created it, the epoch); anything a vertical adds, such as an owner queue, is an attribute the pack types, and the verifier names none of them. SYNTHETIC data only.

func legacyRow(c verifier.Case) ip.Row {
	row := ip.Row{"id": ip.Ref(c.CaseID), "subject": ip.Ref(c.TransactionRef), "status": ip.Enum(c.Status), "created_by_intent": ip.Ref(c.CreatedByIntent), "epoch": ip.Int(c.Epoch)}
	if c.OwnerQueue != "" {
		row["owner_queue"] = ip.Ref(c.OwnerQueue)
	}
	return row
}

var sampleCase = verifier.Case{CaseID: "case_1", TenantID: "ten_a", PrincipalID: "prn_1", IdempotencyKey: "idk_1", TransactionRef: "txn_1", Status: "OPEN", OwnerQueue: "queue_a", CreatedByIntent: "int_1", Epoch: 3}

func TestACaseConvertsToAGenericTargetRecord(t *testing.T) {
	got := sampleCase.Target()
	want := verifier.TargetRecord{ID: "case_1", TenantID: "ten_a", PrincipalID: "prn_1", IdempotencyKey: "idk_1", SubjectRef: "txn_1", Status: "OPEN", CreatedByIntent: "int_1", Epoch: 3, Attributes: map[string]string{"owner_queue": "queue_a"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Target() = %+v, want %+v", got, want)
	}
	noQueue := sampleCase
	noQueue.OwnerQueue = ""
	if a := noQueue.Target().Attributes; len(a) != 0 {
		t.Fatalf("a case with no owner queue has no attribute: %v", a)
	}
}

// Verdict tests unchanged: the row a target record gives the predicate is, for a case, exactly the row the verifier built from the case before.
func TestTheRowOfAConvertedCaseIsTheRowTheVerifierAlwaysBuilt(t *testing.T) {
	for _, c := range []verifier.Case{sampleCase, {CaseID: "case_2", TransactionRef: "txn_2", Status: "CLOSED", CreatedByIntent: "int_2", Epoch: 0}} {
		if got, want := c.Target().Row(), legacyRow(c); !reflect.DeepEqual(got, want) {
			t.Fatalf("row of %s = %v, want %v", c.CaseID, got, want)
		}
	}
}

func TestAnAttributeIsAnOpaqueReferenceAndNeverReplacesACoreKey(t *testing.T) {
	r := verifier.TargetRecord{ID: "x_1", SubjectRef: "s_1", Status: "OPEN", CreatedByIntent: "int_1", Epoch: 1, Attributes: map[string]string{"risk_band": "b2", "status": "FORGED", "id": "forged_id"}}
	row := r.Row()
	if row["risk_band"] != ip.Ref("b2") {
		t.Fatalf("an attribute is a reference value: %v", row["risk_band"])
	}
	if row["status"] != ip.Enum("OPEN") || row["id"] != ip.Ref("x_1") {
		t.Fatalf("a core key is never replaced by an attribute: status %v id %v", row["status"], row["id"])
	}
}

func TestTargetRecordEqualityComparesEveryFieldAndTheAttributes(t *testing.T) {
	a := sampleCase.Target()
	if !a.Equal(sampleCase.Target()) {
		t.Fatal("the same record is equal to itself")
	}
	b := sampleCase.Target()
	b.Attributes["owner_queue"] = "queue_b"
	if a.Equal(b) {
		t.Fatal("a changed attribute is a changed record")
	}
	c := sampleCase.Target()
	c.Attributes["extra"] = "v"
	if a.Equal(c) {
		t.Fatal("an added attribute is a changed record")
	}
	d := sampleCase.Target()
	d.Epoch++
	if a.Equal(d) {
		t.Fatal("a changed core field is a changed record")
	}
	n, e := verifier.TargetRecord{Attributes: nil}, verifier.TargetRecord{Attributes: map[string]string{}}
	if !n.Equal(e) {
		t.Fatal("no attributes and an empty set of attributes are the same")
	}
}

// INV-14: the decision code names no vertical attribute. Only the Case type and its conversion (types.go, target.go) may name the owner queue.
func TestTheVerifierNamesNoVerticalAttribute(t *testing.T) {
	for _, f := range []string{"verifier.go", "read.go", "verdict.go", "watch.go", "boundary.go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"OwnerQueue", "owner_queue"} {
			if strings.Contains(string(src), banned) {
				t.Errorf("%s names %q: a vertical attribute is the pack's, not the verifier's", f, banned)
			}
		}
	}
}
