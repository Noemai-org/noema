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

// AMB-03 (REQ-AMB-004, REQ-AMB-005; AGENT-13): the label of a candidate may show the other party's last four digits, which a source may leave out. SYNTHETIC wording and field name.
func suffixCfg(t *testing.T) labeller.Config {
	t.Helper()
	table, err := candidatefields.Parse([]byte(strings.Replace(fieldstest.Pack, `"candidate_features":[`, `"candidate_features":[{"key":"xz","value_type":"STRING","source_role":"PARTY_CONTAINER_SUFFIX"},`, 1)))
	if err != nil {
		t.Fatalf("a pack that binds the role: %v", err)
	}
	c := cfg()
	c.Fields = table
	c.DisplayTemplate, c.FallbackTemplate = "{attr:amount_minor}, {attr:occurred_at}, to one ending {attr:xz}", "{attr:amount_minor}, {attr:occurred_at}, from one ending {attr:account_last4}"
	c.AttributeLabels = map[string]string{"xz": "one ending {attr:xz}", "occurred_at": "{attr:occurred_at}"}
	return c
}

func withSuffix(v string) contracts.CandidatesResponseV3Candidate {
	c := cand("cp_1", 100)
	c.Attributes = append(c.Attributes, contracts.CandidatesResponseV3Attribute{Key: "xz", ValueType: contracts.CandidatesResponseV3AttributeValueTypeSTRING, Value: contracts.CandidatesResponseV3AttributeValue(`"` + v + `"`)})
	return c
}

func TestAMB03AValueTheSourceLeftOutIsInNoLabel(t *testing.T) {
	l, err := labeller.New(suffixCfg(t))
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Label(withSuffix("3334"))
	if err != nil || got.Display != "1, 18 Nov, 10:30, to one ending 3334" || got.Attrs["xz"] != "one ending 3334" || len(got.Attrs) != 2 {
		t.Errorf("stated: %+v, %v", got, err)
	}
	got, err = l.Label(cand("cp_1", 100))
	if _, offered := got.Attrs["xz"]; err != nil || got.Display != "1, 18 Nov, 10:30, from one ending 4321" || offered || got.Attrs["occurred_at"] != "18 Nov, 10:30" {
		t.Errorf("left out: %+v, %v", got, err)
	}
	for _, bad := range []string{"", "334", "33340", "33a4"} {
		if _, err := l.Label(withSuffix(bad)); !errors.Is(err, labeller.ErrLabel) {
			t.Errorf("%q: %v, want ErrLabel", bad, err)
		}
	}
}

func TestAMB03ATemplateThatMayMissAValueNeedsThePacksOther(t *testing.T) {
	for name, edit := range map[string]func(*labeller.Config){
		"no other template":                  func(c *labeller.Config) { c.FallbackTemplate = "" },
		"a blank one":                        func(c *labeller.Config) { c.FallbackTemplate = "  " },
		"the other needs the value too":      func(c *labeller.Config) { c.FallbackTemplate = "one ending {attr:xz}" },
		"the other names an unknown field":   func(c *labeller.Config) { c.FallbackTemplate = "one ending {attr:nope}" },
		"the display names an unknown field": func(c *labeller.Config) { c.DisplayTemplate = "one ending {attr:nope}" },
		"the pack does not bind the role":    func(c *labeller.Config) { c.Fields = fieldstest.Table() },
	} {
		c := suffixCfg(t)
		edit(&c)
		if _, err := labeller.New(c); !errors.Is(err, labeller.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	c := suffixCfg(t)
	c.DisplayTemplate, c.FallbackTemplate = c.FallbackTemplate, ""
	if _, err := labeller.New(c); err != nil {
		t.Errorf("a display that needs no such value needs no other template: %v", err)
	}
}
