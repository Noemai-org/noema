package trustport

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A1068 (D2), A905, INV-14, AGENT-04; PCK-07. All data is SYNTHETIC. The currency of a stored candidate is a code of contracts/currencies.json, the one versioned currency table (read here as
// data): the candidate check accepts every code of the table and no code outside it. The pack's declared set is a second filter that the core does not apply yet (the PCK-07 session notes, A1068).

func currencyCodes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../../../contracts/currencies.json")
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

func TestTheCandidateCheckAcceptsTheCodesOfTheCurrencyTableAndNoOther(t *testing.T) {
	row := func(code string) contracts.CandidatesResponseV2Candidate {
		return contracts.CandidatesResponseV2Candidate{Currency: contracts.MoneyV1CurrencyCode(code), Direction: contracts.CandidatesResponseV2CandidateDirectionOUTGOING}
	}
	for _, code := range currencyCodes(t) {
		if !candEnumsOK(row(code)) {
			t.Errorf("%s is in the currency table and the candidate check refuses it", code)
		}
	}
	for _, code := range []string{"", "ZZZ", "zzz", "XX", "ABCD", "usd"} {
		if candEnumsOK(row(code)) {
			t.Errorf("%q is not in the currency table and the candidate check accepts it", code)
		}
	}
}
