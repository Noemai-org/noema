package main

// A1152, A1173, A1151 (REQ-EXP-002, REQ-TST-006; INV-14, AGENT-04, AGENT-16): the explainer's facts source is made from the pack, never from a literal in the core. The vocabulary is the one the
// manifest pins, the units and the locale formats are the pack document's own, the zone is the explainer's setting, and a part the pack does not carry is a named gap, not an error and not
// a stand-in. Every value is SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const factsVocabulary = `{"schema_version":"1.0","pack_id":"tst","label":"SYNTHETIC","fact_kinds":[
 {"id":"item.amount","grouping":"subject.amount","unit_ref":"XTA"},{"id":"account","grouping":"subject.identifier_suffix"},{"id":"item.time","grouping":"subject.time"},
 {"id":"case.ref","grouping":"case.reference"},{"id":"case.team","grouping":"case.team"},{"id":"case.clock","grouping":"case.committed_time"}],
 "identifier_suffix_word":{"en":"ending"}}`

const factsPackWith = `{"schema_version":"2.0","pack_id":"tst","understanding":{"locales":[{"code":"en-XT"}]},
 "units":[{"code":"XTA","minor_exponent":2,"display_patterns":["XTA {major}.{minor}","XTA {major}"]}],
 "locale_formats":[{"locale":"en","number":"#,###","date":"D MMM YYYY","time":"HH:mm"}]}`

func factsVerified(vocabulary, pack string) VerifiedSource {
	return func(Env) (packload.Pack, error) {
		p := packload.Pack{Pack: []byte(pack)}
		if vocabulary != "" {
			p.ExplanationVocabulary = []byte(vocabulary)
		}
		return p, nil
	}
}

func TestTheFactsConfigIsMadeFromTheVocabularyTheUnitsAndTheLocaleFormatsOfThePack(t *testing.T) {
	zone := time.FixedZone("SYN", 3600)
	cfg, err := factsFromVerified(factsVerified(factsVocabulary, factsPackWith))(Env{}, []byte(factsPackWith), "en-NG", zone)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Kinds.Amount != "item.amount" || cfg.Kinds.CaseTeam != "case.team" || cfg.Zone != zone || cfg.Units["XTA"].MinorExponent != 2 || cfg.Formats.Suffix != "ending {digits}" {
		t.Errorf("config %+v", cfg)
	}
}

func TestAPartThePackDoesNotCarryIsANamedGapNeverAnErrorAndNeverALiteral(t *testing.T) {
	noFormats := strings.Replace(factsPackWith, `"locale_formats"`, `"x_locale_formats"`, 1)
	for name, c := range map[string]struct{ vocabulary, pack, gap string }{
		"no vocabulary":     {"", factsPackWith, "explanation_vocabulary"},
		"no locale formats": {factsVocabulary, noFormats, "locale_formats"},
	} {
		_, err := factsFromVerified(factsVerified(c.vocabulary, c.pack))(Env{}, []byte(c.pack), "en-NG", time.UTC)
		gap, ok := factsGapOf(err)
		if !ok || gap != "explainer: the pack lacks "+c.gap {
			t.Errorf("%s: gap %q (%v), err %v", name, gap, ok, err)
		}
	}
}
