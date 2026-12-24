package factsource_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// SYNTHETIC. EXP-07 slice 2 (A909, A922; REQ-EXP-001, INV-13, INV-14, AGENT-04, AGENT-16): the units and the locale formats come from the pack's own members,
// pack.v2 `units` and `locale_formats` (noema#1174). The pattern syntax is this package's to define (the contract leaves it to the explanation renderer).

func unitItem(code string, exp int, patterns ...string) contracts.PackV3UnitsItem {
	return contracts.PackV3UnitsItem{Code: code, MinorExponent: int64(exp), DisplayPatterns: patterns}
}

func TestUnitsComeFromThePacksUnits(t *testing.T) {
	got, err := factsource.UnitsFromPack([]contracts.PackV3UnitsItem{
		unitItem("XTA", 2, "XTA {major}", "XTA {major}.{minor}"),
		unitItem("XTS", 0, "{major} XTS"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]factsource.Unit{
		"XTA": {MinorExponent: 2, Pattern: "XTA {major}.{minor}", WholePattern: "XTA {major}"},
		"XTS": {MinorExponent: 0, WholePattern: "{major} XTS"},
	}
	if len(got) != len(want) || got["XTA"] != want["XTA"] || got["XTS"] != want["XTS"] {
		t.Fatalf("%+v", got)
	}
}

// A1972: a label writes the minor part after the mark the pack's own pattern puts there; a unit with no minor part has none.
func TestTheMinorMarkIsWhatThePatternPutsBetweenTheTwoParts(t *testing.T) {
	got, err := factsource.UnitsFromPack([]contracts.PackV3UnitsItem{
		unitItem("XTA", 2, "XTA {major}", "XTA {major}.{minor}"),
		unitItem("XTB", 2, "{major} XTB", "{major},{minor} XTB"),
		unitItem("XTS", 0, "{major} XTS"),
	})
	if err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]string{"XTA": ".", "XTB": ",", "XTS": ""} {
		if mark := got[code].MinorMark(); mark != want {
			t.Errorf("%s: %q; want %q", code, mark, want)
		}
	}
}

func TestAUnitTheCoreCannotWriteIsRefusedNeverGuessed(t *testing.T) {
	for name, items := range map[string][]contracts.PackV3UnitsItem{
		"no pattern with minor for an exponent of 2": {unitItem("XTA", 2, "XTA {major}")},
		"no whole pattern":                           {unitItem("XTA", 2, "XTA {major}.{minor}")},
		"a pattern without major":                    {unitItem("XTA", 2, "XTA", "XTA {major}.{minor}")},
		"the mark of another unit":                   {unitItem("USD", 2, "XTA {major}", "XTA {major}.{minor}")},
		"no mark at all":                             {unitItem("XTA", 2, "{major}", "{major}.{minor}")},
		"a digit in the written text":                {unitItem("XTA", 2, "NGN2 {major}", "NGN2 {major}.{minor}")},
		"the same code twice":                        {unitItem("XTA", 0, "XTA {major}"), unitItem("XTA", 0, "XTA {major}")},
		"nothing":                                    nil,
	} {
		if _, err := factsource.UnitsFromPack(items); !errors.Is(err, factsource.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func localeItem(locale, date, tm, number string) contracts.PackV3LocaleFormatsItem {
	return contracts.PackV3LocaleFormatsItem{Locale: locale, Date: date, Time: tm, Number: number}
}

func TestFormatsComeFromTheLocalesFormats(t *testing.T) {
	items := []contracts.PackV3LocaleFormatsItem{
		localeItem("en", "D MMM YYYY", "HH:mm", "#,###"),
		localeItem("en-NG", "DD/MM/YYYY", "hh:mm A", "# ###"),
	}
	got, err := factsource.FormatsFromPack("en-NG", items)
	if err != nil {
		t.Fatal(err)
	}
	if got.GroupSeparator != " " || got.GroupSize != 3 || got.Time != "02/01 03:04 PM" || got.TimeOtherYear != "02/01/2006 03:04 PM" {
		t.Fatalf("%+v", got)
	}
	if got.Suffix != "" {
		t.Fatalf("the pack has no suffix word, so none is made up: %q", got.Suffix)
	}
	// A locale without its own entry falls back to its language, and to nothing else.
	fall, err := factsource.FormatsFromPack("en-GB", items)
	if err != nil || fall.GroupSeparator != "," || fall.Time != "2 Jan 15:04" || fall.TimeOtherYear != "2 Jan 2006 15:04" {
		t.Fatalf("%+v %v", fall, err)
	}
	if _, err := factsource.FormatsFromPack("fr", items); !errors.Is(err, factsource.ErrConfig) {
		t.Fatalf("a locale the pack has no format for gets none: %v", err)
	}
}

func TestAFormatTheCoreCannotReadIsRefused(t *testing.T) {
	for name, it := range map[string]contracts.PackV3LocaleFormatsItem{
		"no year in the date":           localeItem("en", "D MMM", "HH:mm", "#,###"),
		"two years":                     localeItem("en", "YYYY YYYY", "HH:mm", "#,###"),
		"a word in the date":            localeItem("en", "D of MMM YYYY", "HH:mm", "#,###"),
		"a digit in the time":           localeItem("en", "D MMM YYYY", "HH:30", "#,###"),
		"no minute":                     localeItem("en", "D MMM YYYY", "HH", "#,###"),
		"no group separator":            localeItem("en", "D MMM YYYY", "HH:mm", "####"),
		"a letter as the separator":     localeItem("en", "D MMM YYYY", "HH:mm", "#x###"),
		"a digit as the separator":      localeItem("en", "D MMM YYYY", "HH:mm", "#1###"),
		"two separators":                localeItem("en", "D MMM YYYY", "HH:mm", "#,###,###"),
		"no digits after the separator": localeItem("en", "D MMM YYYY", "HH:mm", "#,"),
	} {
		if _, err := factsource.FormatsFromPack("en", []contracts.PackV3LocaleFormatsItem{it}); !errors.Is(err, factsource.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Review of noema#1232: two kinds that become the same fact id are one fact id twice.
func TestTwoKindsThatMakeTheSameFactIDAreRefused(t *testing.T) {
	c := cfg
	c.Kinds.Amount, c.Kinds.Suffix = "pay.x", "pay_x"
	if err := c.Validate(); !errors.Is(err, factsource.ErrConfig) {
		t.Fatalf("%v", err)
	}
}
