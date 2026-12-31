package held_test

// UI-08 (O9 of docs#485, O4; REQ-TRU-001, REQ-TRU-017, REQ-TRU-007; INV-01, INV-03, INV-07, INV-17; AGENT-08): what Trust takes from an override when it decides afresh. An override is never a bypass: it is
// the exact-bound approval of ONE hold's release condition, and a fresh evaluation of the whole intent still has to pass everything it passes without one. SYNTHETIC data (AGENT-25).

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/held"
)

var hashA = "sha256:" + strings.Repeat("ab", 32)

func override() held.OverrideRecord {
	return held.OverrideRecord{HoldRef: "hld_one", Version: "hone", EventID: "evt_one", DecidedBy: "operator:op_one", DecidedAt: t0.Add(time.Hour)}
}

func releasable() (held.Stored, held.Fresh) {
	s := stored(held.NotSent)
	s.IntentHash, s.Terminal = hashA, held.Override
	return s, held.Fresh{IntentHash: hashA}
}

func TestAnOverrideReleasesTheHoldToAFreshDecisionAndNothingMore(t *testing.T) {
	s, f := releasable()
	b, err := held.Release(s, override(), f)
	if err != nil || b.HoldRef != "hld_one" || b.OverrideEventID != "evt_one" || b.IntentHash != hashA {
		t.Fatalf("%+v %v", b, err)
	}
	// the basis carries no allowance, no grant and no outcome: it names what was approved, and Trust decides afresh (INV-03, INV-17)
	if b.Allows() {
		t.Error("a release basis allows something by itself")
	}
}

func TestAnOverrideNeverBypassesAProhibitionOrContradictoryEvidence(t *testing.T) { // O9: "never a bypass"; the pack may allow an override, which the hold records as offered
	s, f := releasable()
	for name, mutate := range map[string]func(*held.Fresh){
		"a prohibition":                  func(f *held.Fresh) { f.Prohibited = true },
		"contradictory evidence":         func(f *held.Fresh) { f.ContradictoryEvidence = true },
		"an intent that is not the held": func(f *held.Fresh) { f.IntentHash = "sha256:" + strings.Repeat("cd", 32) },
		"no intent":                      func(f *held.Fresh) { f.IntentHash = "" },
	} {
		g := f
		mutate(&g)
		if _, err := held.Release(s, override(), g); err == nil {
			t.Errorf("%s: the override released the hold", name)
		}
	}
	if _, err := held.Release(s, override(), held.Fresh{IntentHash: hashA, Prohibited: true}); !errors.Is(err, held.ErrStillRefused) {
		t.Errorf("a prohibition: %v", err)
	}
	if _, err := held.Release(s, override(), held.Fresh{IntentHash: hashA + "x"}); !errors.Is(err, held.ErrIntentChanged) {
		t.Errorf("a changed intent: %v", err)
	}
}

func TestAnOverrideNeverReleasesAHoldWhoseFreshDecisionFoundAnAttackOrAnInjection(t *testing.T) { // O9, standing rule 10: never execute through a detected attack (X1 to X10 refuse or hold only)
	s, f := releasable()
	f.AttackDetected = true
	if b, err := held.Release(s, override(), f); !errors.Is(err, held.ErrStillRefused) || b != (held.Basis{}) {
		t.Fatalf("an attack or injection found by the fresh decision: %+v %v", b, err)
	}
	f.AttackDetected = false
	if _, err := held.Release(s, override(), f); err != nil {
		t.Fatalf("the same override once nothing is detected: %v", err)
	}
	// the verdict is checked with every other still-refused reason, never in place of them
	for name, g := range map[string]held.Fresh{"prohibited": {IntentHash: hashA, Prohibited: true, AttackDetected: true}, "contradictory evidence": {IntentHash: hashA, ContradictoryEvidence: true, AttackDetected: true}} {
		if _, err := held.Release(s, override(), g); !errors.Is(err, held.ErrStillRefused) {
			t.Errorf("%s with an attack: %v", name, err)
		}
	}
}

func TestOnlyAnOverrideOfThisHoldAtThisVersionReleasesIt(t *testing.T) { // INV-07: an unknown result is never released; a refusal, a re-check and an outcome release nothing
	s, f := releasable()
	for name, mutate := range map[string]func(*held.Stored, *held.OverrideRecord){
		"a refusal":                              func(s *held.Stored, _ *held.OverrideRecord) { s.Terminal = held.Refuse },
		"a recorded outcome":                     func(s *held.Stored, _ *held.OverrideRecord) { s.Terminal = held.RecordOutcome },
		"a hold that does not offer an override": func(s *held.Stored, _ *held.OverrideRecord) { s.OverrideDisabled = true },
		"no decision":                            func(s *held.Stored, _ *held.OverrideRecord) { s.Terminal = "" },
		"an unknown result":                      func(s *held.Stored, _ *held.OverrideRecord) { s.State = held.SentResultUnknown },
		"another hold":                           func(_ *held.Stored, o *held.OverrideRecord) { o.HoldRef = "hld_other" },
		"another version":                        func(_ *held.Stored, o *held.OverrideRecord) { o.Version = "hother" },
		"no event":                               func(_ *held.Stored, o *held.OverrideRecord) { o.EventID = "" },
		"not an operator":                        func(_ *held.Stored, o *held.OverrideRecord) { o.DecidedBy = "usr_requester" },
		"after the expiry":                       func(_ *held.Stored, o *held.OverrideRecord) { o.DecidedAt = expiry.Add(time.Second) },
		"the requester's own":                    func(_ *held.Stored, o *held.OverrideRecord) { o.DecidedBy = "operator:usr_requester" },
	} {
		s2, o := s, override()
		mutate(&s2, &o)
		if _, err := held.Release(s2, o, f); err == nil {
			t.Errorf("%s: released", name)
		}
	}
}

func TestANewReleaseNeedsANewDecisionRef(t *testing.T) { // AGENT-08: no retry without a new grant; the fresh decision is a new one
	if err := held.CheckFreshDecision("dec_one", "dec_one"); err == nil {
		t.Error("the held decision stood for the fresh one")
	}
	if err := held.CheckFreshDecision("dec_one", "dec_two"); err != nil {
		t.Errorf("a new decision: %v", err)
	}
	for _, bad := range []string{"", "grt_one", "dec_"} {
		if err := held.CheckFreshDecision("dec_one", bad); err == nil {
			t.Errorf("%q stood for a decision", bad)
		}
	}
}
