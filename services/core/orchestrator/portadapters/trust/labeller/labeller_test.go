package labeller_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/labeller"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// SYNTHETIC templates in the shape of the pack's (A778 D1: the recipient is its ordinal inside the pack's words).
func cfg() labeller.Config {
	return labeller.Config{
		DisplayTemplate: "{attr:amount_minor} {attr:currency} to recipient {attr:counterparty_ordinal}, {attr:occurred_at}, account ending {attr:account_last4}",
		AttributeLabels: map[string]string{"counterparty_ordinal": "recipient {attr:counterparty_ordinal}", "account_last4": "account ending {attr:account_last4}", "amount_minor": "{attr:amount_minor} {attr:currency}"},
		Exponents:       map[string]int{"NGN": 2},
		Fields:          fieldstest.Table(),
	}
}

func cand(ref string, minor int64) contracts.CandidatesResponseV3Candidate {
	return fieldstest.V3(separate(ref, minor))
}

func separate(ref string, minor int64) contracts.CandidatesResponseV2Candidate {
	return contracts.CandidatesResponseV2Candidate{CandidateId: "cand_1", ResourceRef: "fin.transaction:TX1", AmountMinor: contracts.MoneyV1MinorAmount(minor), Currency: "NGN",
		OccurredAt: "2026-11-18T09:30:00Z", CounterpartyRef: ref, AccountLast4: "4321", Direction: "OUTGOING"}
}

func TestTheRecipientIsShownByItsOrdinalAndNoDigitRunIsLong(t *testing.T) { // REQ-AMB-004, AGENT-13
	l, err := labeller.New(cfg())
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Label(cand("cp_2", 123456789))
	if err != nil {
		t.Fatal(err)
	}
	if want := "1,234,567.89 NGN to recipient 2, 2026-11-18T09:30:00Z, account ending 4321"; got.Display != want {
		t.Errorf("display %q, want %q", got.Display, want)
	}
	if got.Attrs["counterparty_ordinal"] != "recipient 2" || got.Attrs["account_last4"] != "account ending 4321" || got.Attrs["amount_minor"] != "1,234,567.89 NGN" {
		t.Errorf("attrs %v", got.Attrs)
	}
	small, _ := l.Label(cand("cp_1", 5))
	if !strings.HasPrefix(small.Display, "0.05 NGN") {
		t.Errorf("a small amount: %q", small.Display)
	}
}

func TestAConfigurationWithAnUnknownPlaceholderOrNoExponentIsRefused(t *testing.T) {
	bad := cfg()
	bad.DisplayTemplate = "{attr:counterparty_display}" // the name is not a field of v2
	if _, err := labeller.New(bad); !errors.Is(err, labeller.ErrConfig) {
		t.Errorf("an unknown placeholder: %v", err)
	}
	bad = cfg()
	bad.Exponents = nil
	if _, err := labeller.New(bad); !errors.Is(err, labeller.ErrConfig) {
		t.Errorf("no exponents: %v", err)
	}
}

func TestACandidateTheTemplatesCannotBeRenderedOverIsRefused(t *testing.T) {
	l, _ := labeller.New(cfg())
	usd := separate("cp_1", 100)
	usd.Currency = "USD"
	other := fieldstest.V3(usd)
	for name, c := range map[string]contracts.CandidatesResponseV3Candidate{"a name for a ref": cand("A. Synthetic", 100), "no ref": cand("", 100), "a currency with no exponent": other} {
		if _, err := l.Label(c); !errors.Is(err, labeller.ErrLabel) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A1108: the placeholders are the pack's own field names, and each is filled by the role the pack gave it. A party's name is no placeholder, and with no field table nothing is labelled.
func TestThePlaceholdersAreThePacksFieldNamesFilledByRole(t *testing.T) {
	renamed := strings.NewReplacer(`"amount_minor"`, `"xa"`, `"currency"`, `"xb"`, `"counterparty_ordinal"`, `"xg"`, `"account_last4"`, `"xf"`).Replace(fieldstest.Pack)
	table, err := candidatefields.Parse([]byte(renamed))
	if err != nil {
		t.Fatal(err)
	}
	c := cfg()
	c.Fields = table
	c.DisplayTemplate = "{attr:xa} {attr:xb} to {attr:xg}, ending {attr:xf}, {attr:occurred_at}"
	c.AttributeLabels = map[string]string{"xg": "recipient {attr:xg}"}
	l, err := labeller.New(c)
	if err != nil {
		t.Fatal(err)
	}
	row := cand("cp_2", 12345)
	rename := map[contracts.CandidatesResponseV3Key]contracts.CandidatesResponseV3Key{"amount_minor": "xa", "currency": "xb", "counterparty_ordinal": "xg", "account_last4": "xf"}
	for i, a := range row.Attributes {
		if to, ok := rename[a.Key]; ok {
			row.Attributes[i].Key = to
		}
	}
	got, err := l.Label(row)
	if want := "123.45 " + string(separate("cp_2", 12345).Currency) + " to 2, ending 4321, 2026-11-18T09:30:00Z"; err != nil || got.Display != want || got.Attrs["xg"] != "recipient 2" {
		t.Fatalf("label %+v, err %v, want %q", got, err, want)
	}
	for name, bad := range map[string]labeller.Config{
		"a name the pack no longer has": func() labeller.Config { b := c; b.DisplayTemplate = "{attr:amount_minor}"; return b }(),
		"the party's name":              func() labeller.Config { b := c; b.DisplayTemplate = "{attr:counterparty}"; return b }(),
		"no field table":                func() labeller.Config { b := c; b.Fields = candidatefields.Table{}; return b }(),
	} {
		if _, err := labeller.New(bad); !errors.Is(err, labeller.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
}
