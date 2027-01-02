package held_test

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-TRU-007; INV-03, INV-04, INV-07, INV-12, INV-17; AGENT-08, AGENT-16): what an operator's decision on a held action may be. All data is SYNTHETIC (AGENT-25).

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/held"
)

var (
	t0     = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	expiry = t0.Add(24 * time.Hour)
)

func stored(state held.State) held.Stored {
	return held.Stored{Ref: "hld_one", Version: "hone", State: state, RequestedBy: "usr_requester", NotAfter: expiry}
}

func req(kind held.Kind) held.Request {
	r := held.Request{Kind: kind, Version: "hone", Operator: "operator:op_one", Reason: "The identity source is back and I checked it."}
	switch kind {
	case held.Recheck:
		r.Reason = ""
	case held.RecordOutcome:
		r.Observed = held.DidNotHappen
	}
	return r
}

func TestEachStateTakesOnlyItsOwnDecisions(t *testing.T) { // INV-07, O9
	for _, st := range []held.State{held.NotCommitted, held.NotSent} {
		for kind, want := range map[held.Kind]error{held.Override: nil, held.Refuse: nil, held.Recheck: held.ErrNotAllowed, held.RecordOutcome: held.ErrNotAllowed} {
			if err := held.Admit(stored(st), req(kind), t0); !errors.Is(err, want) && (want != nil || err != nil) {
				t.Errorf("%s %s: got %v, want %v", st, kind, err, want)
			}
		}
	}
	for kind, want := range map[held.Kind]error{held.Override: held.ErrNotAllowed, held.Refuse: held.ErrNotAllowed, held.Recheck: nil, held.RecordOutcome: nil} {
		if err := held.Admit(stored(held.SentResultUnknown), req(kind), t0); !errors.Is(err, want) && (want != nil || err != nil) {
			t.Errorf("unknown result %s: got %v, want %v", kind, err, want)
		}
	}
}

func TestAStaleVersionAnExpiredHoldAndADecidedHoldAreVoid(t *testing.T) { // O4, O9: void if the state changed or the hold expired
	r := req(held.Override)
	r.Version = "hother"
	if err := held.Admit(stored(held.NotSent), r, t0); !errors.Is(err, held.ErrStale) {
		t.Errorf("stale version: %v", err)
	}
	if err := held.Admit(stored(held.NotSent), req(held.Override), expiry); err != nil {
		t.Errorf("at the very expiry the hold still stands: %v", err)
	}
	if err := held.Admit(stored(held.NotSent), req(held.Override), expiry.Add(time.Nanosecond)); !errors.Is(err, held.ErrExpired) {
		t.Errorf("past the expiry: %v", err)
	}
	s := stored(held.NotSent)
	s.Terminal = held.Refuse
	for _, kind := range []held.Kind{held.Override, held.Refuse} {
		if err := held.Admit(s, req(kind), t0); !errors.Is(err, held.ErrDecided) {
			t.Errorf("a second %s: %v", kind, err)
		}
	}
	u := stored(held.SentResultUnknown)
	u.Terminal = held.RecordOutcome
	for _, kind := range []held.Kind{held.Recheck, held.RecordOutcome} {
		if err := held.Admit(u, req(kind), t0); !errors.Is(err, held.ErrDecided) {
			t.Errorf("after a recorded outcome, %s: %v", kind, err)
		}
	}
	if err := held.Admit(stored(held.SentResultUnknown), req(held.Recheck), t0); err != nil {
		t.Errorf("a re-check may be asked again: %v", err)
	}
}

func TestAnOverrideNeedsTheHoldToOfferIt(t *testing.T) { // O9: a prohibition or contradictory evidence is visible but disabled
	s := stored(held.NotSent)
	s.OverrideDisabled = true
	if err := held.Admit(s, req(held.Override), t0); !errors.Is(err, held.ErrOverrideNotOffered) {
		t.Errorf("an override of a hold that does not offer it: %v", err)
	}
	if err := held.Admit(s, req(held.Refuse), t0); err != nil {
		t.Errorf("a refusal is always open: %v", err)
	}
}

func TestTheRequesterNeverDecidesOnTheirOwnAction(t *testing.T) { // O9 maker-checker; INV-12
	r := req(held.Override)
	r.Operator = "operator:usr_requester"
	if err := held.Admit(stored(held.NotSent), r, t0); !errors.Is(err, held.ErrMakerChecker) {
		t.Errorf("the requester overrides their own action: %v", err)
	}
	for _, who := range []string{"", "operator:", "usr_requester", "agent:ag_one", "approver:ap_one", "admin"} {
		r := req(held.Override)
		r.Operator = who
		if err := held.Admit(stored(held.NotSent), r, t0); err == nil {
			t.Errorf("%q decided", who)
		}
	}
}

func TestTheOperatorsWordsAndTheirAttestation(t *testing.T) { // INV-04: attested, never verified; AGENT-13
	for name, mutate := range map[string]func(*held.Request){
		"no words": func(r *held.Request) { r.Reason = "" }, "blank words": func(r *held.Request) { r.Reason = "   \n" },
		"words on a re-check": nil, "an attestation on an override": func(r *held.Request) { r.Observed = held.Happened },
	} {
		if mutate == nil {
			continue
		}
		r := req(held.Override)
		mutate(&r)
		if err := held.Admit(stored(held.NotSent), r, t0); !errors.Is(err, held.ErrReason) {
			t.Errorf("%s: %v", name, err)
		}
	}
	r := req(held.Recheck)
	r.Reason = "words"
	if err := held.Admit(stored(held.SentResultUnknown), r, t0); !errors.Is(err, held.ErrReason) {
		t.Errorf("words on a re-check: %v", err)
	}
	for _, seen := range []held.Observed{"", "VERIFIED", "ACHIEVED"} {
		r := req(held.RecordOutcome)
		r.Observed = seen
		if err := held.Admit(stored(held.SentResultUnknown), r, t0); !errors.Is(err, held.ErrReason) {
			t.Errorf("an attestation of %q: %v", seen, err)
		}
	}
}

func TestTheBoundOfTheReasonHasNoDefault(t *testing.T) { // AGENT-16
	if err := held.CheckReason("Plain words.", 0); !errors.Is(err, held.ErrConfig) {
		t.Errorf("an unset bound: %v", err)
	}
	if err := held.CheckReason("Plain words.", -1); !errors.Is(err, held.ErrConfig) {
		t.Errorf("a negative bound: %v", err)
	}
	for _, s := range []string{"12345678", "1 2 3 4 5", "12-34-5", "1.2.3.4.5"} { // O9: a run of digits is masked by the store, not refused here
		if err := held.CheckReason(s, 10); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"a\x00b", strings.Repeat("a", 12), "bad \xff"} {
		if err := held.CheckReason(s, 10); !errors.Is(err, held.ErrReason) {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"Plain words", "item 12 of", strings.Repeat("a", 10)} {
		if err := held.CheckReason(s, 11); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	if err := held.CheckReason(strings.Repeat("é", 10), 10); err != nil {
		t.Errorf("the bound counts characters, not bytes: %v", err)
	}
}

func hold() held.Hold {
	return held.Hold{Ref: "hld_one", InvestigationID: "inv_one", CorrelationID: "corr_one", DecisionID: "dec_one", IntentHash: "sha256:" + strings.Repeat("ab", 32), RequestedBy: "usr_requester",
		State: held.NotSent, ReasonCode: "identity_unreachable", Reason: "The identity source could not be reached.", ReleaseCondition: "The identity source answers again.",
		ActionText: "Change the delivery address", Evidence: []held.Fact{{Label: "Source", Value: "identity"}}, PolicyVersion: "synth_policy@1.0", CreatedAt: t0, NotAfter: expiry}
}

func TestAHoldRefusesAnUnsetExpiryAndATimeNotGiven(t *testing.T) { // AGENT-16, INV-21
	if err := hold().Validate(); err != nil {
		t.Fatalf("a good hold: %v", err)
	}
	for name, mutate := range map[string]func(*held.Hold){
		"no expiry": func(h *held.Hold) { h.NotAfter = time.Time{} }, "no time made": func(h *held.Hold) { h.CreatedAt = time.Time{} },
		"expiry at the time made": func(h *held.Hold) { h.NotAfter = h.CreatedAt }, "expiry before": func(h *held.Hold) { h.NotAfter = h.CreatedAt.Add(-time.Second) },
		"no release condition": func(h *held.Hold) { h.ReleaseCondition = "" }, "no reason": func(h *held.Hold) { h.Reason = "" }, "no evidence": func(h *held.Hold) { h.Evidence = nil },
		"unknown without advice": func(h *held.Hold) { h.State = held.SentResultUnknown }, "unknown state": func(h *held.Hold) { h.State = "VERIFIED_HAPPENED" },
		"a bad reference": func(h *held.Hold) { h.Ref = "hof_one" }, "a bad intent hash": func(h *held.Hold) { h.IntentHash = "abc" },
	} {
		h := hold()
		mutate(&h)
		if err := h.Validate(); err == nil {
			t.Errorf("%s: admitted", name)
		}
	}
	h := hold()
	h.State, h.Advice = held.SentResultUnknown, "DO_NOT_RESEND"
	if err := h.Validate(); err != nil {
		t.Errorf("an unknown result with its advice: %v", err)
	}
}

func TestANewReferenceIsLettersOnlyAndNeedsRandomness(t *testing.T) { // the Record's guard of digit runs (AGENT-13): no digit in a hold reference
	ref, err := held.NewRef(strings.NewReader(strings.Repeat("\x07\x41\xfe\x13", 8)))
	if err != nil || len(ref) != 4+26 || strings.Trim(ref[4:], "abcdefghijklmnopqrstuvwxyz") != "" || !strings.HasPrefix(ref, "hld_") {
		t.Errorf("reference %q (%v)", ref, err)
	}
	if _, err := held.NewRef(strings.NewReader("short")); err == nil {
		t.Error("a short read made a reference")
	}
}
