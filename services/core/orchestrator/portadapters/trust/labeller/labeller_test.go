package labeller_test

import (
	"errors"
	"strings"
	"testing"
	"time"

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
		Exponents:       map[string]int{"UAA": 2},
		Fields:          fieldstest.Table(),
		Local:           local(),
	}
}

// local is a SYNTHETIC pack's format: one hour ahead of UTC, the year written only when it is not the year of the reader's clock.
func local() labeller.Local {
	return labeller.Local{Zone: time.FixedZone("synthetic", 3600), Day: "2 Jan", DayOtherYear: "2 Jan 2006", Clock: "15:04", GroupSeparator: ",", GroupSize: 3, MinorMark: map[string]string{"UAA": "."},
		Now: func() time.Time { return time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC) }}
}

// A1972, REQ-AMB-004, AGENT-13: the time is the pack's zone and layout, never the bare UTC instant, and a whole amount is written without its minor part, so the card the person sees may show it.
func TestTimesAndAmountsAreWrittenInThePacksLocalFormat(t *testing.T) {
	l, err := labeller.New(cfg())
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		at    string
		minor int64
		want  string
	}{
		"a whole amount":             {"2026-11-18T09:30:00Z", 2000000, "20,000 UAA to recipient 2, 18 Nov, 10:30, account ending 4321"},
		"a part of a unit":           {"2026-11-18T09:30:00Z", 2000050, "20,000.50 UAA to recipient 2, 18 Nov, 10:30, account ending 4321"},
		"the next day in the zone":   {"2026-11-18T23:30:00Z", 100, "1 UAA to recipient 2, 19 Nov, 00:30, account ending 4321"},
		"another year":               {"2025-12-31T22:59:00Z", 100, "1 UAA to recipient 2, 31 Dec 2025, 23:59, account ending 4321"},
		"this year only in the zone": {"2025-12-31T23:30:00Z", 100, "1 UAA to recipient 2, 1 Jan, 00:30, account ending 4321"},
	} {
		in := separate("cp_2", c.minor)
		in.OccurredAt = contracts.CommonV1Timestamp(c.at)
		if got, err := l.Label(fieldstest.V3(in)); err != nil || got.Display != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got.Display, err, c.want)
		}
	}
	// The reader's clock has already passed into the next year in the pack's zone, though not in UTC.
	newYear := cfg()
	newYear.Local.Now = func() time.Time { return time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC) }
	if l, err = labeller.New(newYear); err != nil {
		t.Fatal(err)
	}
	const lastYear = "1 UAA to recipient 2, 31 Dec 2026, 23:59, account ending 4321"
	in := separate("cp_2", 100)
	in.OccurredAt = "2026-12-31T22:59:00Z"
	if got, err := l.Label(fieldstest.V3(in)); err != nil || got.Display != lastYear {
		t.Errorf("read after the year turned in the zone: %q, %v; want %q", got.Display, err, lastYear)
	}
	unlisted := cfg()
	unlisted.Local.MinorMark = map[string]string{"UAB": "."}
	if l, err = labeller.New(unlisted); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Label(cand("cp_2", 100)); !errors.Is(err, labeller.ErrLabel) {
		t.Errorf("a unit the pack writes no pattern for: %v, want ErrLabel", err)
	}
	for name, tweak := range map[string]func(*labeller.Local){"no zone": func(l *labeller.Local) { l.Zone = nil }, "no day": func(l *labeller.Local) { l.Day = "" }, "no other-year day": func(l *labeller.Local) { l.DayOtherYear = "" },
		"no clock layout": func(l *labeller.Local) { l.Clock = "" }, "no grouping": func(l *labeller.Local) { l.GroupSize = 0 }, "no separator": func(l *labeller.Local) { l.GroupSeparator = "" },
		"no units": func(l *labeller.Local) { l.MinorMark = nil }, "no clock": func(l *labeller.Local) { l.Now = nil }} {
		bad := cfg()
		tweak(&bad.Local)
		if _, err := labeller.New(bad); !errors.Is(err, labeller.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
}

func cand(ref string, minor int64) contracts.CandidatesResponseV3Candidate {
	return fieldstest.V3(separate(ref, minor))
}

func separate(ref string, minor int64) contracts.CandidatesResponseV2Candidate {
	return contracts.CandidatesResponseV2Candidate{CandidateId: "cand_1", ResourceRef: "fin.transaction:TX1", AmountMinor: contracts.MoneyV1MinorAmount(minor), Currency: "UAA",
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
	if want := "1,234,567.89 UAA to recipient 2, 18 Nov, 10:30, account ending 4321"; got.Display != want {
		t.Errorf("display %q, want %q", got.Display, want)
	}
	if got.Attrs["counterparty_ordinal"] != "recipient 2" || got.Attrs["account_last4"] != "account ending 4321" || got.Attrs["amount_minor"] != "1,234,567.89 UAA" {
		t.Errorf("attrs %v", got.Attrs)
	}
	small, _ := l.Label(cand("cp_1", 5))
	if !strings.HasPrefix(small.Display, "0.05 UAA") {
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
	if want := "123.45 " + string(separate("cp_2", 12345).Currency) + " to 2, ending 4321, 18 Nov, 10:30"; err != nil || got.Display != want || got.Attrs["xg"] != "recipient 2" {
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
