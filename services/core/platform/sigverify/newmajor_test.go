package sigverify_test

// SEC-24 (A2130, A2016; REQ-SEC-005, REQ-AUD-006; INV-03; AGENT-15): the fixed-size signing form is live-ready. Each of the five kinds whose contract can exceed a key service's message limit has a new
// contract major whose `sig` is over the digest message; a reader chooses the verification kind from the document's schema_version alone, never from a request or a stored note; every old major keeps
// its own kind, so old signatures verify as they did. SYNTHETIC: no key is used.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

var newMajors = []struct {
	family sigverify.Family
	schema string
	major  string
	oldMaj string
	kind   sigverify.Kind
	label  string
	sep    string // the byte after the label: a receipt and a verdict have always used a newline (a tag), the others a 0x00 byte
}{
	{sigverify.FamilyGrant, "decision-grant.v3.json", "3", "2", sigverify.GrantV2Digest, "noema/decision-grant/v2+sha256", "\x00"},
	{sigverify.FamilyConfirmationRequest, "confirmation-request.v2.json", "2", "1", sigverify.ConfirmationRequestV1Digest, "noema/confirmation-request/v1+sha256", "\x00"},
	{sigverify.FamilyDecisionRecord, "decision-record.v5.json", "5", "3", sigverify.DecisionRecordV3Digest, "noema/decision-record/v3+sha256", "\x00"},
	{sigverify.FamilyReceipt, "execution-receipt.v2.json", "2", "1", sigverify.ReceiptV1Digest, "noema/receipt/v1+sha256", "\n"},
	{sigverify.FamilyVerdict, "outcome-verdict.v2.json", "2", "1", sigverify.OutcomeVerdictV1Digest, "noema/outcome-verdict/v1+sha256", "\n"},
}

// Every kind with a digest form in contractbound_test.go's table has a new major that says so, and the message the new major's signature covers is fixed-size and carries the label the schema names.
func TestEachKindThatCanExceedTheLimitHasANewMajorSignedInTheDigestForm(t *testing.T) {
	for _, n := range newMajors {
		raw, err := os.ReadFile(filepath.Join("../../../../contracts/schemas", n.schema))
		if err != nil {
			t.Errorf("%s: the new major does not exist: %v", n.schema, err)
			continue
		}
		var d struct {
			ID          string `json:"$id"`
			Description string `json:"description"`
			Properties  struct {
				SchemaVersion struct {
					Pattern string `json:"pattern"`
				} `json:"schema_version"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatalf("%s: %v", n.schema, err)
		}
		if !strings.HasSuffix(d.ID, "/"+n.schema) {
			t.Errorf("%s: $id is %s", n.schema, d.ID)
		}
		if want := `^` + n.major + `\.[0-9]+$`; d.Properties.SchemaVersion.Pattern != want {
			t.Errorf("%s: schema_version pattern %q, want %q", n.schema, d.Properties.SchemaVersion.Pattern, want)
		}
		if !strings.Contains(d.Description, n.label) || !strings.Contains(d.Description, "SHA-256") {
			t.Errorf("%s: the description does not state the digest form and the label %s", n.schema, n.label)
		}
		msg, err := sigverify.SigningMessage(n.kind, bytes.Repeat([]byte("x"), 1<<20))
		if err != nil || !bytes.HasPrefix(msg, []byte(n.label+n.sep)) || len(msg) > 128 {
			t.Errorf("%s: the signed message is %d bytes, prefix ok=%v, err=%v", n.schema, len(msg), bytes.HasPrefix(msg, []byte(n.label+n.sep)), err)
		}
	}
}

// A reader chooses the kind from the schema_version: the new major to its digest kind, every old major to the kind it always had, and anything else to nothing (the document is refused).
func TestTheKindOfADocumentFollowsItsSchemaVersionAndNothingElse(t *testing.T) {
	for _, n := range newMajors {
		got, ok := sigverify.KindForVersion(n.family, n.major+".0")
		if !ok || got != n.kind {
			t.Errorf("%s major %s: %q %v, want %q", n.family, n.major, got, ok, n.kind)
		}
		if got, ok := sigverify.KindForVersion(n.family, n.major+".17"); !ok || got != n.kind {
			t.Errorf("%s %s.17: a minor changes nothing: %q %v", n.family, n.major, got, ok)
		}
		old, ok := sigverify.KindForVersion(n.family, n.oldMaj+".0")
		switch {
		case n.family == sigverify.FamilyDecisionRecord:
			// A Decision Record of an old major is checked by trust/grants under its own label, not by a sigverify kind: it has none here, and the answer for it is "no kind", never the digest kind.
			if ok {
				t.Errorf("%s major %s was given the kind %q", n.family, n.oldMaj, old)
			}
		case !ok || old == n.kind || strings.HasSuffix(string(old), "+sha256"):
			t.Errorf("%s major %s: the old major reads as %q %v; it keeps its full-form kind", n.family, n.oldMaj, old, ok)
		}
		for _, bad := range []string{"", "0.0", "99.0", n.major, n.major + ".", n.major + ".x", " " + n.major + ".0", n.major + ".0 ", n.major + ".0.1", "-" + n.major + ".0", "0" + n.major + ".0", n.major + ".01", n.major + ".00", n.major + ".007"} {
			if k, ok := sigverify.KindForVersion(n.family, bad); ok {
				t.Errorf("%s %q was given the kind %q", n.family, bad, k)
			}
		}
	}
	if _, ok := sigverify.KindForVersion("record-event", "6.0"); ok {
		t.Error("a family that has no digest form was given a kind")
	}
	// the old majors keep exactly the kinds they had
	for fam, want := range map[sigverify.Family]map[string]sigverify.Kind{
		sigverify.FamilyGrant:               {"1.0": sigverify.GrantV1, "2.3": sigverify.GrantV2},
		sigverify.FamilyConfirmationRequest: {"1.0": sigverify.ConfirmationRequestV1},
		sigverify.FamilyReceipt:             {"1.0": sigverify.ReceiptV1},
		sigverify.FamilyVerdict:             {"1.0": sigverify.OutcomeVerdictV1},
	} {
		for v, k := range want {
			if got, ok := sigverify.KindForVersion(fam, v); !ok || got != k {
				t.Errorf("%s %s: %q %v, want %q", fam, v, got, ok, k)
			}
		}
	}
}
