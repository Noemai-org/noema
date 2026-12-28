package tripwire_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

// EXE-13 (N6; REQ-EXE-008, REQ-OPS-002; INV-03, INV-14, AGENT-16; A833, A1529; SYNTHETIC): the rules are pack data. Every number and name in the documents below is made up for the test;
// no Founder value is in the repository's code, and the shipped pack carries no rule until the Founders supply values.

func doc(rules string) string {
	return `{"schema_version":"1.0","pack_id":"x","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic test","rules":[` + rules + `]}`
}

const capRule = `{"id":"x.trip.cap","signal":"STALE_VERSION_REJECTIONS","threshold":5,"window_ms":60000,"scope":{"kind":"CAPABILITY","key":"x.cap.alpha"},"distinct_principals":2}`
const tenantWideRule = `{"id":"x.trip.chain","signal":"CHAIN_VERIFICATION_FAILURE","threshold":1,"window_ms":60000,"scope":{"kind":"TENANT"}}`

// registeredCaps is the test's capability registry (SYNTHETIC).
func registeredCaps(id string) bool { return id == "x.cap.alpha" || id == "x.cap.beta" }

func load(t *testing.T, s string) (*tripwire.Set, error) {
	t.Helper()
	return tripwire.LoadRules(strings.NewReader(s), "x", registeredCaps)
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
	obs := []tripwire.Observation{{Signal: tripwire.SignalStaleVersionRejections, Count: 6, Principals: 2}}
	if got, err := set.Evaluate(obs); err != nil || len(got) != 1 || got[0].RuleID != "x.trip.cap" {
		t.Fatalf("fired %+v", got)
	}
	if got, err := other.Evaluate(obs); err != nil || len(got) != 0 {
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
		"an unknown signal":            doc(strings.Replace(capRule, `STALE_VERSION_REJECTIONS`, `SOMETHING_ELSE`, 1)),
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

// A2155 (REQ-EXE-008; D5): the pack load refuses a rule scoped to a whole tenant, and says that this is why. The rule here is whole in every other way (a signal that can fire, a number of different
// principals, a registry that knows every name), so only its scope can be what refuses it; it stops the whole pack document, wherever it stands, and the refusal that is recorded names the reason.
func TestThePackLoadRefusesATenantScopedRuleBecauseOfItsScope(t *testing.T) {
	everything := func(string) bool { return true }
	for _, key := range []string{``, `,"key":""`, `,"key":"x.cap.alpha"`} {
		tenant := strings.Replace(strings.Replace(capRule, `"kind":"CAPABILITY","key":"x.cap.alpha"`, `"kind":"TENANT"`+key, 1), `x.trip.cap`, `x.trip.all`, 1)
		for _, sig := range []string{"STALE_VERSION_REJECTIONS", "CHAIN_VERIFICATION_FAILURE"} {
			rule := strings.Replace(tenant, `STALE_VERSION_REJECTIONS`, sig, 1)
			for name, d := range map[string]string{"alone": doc(rule), "before a good rule": doc(rule + "," + capRule), "after a good rule": doc(capRule + "," + rule)} {
				set, err := tripwire.LoadRules(strings.NewReader(d), "x", everything)
				if set != nil || !errors.Is(err, tripwire.ErrTenantScope) {
					t.Errorf("%s, %s, key %q: set %v, error %v; want no set and ErrTenantScope", name, sig, key, set, err)
				}
				rec := &refusals{}
				if _, err := tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/t.json": []byte(d)}, "limits/t.json", "x", everything, rec); err == nil {
					t.Errorf("%s, %s: the start went on with the rule", name, sig)
				}
				if len(rec.reasons) != 1 || !strings.HasSuffix(rec.reasons[0], " is on the whole tenant, which no pack rule may stop") {
					t.Errorf("%s, %s: recorded %q; want one reason that says the rule is on the whole tenant", name, sig, rec.reasons)
				}
			}
		}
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
	if got, err := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalStaleVersionRejections, Count: 500, Principals: 1}}); err != nil || len(got) != 0 {
		t.Fatalf("one principal fired a capability rule: %+v", got)
	}
	if got, err := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalStaleVersionRejections, Count: 5, Principals: 2}}); err != nil || len(got) != 1 {
		t.Fatalf("two principals at the threshold did not fire: %+v", got)
	}
	if got, err := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalStaleVersionRejections, Count: 4, Principals: 4}}); err != nil || len(got) != 0 {
		t.Fatalf("below the count must not fire: %+v", got)
	}
}

func TestAPackFileMustBeNamedAndPinned(t *testing.T) { // A612 pattern, INV-14: the core names no pack file
	files := map[string][]byte{"limits/t.json": []byte(doc(capRule))}
	if _, err := tripwire.LoadPackFile(files, "", "x", registeredCaps); err == nil {
		t.Fatal("an empty path was accepted")
	}
	if _, err := tripwire.LoadPackFile(files, "limits/other.json", "x", registeredCaps); err == nil {
		t.Fatal("a path the manifest does not pin was accepted")
	}
	if set, err := tripwire.LoadPackFile(files, "limits/t.json", "x", registeredCaps); err != nil || len(set.Rules()) != 1 {
		t.Fatalf("%v", err)
	}
}

func TestARefusalNeverQuotesTheDocument(t *testing.T) { // AGENTS section 10
	_, err := load(t, doc(strings.Replace(capRule, `x.cap.alpha`, `SECRETMARK`, 1)+`,{"id":"SECRETMARK2"}`))
	if err == nil || strings.Contains(err.Error(), "SECRETMARK") {
		t.Fatalf("%v", err)
	}
}

// A1721 (OD-P-153's default): a rule whose signal cannot be read from a verified session refuses to load; it is never loaded only to be ignored. The injection detector's event and the
// chain verifier carry no verified principal (A1569, A1591), and the chain-verification failure needs no rule at all: the Record verifier halts the tenant unconditionally (A1529).
func TestARuleOnASignalNoVerifiedSessionCarriesRefusesToLoad(t *testing.T) {
	for _, sig := range []string{"INJECTION_SURGE", "CHAIN_VERIFICATION_FAILURE"} {
		d := doc(strings.Replace(capRule, `STALE_VERSION_REJECTIONS`, sig, 1))
		set, err := load(t, d)
		var pe *tripwire.PackError
		if err == nil || set != nil || !errors.As(err, &pe) {
			t.Fatalf("a rule on %s loaded: %v, %v", sig, set, err)
		}
		if set, err := load(t, doc(capRule+","+strings.Replace(strings.Replace(capRule, `STALE_VERSION_REJECTIONS`, sig, 1), `x.trip.cap`, `x.trip.other`, 1))); err == nil || set != nil {
			t.Fatalf("a rule on %s beside a good rule loaded", sig)
		}
	}
}

type refusals struct {
	reasons []string
	err     error
}

func (r *refusals) RulesRefused(_ context.Context, reason string) error {
	r.reasons = append(r.reasons, reason)
	return r.err
}

// A1721: absent rules mean no auto-engage, the only silent outcome: no Set, no error, nothing recorded.
func TestAbsentRulesStartNoTripwireAndRecordNothing(t *testing.T) {
	rec := &refusals{}
	set, err := tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/other.json": []byte(`{}`)}, "limits/t.json", "x", registeredCaps, rec)
	if err != nil || set != nil || len(rec.reasons) != 0 {
		t.Fatalf("absent rules: set %v, err %v, recorded %v; want nothing", set, err, rec.reasons)
	}
}

// A1721: a present rule set that cannot be loaded or parsed refuses to load and records one error event naming the reason, never the document.
func TestPresentRulesThatCannotLoadRefuseAndRecordAnErrorEvent(t *testing.T) {
	bad := map[string]string{
		"not json":                  `{`,
		"no rule":                   doc(""),
		"a signal with no session":  doc(strings.Replace(capRule, `STALE_VERSION_REJECTIONS`, `INJECTION_SURGE`, 1)),
		"a tenant-wide rule":        doc(tenantWideRule),
		"a capability rule for one": doc(strings.Replace(capRule, `,"distinct_principals":2`, ``, 1)),
		"another pack's document":   strings.Replace(doc(capRule), `"pack_id":"x"`, `"pack_id":"y"`, 1),
		"a secret-looking value":    doc(strings.Replace(capRule, `x.cap.alpha`, `SECRETMARK`, 1) + `,{"id":"SECRETMARK2"}`),
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) {
			rec := &refusals{}
			set, err := tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/t.json": []byte(body)}, "limits/t.json", "x", registeredCaps, rec)
			if err == nil || set != nil {
				t.Fatalf("loaded: %v, %v", set, err)
			}
			if len(rec.reasons) != 1 || rec.reasons[0] == "" || strings.Contains(rec.reasons[0], "SECRETMARK") {
				t.Fatalf("recorded %q; want one reason that does not quote the document", rec.reasons)
			}
		})
	}
	rec := &refusals{}
	if set, err := tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/t.json": []byte(doc(capRule))}, "", "x", registeredCaps, rec); err == nil || set != nil || len(rec.reasons) != 1 {
		t.Fatalf("an unnamed file: %v, %v, recorded %v; want a refusal and one error event", set, err, rec.reasons)
	}
}

// A1721: a refusal whose error event cannot be recorded is still a refusal, and both failures are returned; nothing is guessed.
func TestARefusalWhoseEventFailsIsStillARefusal(t *testing.T) {
	boom := errors.New("synthetic: the Record is unavailable")
	rec := &refusals{err: boom}
	set, err := tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/t.json": []byte(`{`)}, "limits/t.json", "x", registeredCaps, rec)
	var pe *tripwire.PackError
	if set != nil || !errors.Is(err, boom) || !errors.As(err, &pe) {
		t.Fatalf("set %v, err %v; want no set and both the refusal and the record failure", set, err)
	}
}

// A1721: present, good rules load and record no error event.
func TestPresentGoodRulesLoadAndRecordNoError(t *testing.T) {
	rec := &refusals{}
	set, err := tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/t.json": []byte(doc(capRule))}, "limits/t.json", "x", registeredCaps, rec)
	if err != nil || set == nil || len(set.Rules()) != 1 || len(rec.reasons) != 0 {
		t.Fatalf("set %v, err %v, recorded %v", set, err, rec.reasons)
	}
}

// REQ-EXE-008, AGENT-16: a rule on a capability the pack does not register could never act, so it is a refusal and never a quiet rule. A typing error in scope.key is one. The loader takes the
// registry from its caller; a caller that names none is refused too, so the check cannot be left out.
func TestARuleOnACapabilityThePackDoesNotRegisterIsRefused(t *testing.T) {
	typo := doc(capRule + "," + strings.Replace(strings.Replace(capRule, `x.trip.cap`, `x.trip.other`, 1), `x.cap.alpha`, `x.cap.alhpa`, 1))
	set, err := load(t, typo)
	var pe *tripwire.PackError
	if set != nil || !errors.As(err, &pe) || pe.Reason != "rule 1 is on a capability the pack does not register" {
		t.Errorf("a mistyped capability: %v, %v", set, err)
	}
	if set, err := tripwire.LoadRules(strings.NewReader(doc(capRule)), "x", nil); set != nil || !errors.As(err, &pe) {
		t.Errorf("no registry: %v, %v; want a refusal", set, err)
	}
	rec := &refusals{}
	set, err = tripwire.LoadAtStart(context.Background(), map[string][]byte{"limits/t.json": []byte(typo)}, "limits/t.json", "x", registeredCaps, rec)
	if set != nil || err == nil || len(rec.reasons) != 1 || strings.Contains(rec.reasons[0], "alhpa") {
		t.Errorf("at start: %v, %v, recorded %q; want one reason that does not quote the document", set, err, rec.reasons)
	}
}
