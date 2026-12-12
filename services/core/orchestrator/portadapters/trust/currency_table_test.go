package trustport

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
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
	node := CandidateNode{ResourceKind: "test.item", Fields: fieldstest.Table(), Permitted: map[string][]string{"direction": {"OUTGOING"}}}
	row := func(code string) contracts.CandidatesResponseV3Candidate {
		return fieldstest.V3(contracts.CandidatesResponseV2Candidate{CandidateId: "cand_cur01", ResourceRef: "test.item:C1", OccurredAt: "2026-11-18T09:30:00Z",
			Currency: contracts.MoneyV1CurrencyCode(code), Direction: contracts.CandidatesResponseV2CandidateDirectionOUTGOING, AccountLast4: "4321", CounterpartyRef: "cp_1",
			RecipientMatch: contracts.CandidatesResponseV2CandidateRecipientMatch{Numerator: 1, Denominator: 1}})
	}
	for _, code := range currencyCodes(t) {
		if !candidateOK(row(code), node) {
			t.Errorf("%s is in the currency table and the candidate check refuses it", code)
		}
	}
	for _, code := range []string{"", "ZZZ", "zzz", "XX", "ABCD", "usd"} {
		if candidateOK(row(code), node) {
			t.Errorf("%q is not in the currency table and the candidate check accepts it", code)
		}
	}
}
