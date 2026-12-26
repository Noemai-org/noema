package reconcile_test

// RES-05 (REQ-RES-005; A31, A160, A1278; INV-16, INV-19, INV-20, INV-21): a marked pending value that may still end by itself. The rule set, its values and its seconds are SYNTHETIC. Times are Unix seconds on the
// injected clock.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	pwAt   = 1000
	pwWait = 600
	pwEnd  = pwAt + pwWait
)

// pwRules is testdata/pending_wait.json with its first marker changed.
func pwRules(t *testing.T, change func(marker map[string]any, doc map[string]any)) ([]byte, error) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "pending_wait.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(doc["pending_markers"].([]any)[0].(map[string]any), doc)
	}
	return json.Marshal(doc)
}

func pwLoad(t *testing.T, change func(marker map[string]any, doc map[string]any)) *reconcile.RuleSet {
	t.Helper()
	raw, err := pwRules(t, change)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := reconcile.ParseRuleSet(raw)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func pwItem(id, entity string, st reconcile.FactStatus, value string) reconcile.Evidence {
	e := reconcile.Evidence{ID: id, Source: "syn.src.one", Entity: entity, Status: st, EffectiveAt: pwAt, ExpiresAt: 9000, Required: true}
	v := map[string]predicate.Value{"state": predicate.Enum(value)}
	if st == reconcile.Known {
		e.Fields = v
	} else {
		e.Shown = v
	}
	return e
}

func pwResult(t *testing.T, rs *reconcile.RuleSet, now int64, ev ...reconcile.Evidence) reconcile.Result {
	t.Helper()
	res, err := reconcile.Reconcile(rs, ev, now)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func pwNoWait(t *testing.T, name string, res reconcile.Result, class reconcile.Classification) {
	t.Helper()
	if res.Waiting() || res.Classification != class {
		t.Errorf("%s: %s wait %+v; want %s and no wait", name, res.Classification, res.Wait, class)
	}
}

// REQ-RES-005: a pending value that no rule speaks about waits until its effective time and its seconds, whether the item is KNOWN or its source only showed it. It is no verdict and permits no write.
func TestRES05APendingValueWaitsUntilItsTime(t *testing.T) {
	rs := pwLoad(t, nil)
	for _, st := range []reconcile.FactStatus{reconcile.Unknown, reconcile.Known} {
		for _, now := range []int64{pwAt, pwEnd - 1} {
			res := pwResult(t, rs, now, pwItem("ev_a", "act", reconcile.Known, "DONE"), pwItem("ev_b", "undo", st, "PENDING"))
			if !res.Waiting() || res.Wait.Until != pwEnd {
				t.Fatalf("%s at %d: wait %+v; want one until %d", st, now, res.Wait, pwEnd)
			}
			if res.Classification != reconcile.InsufficientEvidence || res.RuleID != "S0@2" || res.Frozen() || len(res.Contradictions) != 0 {
				t.Errorf("%s at %d: %+v; want the fallback, no freeze", st, now, res)
			}
			if !reflect.DeepEqual(res.Contributing, []string{"ev_b"}) || res.ValidUntil != pwEnd {
				t.Errorf("%s at %d: contributing %v until %d; want the pending item until %d", st, now, res.Contributing, res.ValidUntil, pwEnd)
			}
		}
	}
}

// The end itself is past the wait, and from there the answer is today's (the pack's routing escalates it).
func TestRES05AtItsTimeAPendingValueNoLongerWaits(t *testing.T) {
	rs := pwLoad(t, nil)
	for _, now := range []int64{pwEnd, pwEnd + 1, pwEnd + 100000} {
		pwNoWait(t, "past", pwResult(t, rs, now, pwItem("ev_b", "undo", reconcile.Unknown, "PENDING")), reconcile.InsufficientEvidence)
	}
}

// Fail closed: no seconds, 0 seconds, a time in the future, seconds past the end of time, another value, another entity.
func TestRES05WhatIsNotAPendingValueWithATimeDoesNotWait(t *testing.T) {
	pending := pwItem("ev_b", "undo", reconcile.Unknown, "PENDING")
	for name, change := range map[string]func(map[string]any, map[string]any){
		"no seconds":           func(m, _ map[string]any) { delete(m, "wait_seconds") },
		"0 seconds":            func(m, _ map[string]any) { m["wait_seconds"] = 0 },
		"past the end of time": func(m, _ map[string]any) { m["wait_seconds"] = int64(math.MaxInt64) },
		"another entity":       func(m, _ map[string]any) { m["entity"] = "undo2" },
	} {
		pwNoWait(t, name, pwResult(t, pwLoad(t, change), pwAt, pending), reconcile.InsufficientEvidence)
	}
	rs := pwLoad(t, nil)
	pwNoWait(t, "a time in the future", pwResult(t, rs, pwAt-1, pending), reconcile.InsufficientEvidence)
	pwNoWait(t, "another value", pwResult(t, rs, pwAt, pwItem("ev_b", "undo", reconcile.Unknown, "DONE")), reconcile.InsufficientEvidence)
	pwNoWait(t, "nothing shown", pwResult(t, rs, pwAt, reconcile.Evidence{ID: "ev_b", Source: "syn.src.one", Entity: "undo", Status: reconcile.Unknown, EffectiveAt: pwAt, ExpiresAt: 9000}), reconcile.InsufficientEvidence)
	for _, st := range []reconcile.FactStatus{reconcile.Stale, reconcile.Ambiguous, reconcile.Contradictory, reconcile.Unauthorized, reconcile.Inferred} {
		pwNoWait(t, string(st), pwResult(t, rs, pwAt, pwItem("ev_b", "undo", st, "PENDING")), reconcile.InsufficientEvidence)
	}
}

// INV-20: a rule, a disagreement or a required source that could not answer comes first, and a value that is only shown reaches none of them (A160, INV-19).
func TestRES05APendingValueNeverReplacesAnotherAnswer(t *testing.T) {
	rs := pwLoad(t, nil)
	pending := pwItem("ev_b", "undo", reconcile.Unknown, "PENDING")
	pwNoWait(t, "a rule speaks", pwResult(t, rs, pwAt, pending, pwItem("ev_c", "undo2", reconcile.Known, "DONE")), reconcile.CompensationConfirmed)
	pwNoWait(t, "a disagreement", pwResult(t, rs, pwAt, pending, pwItem("ev_a", "act", reconcile.Known, "DONE"), pwItem("ev_d", "act", reconcile.Known, "NOT_DONE")), reconcile.ContradictoryState)
	away := reconcile.Evidence{ID: "ev_e", Source: "syn.src.two", Entity: "act", Status: reconcile.Unavailable, EffectiveAt: pwAt, ExpiresAt: 9000, Required: true}
	pwNoWait(t, "a required source is away", pwResult(t, rs, pwAt, pending, away), reconcile.InsufficientEvidence)
	away.Required = false
	if !pwResult(t, rs, pwAt, pending, away).Waiting() {
		t.Error("an item that is not required stopped the wait")
	}
	pwNoWait(t, "a shown value satisfies no rule", pwResult(t, rs, pwAt, pwItem("ev_c", "undo2", reconcile.Unknown, "DONE")), reconcile.InsufficientEvidence)
}

// INV-20: a rule that names INSUFFICIENT_EVIDENCE itself is the pack's answer and not the fallback's, so it does not wait.
func TestRES05ARulesOwnInsufficientEvidenceDoesNotWait(t *testing.T) {
	rs := pwLoad(t, nil)
	pwNoWait(t, "the pack's rule", pwResult(t, rs, pwAt, pwItem("ev_b", "undo", reconcile.Unknown, "PENDING"), pwItem("ev_a", "act", reconcile.Known, "NOT_DONE")), reconcile.InsufficientEvidence)
}

// Two pending values: the earlier end counts, and one that is past its end, or has none, ends the wait of the other. The order of the evidence changes nothing (INV-21).
func TestRES05TheEarliestEndOfTwoPendingValuesCounts(t *testing.T) {
	rs := pwLoad(t, nil)
	a, b := pwItem("ev_a", "undo", reconcile.Unknown, "PENDING"), pwItem("ev_b", "undo", reconcile.Unknown, "PENDING")
	b.EffectiveAt = pwAt + 50
	for _, ev := range [][]reconcile.Evidence{{a, b}, {b, a}} {
		res := pwResult(t, rs, pwAt+60, ev...)
		if !res.Waiting() || res.Wait.Until != pwEnd || !reflect.DeepEqual(res.Contributing, []string{"ev_a", "ev_b"}) {
			t.Errorf("wait %+v of %v; want the earlier end %d of both", res.Wait, res.Contributing, pwEnd)
		}
		pwNoWait(t, "one is past", pwResult(t, rs, pwEnd, ev...), reconcile.InsufficientEvidence)
	}
	timeless := pwItem("ev_c", "undo3", reconcile.Unknown, "PENDING")
	pwNoWait(t, "one has no seconds", pwResult(t, rs, pwAt, a, timeless), reconcile.InsufficientEvidence)
}

// Only an entity with a marker that may wait is one whose shown value is needed.
func TestRES05OnlyAMarkerWithATimeAsksForWhatASourceShowed(t *testing.T) {
	rs := pwLoad(t, nil)
	if !rs.WaitsOn("undo") || rs.WaitsOn("undo3") || rs.WaitsOn("act") || rs.WaitsOn("") {
		t.Errorf("undo %v, undo3 %v, act %v; want only undo", rs.WaitsOn("undo"), rs.WaitsOn("undo3"), rs.WaitsOn("act"))
	}
}

// INV-16: a marker that can never mean what it says does not load.
func TestRES05AMalformedPendingMarkerDoesNotLoad(t *testing.T) {
	for name, change := range map[string]func(map[string]any, map[string]any){
		"negative seconds":     func(m, _ map[string]any) { m["wait_seconds"] = -1 },
		"part of a second":     func(m, _ map[string]any) { m["wait_seconds"] = json.RawMessage(`1.5`) },
		"an unknown entity":    func(m, _ map[string]any) { m["entity"] = "nothing" },
		"an unknown field":     func(m, _ map[string]any) { m["field"] = "nothing" },
		"an undeclared value":  func(m, _ map[string]any) { m["values"] = []any{"NOTHING"} },
		"no value":             func(m, _ map[string]any) { m["values"] = []any{} },
		"the same value twice": func(m, d map[string]any) { d["pending_markers"] = append(d["pending_markers"].([]any), m) },
	} {
		raw, err := pwRules(t, change)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reconcile.ParseRuleSet(raw); err == nil {
			t.Errorf("%s: the rule set loaded", name)
		}
	}
}
