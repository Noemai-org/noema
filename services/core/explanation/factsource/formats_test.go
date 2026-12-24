package factsource_test

// EXP-07 (plan revision 3, N7 and N8; INV-14, AGENT-04, AGENT-16; REQ-EXP-002, INV-13): the fact kinds, the money and time words and the account suffix words are data the caller
// supplies from the pack. The core holds none of them: a second, unrelated set gives different facts, a missing or lossy one gives no fact, and nothing is defaulted. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

func otherCfg() factsource.Config {
	return factsource.Config{
		Units:   map[string]factsource.Unit{"XTS": {MinorExponent: 3, Pattern: "{major},{minor} XTS", WholePattern: "{major} XTS"}},
		Formats: factsource.Formats{GroupSeparator: ".", GroupSize: 2, Suffix: "xx{digits}", Time: "Jan 2 at 15h04", TimeOtherYear: "Jan 2, 2006 at 15h04"},
		Kinds:   factsource.Kinds{Amount: "order.total", Suffix: "order.holder", Time: "order.placed", CaseRef: "ticket.ref", CaseTeam: "ticket.team", CaseClock: "ticket.due"},
		Zone:    lagos, OwnerQueues: map[string]string{"Q": "Desk"},
	}
}

func values(fs []contracts.ExplanationFactsV3FactsItem) map[string]string {
	m := map[string]string{}
	for _, f := range fs {
		m[f.Kind] = f.ValueMasked
	}
	return m
}

func TestTheKindsAndTheWordsAreTheCallersData(t *testing.T) {
	p := movement()
	p.Currency, p.AmountMinor = "XTS", 1234050
	facts, unknowns := factsource.MovementFacts(otherCfg(), p, asOf, "source system")
	want := map[string]string{"order.total": "12.34,050 XTS", "order.holder": "xx4321", "order.placed": "Nov 12 at 10h42"}
	got := values(facts)
	if len(unknowns) != 0 || len(got) != len(want) {
		t.Fatalf("facts %v unknowns %+v", got, unknowns)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	p.AmountMinor = 7000
	facts, _ = factsource.MovementFacts(otherCfg(), p, asOf, "source system")
	if v := values(facts)["order.total"]; v != "7 XTS" {
		t.Errorf("whole amount = %q", v)
	}
	cf, cu := factsource.Case(otherCfg(), factsource.CaseRow{ExternalAck: "T-1", OwnerQueue: "Q", CommittedBy: movement().OccurredAt, Status: contracts.EnumsV1FactStatusKNOWN}, asOf, "case system")
	if got := values(cf); len(cu) != 0 || got["ticket.ref"] != "T-1" || got["ticket.team"] != "Desk" || got["ticket.due"] != "Nov 12 at 10h42" {
		t.Errorf("case %v %+v", got, cu)
	}
}

// A pattern that would drop or change a figure, or a time layout that does not tell instants apart, makes no fact: the amount is never shown wrong (INV-13).
func TestAMissingOrLossyFormatGivesNoFactAndNoSource(t *testing.T) {
	unit := func(u factsource.Unit) func(*factsource.Config) {
		return func(c *factsource.Config) { c.Units = map[string]factsource.Unit{"XTA": u} }
	}
	good := factsource.Unit{MinorExponent: 2, Pattern: "XTA {major}.{minor}", WholePattern: "XTA {major}"}
	pat := func(frac, whole string) func(*factsource.Config) {
		u := good
		u.Pattern, u.WholePattern = frac, whole
		return unit(u)
	}
	f := func(edit func(*factsource.Formats)) func(*factsource.Config) {
		return func(c *factsource.Config) { edit(&c.Formats) }
	}
	for name, tc := range map[string]struct {
		edit func(*factsource.Config)
		kind string
	}{
		"no units":                {func(c *factsource.Config) { c.Units = nil }, "item.amount"},
		"no pattern":              {pat("", "XTA {major}"), "item.amount"},
		"no whole pattern":        {pat("XTA {major}.{minor}", ""), "item.amount"},
		"the minor part dropped":  {pat("XTA {major}", "XTA {major}"), "item.amount"},
		"the parts joined":        {pat("XTA {major}{minor}", "XTA {major}"), "item.amount"},
		"a digit in the words":    {pat("XTA {major}.{minor}", "XTA {major}0"), "item.amount"},
		"no unit mark":            {pat("{major}.{minor}", "{major}"), "item.amount"},
		"an unknown placeholder":  {pat("XTA {major}.{minor} {x}", "XTA {major}"), "item.amount"},
		"no group separator":      {f(func(v *factsource.Formats) { v.GroupSeparator = "" }), "item.amount"},
		"a digit as separator":    {f(func(v *factsource.Formats) { v.GroupSeparator = "0" }), "item.amount"},
		"no group size":           {f(func(v *factsource.Formats) { v.GroupSize = 0 }), "item.amount"},
		"no suffix words":         {f(func(v *factsource.Formats) { v.Suffix = "" }), "account"},
		"a suffix with no digits": {f(func(v *factsource.Formats) { v.Suffix = "ending" }), "account"},
		"a digit in the suffix":   {f(func(v *factsource.Formats) { v.Suffix = "ending 9{digits}" }), "account"},
		"no time layout":          {f(func(v *factsource.Formats) { v.Time = "" }), "item.time"},
		"a layout with no date":   {f(func(v *factsource.Formats) { v.Time = "15:04" }), "item.time"},
		"a layout with no time":   {f(func(v *factsource.Formats) { v.Time = "2 Jan" }), "item.time"},
		"twelve hours unmarked":   {f(func(v *factsource.Formats) { v.Time = "3:04 on 2 Jan" }), "item.time"},
		"other year with no year": {f(func(v *factsource.Formats) { v.TimeOtherYear = "15:04 on 2 Jan" }), "item.time"},
	} {
		c := cfg
		tc.edit(&c)
		facts, unknowns := factsource.MovementFacts(c, movement(), asOf, "source system")
		if _, has := byKind(facts)[tc.kind]; has || !hasUnknown(unknowns, tc.kind) {
			t.Errorf("%s: facts %v unknowns %+v", name, values(facts), unknowns)
		}
		if _, err := factsource.NewMovementSource(c, fieldstest.Table(), &readerFake{}); !errors.Is(err, factsource.ErrConfig) {
			t.Errorf("%s: NewMovementSource error %v", name, err)
		}
	}
}

// With no kinds, or kinds that repeat or break explanation-facts.v2, nothing is emitted: a fact is never given a kind of the core's own.
func TestNoKindIsBuiltIn(t *testing.T) {
	for name, edit := range map[string]func(*factsource.Kinds){
		"none":            func(k *factsource.Kinds) { *k = factsource.Kinds{} },
		"one missing":     func(k *factsource.Kinds) { k.CaseClock = "" },
		"two the same":    func(k *factsource.Kinds) { k.Time = k.Amount },
		"not a kind":      func(k *factsource.Kinds) { k.Amount = "Order Total" },
		"too long for id": func(k *factsource.Kinds) { k.Amount = "a123456789012345678901234567890123456789012345678901234567890" },
	} {
		c := cfg
		edit(&c.Kinds)
		facts, unknowns := factsource.MovementFacts(c, movement(), asOf, "source system")
		cf, cu := factsource.Case(c, factsource.CaseRow{ExternalAck: "T-1", Status: contracts.EnumsV1FactStatusKNOWN}, asOf, "case system")
		if len(facts)+len(unknowns)+len(cf)+len(cu) != 0 {
			t.Errorf("%s: %v %v %v %v", name, facts, unknowns, cf, cu)
		}
		if _, err := factsource.NewMovementSource(c, fieldstest.Table(), &readerFake{}); !errors.Is(err, factsource.ErrConfig) {
			t.Errorf("%s: NewMovementSource error %v", name, err)
		}
	}
}
