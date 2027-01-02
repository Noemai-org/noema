package signoutage_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signoutage"
)

// SEC-24, A2133 (REQ-AUD-001; AGENT-15): the classes of the port are the classes of the contract, no more and no fewer. A class the contract lacks would be refused by the schema when the summary is
// written, and the summary would never be; a class the port lacks would be a refusal nobody reports.
func TestTheClassesAreTheContractsClasses(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "record-event.v4.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var want []string
	for k := range schema.Defs["SigningRefusedCounts"].Properties {
		want = append(want, k)
	}
	sort.Strings(want)
	var got []string
	for _, c := range signoutage.Classes() {
		got = append(got, string(c))
		if !c.Valid() {
			t.Errorf("%s is listed and is not valid", c)
		}
	}
	sort.Strings(got)
	if len(want) != 4 || len(got) != len(want) {
		t.Fatalf("the contract lists %v, the port %v", want, got)
	}
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("the contract lists %v, the port %v", want, got)
		}
	}
}

func TestAClassOutsideTheSetIsNotValid(t *testing.T) {
	for _, c := range []signoutage.Class{"", "grant_issuance", "CONFIRMATION_SIGNING", "GRANT_ISSUANCE ", "KEY_SERVICE_DOWN"} {
		if c.Valid() {
			t.Errorf("%q is valid", c)
		}
	}
}

func TestJoinKeepsBothFailuresVisible(t *testing.T) {
	signing, report := errors.New("signing"), errors.New("report")
	if got := signoutage.Join(signing, nil); got != signing {
		t.Errorf("no report failure must leave the signing failure as it is, got %v", got)
	}
	both := signoutage.Join(signing, report)
	if !errors.Is(both, signing) || !errors.Is(both, report) {
		t.Errorf("the joined error hides one of the failures: %v", both)
	}
}
