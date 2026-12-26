package tripwire_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

// EXE-13 (N6; REQ-EXE-008, REQ-OPS-002; INV-03, AGENT-16; SYNTHETIC): tripwires are pack data. Signal names and thresholds below are made up.

var rules = []tripwire.Rule{
	{ID: "x.trip.a", Signal: "sig_a", Threshold: 3, Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}},
	{ID: "x.trip.b", Signal: "sig_b", Threshold: 1, Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}},
}

func TestThereIsNoDefaultRuleSet(t *testing.T) { // AGENT-16
	if _, err := tripwire.New(nil); !errors.Is(err, tripwire.ErrNoRules) {
		t.Fatalf("%v", err)
	}
}

func TestARuleThatIsNotWholeIsRefused(t *testing.T) { // REQ-EXE-008
	bad := map[string]tripwire.Rule{
		"no id":             {Signal: "s", Threshold: 1, Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}},
		"no signal":         {ID: "r", Threshold: 1, Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}},
		"a zero threshold":  {ID: "r", Signal: "s", Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}},
		"the whole tenant":  {ID: "r", Signal: "s", Threshold: 1, Scope: brake.Scope{Kind: brake.Tenant}}, // A1529: nothing may engage it, so a set that holds it is refused at load
		"an unparsed scope": {ID: "r", Signal: "s", Threshold: 1, Scope: brake.Scope{Kind: brake.Capability}},
	}
	for name, r := range bad {
		if _, err := tripwire.New([]tripwire.Rule{r}); !errors.Is(err, tripwire.ErrRule) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTwoRulesWithOneIDAreRefused(t *testing.T) { // REQ-EXE-008: a firing is recorded by the rule's id
	second := rules[1]
	second.ID = rules[0].ID
	if s, err := tripwire.New([]tripwire.Rule{rules[0], second}); s != nil || !errors.Is(err, tripwire.ErrRule) {
		t.Fatalf("%v, %v; want ErrRule", s, err)
	}
}

func TestARuleFiresAtItsThresholdAndNotBefore(t *testing.T) { // REQ-OPS-002
	s, err := tripwire.New(rules)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Evaluate([]tripwire.Observation{{Signal: "sig_a", Count: 2}}); err != nil || len(got) != 0 {
		t.Fatalf("fired below threshold: %+v", got)
	}
	got, err := s.Evaluate([]tripwire.Observation{{Signal: "sig_a", Count: 3}, {Signal: "sig_b", Count: 1}})
	want := []tripwire.Firing{{RuleID: "x.trip.a", Signal: "sig_a", Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.beta"}}, {RuleID: "x.trip.b", Signal: "sig_b", Scope: brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestASignalNoRuleNamesFiresNothing(t *testing.T) { // AGENT-16: no signal is special in code
	s, _ := tripwire.New(rules)
	if got, err := s.Evaluate([]tripwire.Observation{{Signal: "unknown", Count: 1000}}); err != nil || len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
