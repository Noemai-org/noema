package confirm_test

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// TRU-15 (A1774; REQ-TRU-009, AGENT-16; the review of noema#1610, EL): the loader holds a value to the maximum its own schema states, so the core does not start with an approval age that the schema would refuse.
// The maximum is the schema's (`packs/schemas/approval_evidence.v1.json`), mirrored here and checked against the file. SYNTHETIC documents.
func TestAnApprovalAgeAboveTheSchemasMaximumIsRefusedAndTheMaximumItselfIsRead(t *testing.T) {
	schema, err := os.ReadFile("../../../../packs/schemas/approval_evidence.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties struct {
			MaxAge struct {
				Maximum int64 `json:"maximum"`
			} `json:"max_age_seconds"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &s); err != nil || s.Properties.MaxAge.Maximum < 1 {
		t.Fatalf("the schema's maximum: %v, %+v", err, s)
	}
	max := s.Properties.MaxAge.Maximum
	doc := func(age string) map[string][]byte {
		return map[string][]byte{"p.json": []byte(strings.Replace(goodPolicyDoc, `"max_age_seconds":300`, `"max_age_seconds":`+age, 1))}
	}
	pol, err := confirm.LoadEvidencePolicy(doc(itoa(max)), "p.json", "fin", max)
	if err != nil || pol.MaxAge != time.Duration(max)*time.Second {
		t.Fatalf("the maximum itself: %+v, %v", pol, err)
	}
	if _, err := confirm.LoadEvidencePolicy(doc(itoa(max+1)), "p.json", "fin", max); err == nil {
		t.Errorf("an age of %d seconds, above the schema's maximum %d, was read", max+1, max)
	}
}

// A bound that is not positive reads nothing: the loader fails closed rather than treat a missing bound as "no limit".
func TestABoundThatIsNotPositiveRefusesEveryDocument(t *testing.T) {
	for _, bound := range []int64{0, -1} {
		if _, err := confirm.LoadEvidencePolicy(map[string][]byte{"p.json": []byte(goodPolicyDoc)}, "p.json", "fin", bound); err == nil {
			t.Errorf("a bound of %d read a document", bound)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
