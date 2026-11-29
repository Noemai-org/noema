package contracts_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The one parser of the resource reference `<vertical>.<kind>:<id>` (common.v1.json#ResourceRef; ruling A785, interim, relayed; REQ-VER-001; INV-14). The outcome request builder takes the
// whole reference for the epoch read and the id part for the case lookup from this parser, and names no vertical or kind word. Every value is SYNTHETIC.

func TestParseResourceRefSplitsTheReferenceIntoVerticalKindAndID(t *testing.T) {
	for ref, want := range map[string][3]string{
		"syn.thing:TX1":                        {"syn", "thing", "TX1"},
		"fin.transaction:TX88213":              {"fin", "transaction", "TX88213"},
		"a1.k_2:a.b-c_d":                       {"a1", "k_2", "a.b-c_d"},
		"syn.thing:" + strings.Repeat("Z", 64): {"syn", "thing", strings.Repeat("Z", 64)},
	} {
		v, k, id, err := contracts.ParseResourceRef(ref)
		if err != nil || [3]string{v, k, id} != want {
			t.Errorf("%q: got (%q, %q, %q), %v; want %v", ref, v, k, id, err, want)
		}
	}
}

func TestParseResourceRefRefusesWhatIsNotAReference(t *testing.T) {
	for name, ref := range map[string]string{
		"empty":          "",
		"a bare id":      "TX1",
		"no vertical":    "thing:TX1",
		"no kind":        "syn.:TX1",
		"empty vertical": ".thing:TX1",
		"no id":          "syn.thing:",
		"a second colon": "syn.thing:a:b",
		"a space":        "syn.thing:TX 1",
		"a control":      "syn.thing:TX\x001",
		"a newline":      "syn.thing:TX1\n",
		"upper vertical": "Syn.thing:TX1",
		"no colon":       "syn.thing.TX1",
		"id too long":    "syn.thing:" + strings.Repeat("Z", 65),
	} {
		if v, k, id, err := contracts.ParseResourceRef(ref); !errors.Is(err, contracts.ErrResourceRef) || v != "" || k != "" || id != "" {
			t.Errorf("%s: got (%q, %q, %q), %v; want ErrResourceRef and nothing else", name, v, k, id, err)
		}
	}
}

// The contract is the authority: the parser and common.v1.json#ResourceRef accept and refuse the same strings. Read from the contract, so a change to the pattern fails here.
func TestTheParserAgreesWithTheContractsResourceRef(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "common.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	pattern := doc.Defs["ResourceRef"].Pattern
	if pattern == "" {
		t.Fatal("common.v1.json has no ResourceRef pattern: the test is looking in the wrong place")
	}
	contract := regexp.MustCompile(pattern)
	for _, ref := range []string{"syn.thing:TX1", "fin.transaction:TX88213", "a1.k_2:a.b-c_d", "syn.thing:" + strings.Repeat("Z", 64), "", "TX1", "syn.thing:a:b", "syn.thing:TX 1", "Syn.thing:TX1", "syn.thing:" + strings.Repeat("Z", 65), "syn.:TX1"} {
		_, _, _, perr := contracts.ParseResourceRef(ref)
		if (perr == nil) != contract.MatchString(ref) {
			t.Errorf("%q: parser error %v, contract match %v; want the same answer", ref, perr, contract.MatchString(ref))
		}
	}
}
