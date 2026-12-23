package candidates_api

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// NEU-03 (A1398; A1385, A1068, A905, INV-14, AGENT-04, PCK-07). All data is SYNTHETIC. The unit of a candidate or of a quantity range is a unit the loaded pack declares in `units[]`: the reader
// accepts every unit the pack declares and none outside it, and it reads no generated money type, because which units exist is a pack's to say, not the core's.

func TestTheReaderAcceptsTheUnitsOfThePackAndNoOther(t *testing.T) {
	r := Reader{cfg: Config{Fields: fieldstest.Table()}}
	units := fieldstest.Table().Units()
	if len(units) == 0 {
		t.Fatal("the test pack declares no unit")
	}
	for _, code := range units {
		if !r.unitOK(code) || !r.moneyOK(1, code) {
			t.Errorf("%s is a unit of the pack and the reader refuses it", code)
		}
	}
	for _, code := range []string{"", "ZZZ", "zzz", "XX", "ABCD", "usd", "A1B", "\n", "UAA\n", " UAA", "UA"} {
		if slices.Contains(units, code) {
			continue
		}
		if r.unitOK(code) || r.moneyOK(1, code) {
			t.Errorf("%q is not a unit of the pack and the reader accepts it", code)
		}
	}
}

func TestTheReaderHoldsAnAmountToTheIntegerBoundOfMoneyV2(t *testing.T) {
	r := Reader{cfg: Config{Fields: fieldstest.Table()}}
	unit := fieldstest.Table().Units()[0]
	for amount, want := range map[int64]bool{0: true, 1: true, maxMinorAmount: true, maxMinorAmount + 1: false, -1: false, -1 << 63: false} {
		if got := r.moneyOK(amount, unit); got != want {
			t.Errorf("amount %d: accepted = %v, want %v", amount, got, want)
		}
	}
}

func TestTheReaderSourceNamesNoGeneratedMoneyTypeAndNoUnitCode(t *testing.T) {
	raw, err := os.ReadFile("reader.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"MoneyV1", "money.v1"} {
		if strings.Contains(string(raw), word) {
			t.Errorf("reader.go names %q: the units are the pack's", word)
		}
	}
	// A unit code is three capital letters in a string literal: the reader writes none, because which units exist is the pack's to say.
	if found := regexp.MustCompile(`"[A-Z]{3}"`).FindString(string(raw)); found != "" {
		t.Errorf("reader.go writes a unit code: %s", found)
	}
}
