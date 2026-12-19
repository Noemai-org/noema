package tripwire_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

// EXE-13 (N6; REQ-EXE-008, REQ-OPS-002; INV-03, INV-14, AGENT-16; A828.5, A833; SYNTHETIC): the rules are pack data. Every number and name in the documents below is made up for the test;
// no Founder value is in the repository's code, and the shipped pack carries no rule until the Founders supply values.

func doc(rules string) string {
	return `{"schema_version":"1.0","pack_id":"x","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic test","rules":[` + rules + `]}`
}

const capRule = `{"id":"x.trip.cap","signal":"INJECTION_SURGE","threshold":5,"window_ms":60000,"scope":{"kind":"CAPABILITY","key":"x.cap.alpha"},"distinct_principals":2}`
const tenantWideRule = `{"id":"x.trip.chain","signal":"CHAIN_VERIFICATION_FAILURE","threshold":1,"window_ms":60000,"scope":{"kind":"TENANT"}}`

func load(t *testing.T, s string) (*tripwire.Set, error) {
	t.Helper()
	return tripwire.LoadRules(strings.NewReader(s), "x")
}

func TestARulesDocumentWithTheRulesLoadsAndTheThresholdComesFromTheDocument(t *testing.T) { // AGENT-16
	set, err := load(t, doc(capRule))
	if err != nil {
		t.Fatalf("%v", err)
	}
	rs := set.Rules()
	if len(rs) != 1 || rs[0].Threshold != 5 || rs[0].WindowMS != 60000 || rs[0].DistinctPrincipals != 2 || rs[0].Scope != (brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}) {
		t.Fatalf("rules %+v", rs)
	}
	// the same count, a different document: a different outcome, so the threshold is not in code
	other, err := load(t, doc(strings.Replace(capRule, `"threshold":5`, `"threshold":9`, 1)))
	if err != nil {
		t.Fatalf("%v", err)
	}
	obs := []tripwire.Observation{{Signal: tripwire.SignalInjectionSurge, Count: 6, Principals: 2}}
	if got := set.Evaluate(obs); len(got) != 1 || got[0].RuleID != "x.trip.cap" {
		t.Fatalf("fired %+v", got)
	}
	if got := other.Evaluate(obs); len(got) != 0 {
		t.Fatalf("a higher threshold in the document must not fire: %+v", got)
	}
}

func TestADocumentWithNoRuleIsRefused(t *testing.T) { // AGENT-16: a missing pack member never reads as "no tripwire needed"
	if _, err := load(t, doc("")); !errors.Is(err, tripwire.ErrNoRules) {
		t.Fatalf("%v", err)
	}
}

func TestADocumentThatIsNotExactlyTheContractIsRefused(t *testing.T) { // AGENT-15, AGENT-16
	bad := map[string]string{
		"not json":                     `{`,
		"an unknown member":            strings.Replace(doc(capRule), `"source"`, `"extra":1,"source"`, 1),
		"an unknown rule field":        doc(strings.Replace(capRule, `"threshold":5`, `"threshold":5,"default":true`, 1)),
		"another pack":                 strings.Replace(doc(capRule), `"pack_id":"x"`, `"pack_id":"y"`, 1),
		"the owner is not the Founder": strings.Replace(doc(capRule), `"owner":"Founder"`, `"owner":"Agent"`, 1),
		"no label":                     strings.Replace(doc(capRule), `"label":"SYNTHETIC",`, ``, 1),
		"a bad label":                  strings.Replace(doc(capRule), `"SYNTHETIC"`, `"FINAL"`, 1),
		"an unknown signal":            doc(strings.Replace(capRule, `INJECTION_SURGE`, `SOMETHING_ELSE`, 1)),
		"a zero threshold":             doc(strings.Replace(capRule, `"threshold":5`, `"threshold":0`, 1)),
		"a zero window":                doc(strings.Replace(capRule, `"window_ms":60000`, `"window_ms":0`, 1)),
		"a float threshold":            doc(strings.Replace(capRule, `"threshold":5`, `"threshold":5.5`, 1)),
		"a duplicate rule id":          doc(capRule + "," + capRule),
		"a principal scope":            doc(strings.Replace(capRule, `"kind":"CAPABILITY","key":"x.cap.alpha"`, `"kind":"PRINCIPAL","key":"agent_a"`, 1)),
		"a tenant scope with a key":    doc(strings.Replace(tenantWideRule, `"kind":"TENANT"`, `"kind":"TENANT","key":"k"`, 1)),
		"trailing content":             doc(capRule) + `{}`,
	}
	for name, s := range bad {
		t.Run(name, func(t *testing.T) {
			set, err := load(t, s)
			if err == nil || set != nil {
				t.Fatalf("accepted: %v", set)
			}
		})
	}
}

func TestARuleOnTheWholeTenantIsRefusedOnEverySignal(t *testing.T) { // A1529: a pack rule never engages the whole tenant; the Record verifier's own halt is unchanged
	for _, sig := range []string{"CHAIN_VERIFICATION_FAILURE", "INJECTION_SURGE", "STALE_VERSION_REJECTIONS"} {
		d := doc(strings.Replace(tenantWideRule, `CHAIN_VERIFICATION_FAILURE`, sig, 1))
		if set, err := load(t, d); err == nil || set != nil {
			t.Fatalf("a tenant-wide rule on %s was accepted", sig)
		}
	}
	if set, err := load(t, doc(capRule+","+tenantWideRule)); err == nil || set != nil {
		t.Fatal("a tenant-wide rule beside a good one was accepted")
	}
}

func TestARuleWiderThanOnePrincipalNeedsADistinctPrincipalsMember(t *testing.T) { // A833
	if _, err := load(t, doc(strings.Replace(capRule, `,"distinct_principals":2`, ``, 1))); err == nil {
		t.Fatal("a capability rule with no distinct_principals was accepted")
	}
	if _, err := load(t, doc(strings.Replace(capRule, `"distinct_principals":2`, `"distinct_principals":0`, 1))); err == nil {
		t.Fatal("distinct_principals of zero was accepted")
	}
}

func TestADistinctPrincipalsRuleDoesNotFireOnOnePrincipalAlone(t *testing.T) { // A833: one noisy or hostile principal cannot brake a capability for everyone
	set, err := load(t, doc(capRule))
	if err != nil {
		t.Fatalf("%v", err)
	}
	if got := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalInjectionSurge, Count: 500, Principals: 1}}); len(got) != 0 {
		t.Fatalf("one principal fired a capability rule: %+v", got)
	}
	if got := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalInjectionSurge, Count: 5, Principals: 2}}); len(got) != 1 {
		t.Fatalf("two principals at the threshold did not fire: %+v", got)
	}
	if got := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalInjectionSurge, Count: 4, Principals: 9}}); len(got) != 0 {
		t.Fatalf("below the count must not fire: %+v", got)
	}
}

func TestAPackFileMustBeNamedAndPinned(t *testing.T) { // A612 pattern, INV-14: the core names no pack file
	files := map[string][]byte{"limits/t.json": []byte(doc(capRule))}
	if _, err := tripwire.LoadPackFile(files, "", "x"); err == nil {
		t.Fatal("an empty path was accepted")
	}
	if _, err := tripwire.LoadPackFile(files, "limits/other.json", "x"); err == nil {
		t.Fatal("a path the manifest does not pin was accepted")
	}
	if set, err := tripwire.LoadPackFile(files, "limits/t.json", "x"); err != nil || len(set.Rules()) != 1 {
		t.Fatalf("%v", err)
	}
}

func TestARefusalNeverQuotesTheDocument(t *testing.T) { // AGENTS section 10
	_, err := load(t, doc(strings.Replace(capRule, `x.cap.alpha`, `SECRETMARK`, 1)+`,{"id":"SECRETMARK2"}`))
	if err == nil || strings.Contains(err.Error(), "SECRETMARK") {
		t.Fatalf("%v", err)
	}
}
