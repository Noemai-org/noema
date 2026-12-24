package tripwire_test

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-14, INV-16; AGENT-16; A833, A1529, A1721; SYNTHETIC): what a hostile or careless rule file, or a hostile caller, could say. Every document below is made up.

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

func TestARuleFileThatHidesOrRepeatsAMemberIsRefused(t *testing.T) { // INV-16: two readers of one file must read the same rule
	swap := func(from, to string) string { return doc(strings.Replace(capRule, from, to, 1)) }
	bad := map[string]string{
		"a repeated threshold":             swap(`"threshold":5`, `"threshold":5,"threshold":900000`),
		"a repeated threshold in capitals": swap(`"threshold":5`, `"threshold":5,"THRESHOLD":900000`),
		"a member in another case":         swap(`"threshold":5`, `"Threshold":5`),
		"a repeated scope":                 swap(`"scope":{`, `"scope":{"kind":"CAPABILITY","key":"x.cap.beta"},"scope":{`),
		"a repeated scope key":             swap(`"key":"x.cap.alpha"`, `"key":"x.cap.alpha","key":"x.cap.beta"`),
		"a repeated rule list":             strings.Replace(doc(capRule), `"rules":[`, `"rules":[],"rules":[`, 1),
		"a trailing bracket":               doc(capRule) + `]`,
		"text that is not UTF-8":           strings.Replace(doc(capRule), `synthetic test`, "synthetic \xff", 1),
		"no source text":                   strings.Replace(doc(capRule), `synthetic test`, ``, 1),
	}
	for name, s := range bad {
		if set, err := load(t, s); err == nil || set != nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestARuleOutsideTheContractsOwnBoundsIsRefused(t *testing.T) { // AGENT-15: the loader refuses what the pack's schema refuses
	swap := func(from, to string) string { return doc(strings.Replace(capRule, from, to, 1)) }
	many := make([]string, 0, 65)
	for i := 0; i < 65; i++ {
		many = append(many, strings.Replace(capRule, "x.trip.cap", "x.trip."+strings.Repeat("a", i+1), 1))
	}
	bad := map[string]string{
		"a negative threshold":                   swap(`"threshold":5`, `"threshold":-5`),
		"a threshold nothing reaches":            swap(`"threshold":5`, `"threshold":1000001`),
		"a negative window":                      swap(`"window_ms":60000`, `"window_ms":-60000`),
		"a window past the contract's":           swap(`"window_ms":60000`, `"window_ms":31536000001`),
		"a window that overflows a duration":     swap(`"window_ms":60000`, `"window_ms":9223372036854775807`),
		"negative distinct principals":           swap(`"distinct_principals":2`, `"distinct_principals":-2`),
		"more distinct principals than can be":   swap(`"distinct_principals":2`, `"distinct_principals":1000001`),
		"an id that is not a rule id":            swap(`x.trip.cap`, `Trip One`),
		"an id with no dot":                      swap(`x.trip.cap`, `cap`),
		"an id that is too long":                 swap(`x.trip.cap`, `x.trip.`+strings.Repeat("a", 80)),
		"a capability that is not a capability":  swap(`x.cap.alpha`, `Everything`),
		"more rules than the contract allows":    doc(strings.Join(many, ",")),
		"a pack id that is not one":              strings.Replace(doc(capRule), `"pack_id":"x"`, `"pack_id":"X y"`, 1),
		"a values version that is not a version": strings.Replace(doc(capRule), `"values_version":1`, `"values_version":-1`, 1),
	}
	for name, s := range bad {
		if set, err := load(t, s); err == nil || set != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if set, err := load(t, doc(strings.Join(many[:64], ","))); err != nil || len(set.Rules()) != 64 {
		t.Fatalf("the contract's own number of rules was refused: %v", err)
	}
}

// The bounds the loader holds are the schema's own; this test fails when one moves without the other.
func TestTheLoadersBoundsAreTheSchemasBounds(t *testing.T) { // AGENT-16
	raw, err := os.ReadFile("../../../../packs/schemas/tripwires.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs struct {
			Rule struct {
				Properties struct {
					ID struct {
						Pattern   string `json:"pattern"`
						MaxLength int    `json:"maxLength"`
					} `json:"id"`
					Threshold, Window, Distinct struct {
						Maximum int `json:"maximum"`
					}
					Signal struct {
						Enum []string `json:"enum"`
					} `json:"signal"`
				} `json:"properties"`
			} `json:"rule"`
		} `json:"$defs"`
		Properties struct {
			Rules struct {
				MaxItems int `json:"maxItems"`
			} `json:"rules"`
		} `json:"properties"`
	}
	patched := strings.NewReplacer(`"window_ms"`, `"Window"`, `"distinct_principals": {`, `"Distinct": {`).Replace(string(raw))
	if err := json.Unmarshal([]byte(patched), &s); err != nil {
		t.Fatal(err)
	}
	p, b := s.Defs.Rule.Properties, tripwire.ContractBounds()
	want := tripwire.Bounds{IDPattern: p.ID.Pattern, IDMaxLength: p.ID.MaxLength, Threshold: p.Threshold.Maximum, WindowMS: p.Window.Maximum, DistinctPrincipals: p.Distinct.Maximum, Rules: s.Properties.Rules.MaxItems}
	if b != want || b.Threshold == 0 || b.WindowMS == 0 || b.DistinctPrincipals == 0 || b.Rules == 0 {
		t.Fatalf("the loader's bounds %+v, the schema's %+v", b, want)
	}
	for _, d := range tripwire.SignalDecisions() {
		inSchema := false
		for _, n := range p.Signal.Enum {
			inSchema = inSchema || n == d.Signal
		}
		if d.CanFire != inSchema {
			t.Errorf("%s: the loader says it can fire: %v; the schema says %v", d.Signal, d.CanFire, inSchema)
		}
	}
}

// Every signal the task names is decided here, one way or the other, and the loader keeps the decision: a signal that cannot fire refuses with its own reason.
func TestEverySignalTheTaskNamesHasADecisionTheLoaderKeeps(t *testing.T) { // REQ-EXE-008, REQ-OPS-002; A1529, A1530, A1591, A1721
	want := map[string]bool{"CHAIN_VERIFICATION_FAILURE": false, "UNKNOWN_VERDICT_SPIKE": false, "INJECTION_SURGE": false, "STALE_VERSION_REJECTIONS": true, "TENANT_VELOCITY": false}
	got := map[string]bool{}
	for _, d := range tripwire.SignalDecisions() {
		got[d.Signal] = d.CanFire
		if d.Why == "" {
			t.Errorf("%s: no reason is given", d.Signal)
		}
		set, err := load(t, doc(strings.Replace(capRule, "STALE_VERSION_REJECTIONS", d.Signal, 1)))
		if d.CanFire {
			if err != nil || set == nil {
				t.Errorf("%s: a signal that can fire was refused: %v", d.Signal, err)
			}
			continue
		}
		var pe *tripwire.PackError
		if set != nil || !errors.As(err, &pe) || pe.Err == nil || !strings.Contains(pe.Err.Error(), d.Why) {
			t.Errorf("%s: set %v, err %v; want a refusal that gives %q", d.Signal, set, err, d.Why)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("decisions on %v; want exactly the five signals the task names", got)
	}
	for s, can := range want {
		if g, ok := got[s]; !ok || g != can {
			t.Errorf("%s: decided %v (present %v); want %v", s, g, ok, can)
		}
	}
}

func TestANegativeWindowOrPrincipalNumberIsRefusedInAHandBuiltRuleToo(t *testing.T) { // REQ-EXE-008
	scope := brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}
	for name, r := range map[string]tripwire.Rule{
		"a negative window":              {ID: "x.r", Signal: "s", Threshold: 1, Scope: scope, WindowMS: -1},
		"negative distinct principals":   {ID: "x.r", Signal: "s", Threshold: 1, Scope: scope, DistinctPrincipals: -1},
		"a window that overflows a time": {ID: "x.r", Signal: "s", Threshold: 1, Scope: scope, WindowMS: math.MaxInt},
	} {
		if _, err := tripwire.New([]tripwire.Rule{r}); !errors.Is(err, tripwire.ErrRule) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestACountThatIsNotACountIsRefusedAndHidesNothing(t *testing.T) { // REQ-OPS-002: no caller can lower or forge a count
	set, err := load(t, doc(capRule)) // threshold 5, two principals
	if err != nil {
		t.Fatal(err)
	}
	const sig = tripwire.SignalStaleVersionRejections
	good := tripwire.Observation{Signal: sig, Count: 5, Principals: 2}
	for name, bad := range map[string]tripwire.Observation{
		"a negative count":            {Signal: sig, Count: -100, Principals: 2},
		"negative principals":         {Signal: sig, Count: 1, Principals: -1},
		"more principals than events": {Signal: sig, Count: 1, Principals: 2},
	} {
		if got, err := set.Evaluate([]tripwire.Observation{bad}); !errors.Is(err, tripwire.ErrObservation) || len(got) != 0 {
			t.Errorf("%s alone: fired %v, err %v; want nothing fired and ErrObservation", name, got, err)
		}
		if got, err := set.Evaluate([]tripwire.Observation{bad, good}); !errors.Is(err, tripwire.ErrObservation) || len(got) != 1 {
			t.Errorf("%s beside a good count: fired %v, err %v; want the rule fired and ErrObservation", name, got, err)
		}
	}
	if got, err := set.Evaluate([]tripwire.Observation{{Signal: sig, Count: math.MaxInt, Principals: 2}, {Signal: sig, Count: math.MaxInt}}); err != nil || len(got) != 1 {
		t.Errorf("two huge counts: fired %v, err %v; want the rule fired", got, err)
	}
}
