package understanding

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// A1068 (D2), A905, INV-14, AGENT-04; PCK-07. All data is SYNTHETIC. The currency a Quantity slot may name is a code of contracts/currencies.json, the one versioned currency table (read
// here as data): the gate accepts every code of the table and no code outside it, and it carries no list of its own. A code in the table that a pack does not declare is the pack view's
// refusal, not this gate's (the pack's `units[]` is not read by the core yet: the PCK-07 session notes, A1068).

// currencyTable reads the codes of contracts/currencies.json.
func currencyTable(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the currency table: %v", err)
	}
	var table struct {
		Currencies map[string]struct {
			Exponent *int `json:"exponent"`
		} `json:"currencies"`
	}
	if err := json.Unmarshal(raw, &table); err != nil || len(table.Currencies) == 0 {
		t.Fatalf("the currency table is not usable: %v", err)
	}
	codes := make([]string, 0, len(table.Currencies))
	for code, c := range table.Currencies {
		if c.Exponent == nil {
			t.Fatalf("%s has no exponent", code)
		}
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func TestTheQuantityGateAcceptsTheCodesOfTheCurrencyTableAndNoOther(t *testing.T) {
	for _, code := range currencyTable(t, "../../../contracts/currencies.json") {
		if !currencyUnit(code) {
			t.Errorf("%s is in the currency table and the gate refuses it", code)
		}
	}
	for _, code := range []string{"", "ZZZ", "zzz", "XX", "ABCD", "usd", "A1B", "\n", "fin.unit.points"} {
		if currencyUnit(code) {
			t.Errorf("%q is not in the currency table and the gate accepts it as a currency", code)
		}
	}
}
