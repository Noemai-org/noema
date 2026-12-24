package trustport

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// NEU-03 (A1398; A1385, A1068, A905, INV-14, AGENT-04; PCK-07). All data is SYNTHETIC. The unit of a stored candidate is a unit the loaded pack declares in `units[]` (the test table declares UAA and UAB):
// the candidate check accepts every unit of the pack and no code outside it. The core holds no unit of its own.

func TestTheCandidateCheckAcceptsTheUnitsOfThePackAndNoOther(t *testing.T) {
	node := CandidateNode{ResourceKind: "test.item", Fields: fieldstest.Table(), Permitted: map[string][]string{"direction": {"OUTGOING"}}}
	row := func(code string) contracts.CandidatesResponseV3Candidate {
		return fieldstest.V3(contracts.CandidatesResponseV2Candidate{CandidateId: "cand_cur01", ResourceRef: "test.item:C1", OccurredAt: "2026-11-18T09:30:00Z",
			Currency: contracts.MoneyV1CurrencyCode(code), Direction: contracts.CandidatesResponseV2CandidateDirectionOUTGOING, AccountLast4: "4321", CounterpartyRef: "cp_1",
			RecipientMatch: contracts.CandidatesResponseV2CandidateRecipientMatch{Numerator: 1, Denominator: 1}})
	}
	units := fieldstest.Table().Units()
	if len(units) == 0 {
		t.Fatal("the test pack declares no unit")
	}
	for _, code := range units {
		if !candidateOK(row(code), node) {
			t.Errorf("%s is a unit of the pack and the candidate check refuses it", code)
		}
	}
	for _, code := range []string{"", "ZZZ", "zzz", "XX", "ABCD", "usd", "UAC"} {
		if candidateOK(row(code), node) {
			t.Errorf("%q is not a unit of the pack and the candidate check accepts it", code)
		}
	}
}
