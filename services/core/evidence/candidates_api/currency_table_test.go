package candidates_api

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// A1068 (D2), A905, INV-14, AGENT-04; PCK-07. All data is SYNTHETIC. The currency of a candidate or of an amount range is a code of contracts/currencies.json, the one versioned currency table
// (read here as data): the reader accepts every code of the table and no code outside it. The pack's declared set is a second filter that the core does not apply yet (the PCK-07 session notes, A1068).

func currencyTable(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the currency table: %v", err)
	}
	var table struct {
		Currencies map[string]json.RawMessage `json:"currencies"`
	}
	if err := json.Unmarshal(raw, &table); err != nil || len(table.Currencies) == 0 {
		t.Fatalf("the currency table is not usable: %v", err)
	}
	codes := make([]string, 0, len(table.Currencies))
	for code := range table.Currencies {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func TestTheReaderAcceptsTheCodesOfTheCurrencyTableAndNoOther(t *testing.T) {
	for _, code := range currencyTable(t, "../../../../contracts/currencies.json") {
		if !currencyOK(code) || !moneyOK(1, code) {
			t.Errorf("%s is in the currency table and the reader refuses it", code)
		}
	}
	for _, code := range []string{"", "ZZZ", "zzz", "XX", "ABCD", "usd", "A1B", "\n"} {
		if currencyOK(code) || moneyOK(1, code) {
			t.Errorf("%q is not in the currency table and the reader accepts it", code)
		}
	}
}
