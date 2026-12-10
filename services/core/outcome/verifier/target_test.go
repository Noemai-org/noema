package verifier_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// OUT-07 (N9, plan v1.36; REQ-VER-001, REQ-VER-002; INV-04, INV-14, INV-19): Outcome reads a generic target record, not a case. The core keys are the ones every target has (identity, tenant, principal, idempotency
// key, subject, status, the intent that created it, the epoch); anything a vertical adds, such as an owner queue, is an attribute the pack types, and the verifier names none of them. SYNTHETIC data only.

// legacyRow is the row the verifier built before OUT-07, from the fields of a record whose one attribute was the owner queue.
func legacyRow(c verifier.TargetRecord) ip.Row {
	row := ip.Row{"id": ip.Ref(c.ID), "subject": ip.Ref(c.SubjectRef), "status": ip.Enum(c.Status), "created_by_intent": ip.Ref(c.CreatedByIntent), "epoch": ip.Int(c.Epoch)}
	if q := c.Attributes["owner_queue"]; q != "" {
		row["owner_queue"] = ip.Ref(q)
	}
	return row
}

func sampleRecord() verifier.TargetRecord {
	return verifier.TargetRecord{ID: "case_1", TenantID: "ten_a", PrincipalID: "prn_1", IdempotencyKey: "idk_1", SubjectRef: "txn_1", Status: "OPEN", CreatedByIntent: "int_1", Epoch: 3, Attributes: map[string]string{"owner_queue": "queue_a"}}
}

// Verdict tests unchanged: the row a target record gives the predicate is exactly the row the verifier built before.
func TestTheRowOfATargetRecordIsTheRowTheVerifierAlwaysBuilt(t *testing.T) {
	for _, c := range []verifier.TargetRecord{sampleRecord(), {ID: "case_2", SubjectRef: "txn_2", Status: "CLOSED", CreatedByIntent: "int_2", Epoch: 0}} {
		if got, want := c.Row(), legacyRow(c); !reflect.DeepEqual(got, want) {
			t.Fatalf("row of %s = %v, want %v", c.ID, got, want)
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
	a := sampleRecord()
	if !a.Equal(sampleRecord()) {
		t.Fatal("the same record is equal to itself")
	}
	b := sampleRecord()
	b.Attributes["owner_queue"] = "queue_b"
	if a.Equal(b) {
		t.Fatal("a changed attribute is a changed record")
	}
	c := sampleRecord()
	c.Attributes["extra"] = "v"
	if a.Equal(c) {
		t.Fatal("an added attribute is a changed record")
	}
	d := sampleRecord()
	d.Epoch++
	if a.Equal(d) {
		t.Fatal("a changed core field is a changed record")
	}
	n, e := verifier.TargetRecord{Attributes: nil}, verifier.TargetRecord{Attributes: map[string]string{}}
	if !n.Equal(e) {
		t.Fatal("no attributes and an empty set of attributes are the same")
	}
}

// INV-14, A7: the verifier's code names no case term and no vertical attribute. The entity it reads is the pack's, given in Config.TargetEntity; the attribute names are the adapter's and the pack's.
func TestTheVerifierNamesNoCaseTermAndNoVerticalAttribute(t *testing.T) {
	banned := regexp.MustCompile(`OwnerQueue|owner_queue|\bCase[A-Z][A-Za-z]*|\bcaseEntity\b|FindCases|"case"`)
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no files: %v", err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := banned.Find(src); m != nil {
			t.Errorf("%s names %q: a case term is the connector's, not the verifier's", f, m)
		}
	}
}

func TestNewRequiresTheTargetEntityFromConfig(t *testing.T) {
	w := newWorld(t)
	cfg := w.config()
	cfg.TargetEntity = ""
	if _, err := verifier.New(cfg); err == nil {
		t.Fatal("a verifier with no target entity must not be built: the core names no entity")
	}
	cfg.TargetEntity = "no_such_entity"
	if _, err := verifier.New(cfg); err == nil {
		t.Fatal("a target entity the scope does not hold must not be built")
	}
}
