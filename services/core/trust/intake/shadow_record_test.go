package intake

// TRU-RELEASE-2b (A2026; REQ-TRU-001, REQ-TRU-017, REQ-TRU-009; INV-03; SoT v1.18 §39 "SHADOW"): the intake tells the Recorder whether the request needed a write, and accepts the Recorder's answer that the
// capability is in SHADOW: an ALLOW with no grant for its write step, and a CONFIRM with no request, as the decision Trust would have made. Every other shape of a wrong answer stays UNKNOWN. SYNTHETIC data.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A2026: the Recorder is told the answer of T3 for a request that reached it, true for a write and false for a read.
func TestTheRecorderIsToldWhetherTheRequestNeededAWrite(t *testing.T) {
	f := newFake13()
	ev := newEval13(t, f)
	ev.late.writeAsked = true
	run13(t, ev)
	if got := rec0(t, f).WriteNeeded; got == nil || !*got {
		t.Errorf("WriteNeeded %v, want true for a write", got)
	}
	f = newFake13()
	f.plan = Plan{Hash: tPlanHash}
	f.rec = RecordResult{DecisionID: "dec_synth0001"}
	ev = newEval13(t, f)
	ev.late.needsWrite, ev.late.writeAsked = false, true
	run13(t, ev)
	if got := rec0(t, f).WriteNeeded; got == nil || *got {
		t.Errorf("WriteNeeded %v, want false for a read", got)
	}
}

// A2026: a request T3 never asked about (a decision reached before it) says nothing: unknown is never false.
func TestARequestThatT3NeverAskedAboutIsToldNothing(t *testing.T) {
	f := newFake13()
	ev := newEval13(t, f)
	ev.late.writeAsked = false
	run13(t, ev)
	if got := rec0(t, f).WriteNeeded; got != nil {
		t.Errorf("WriteNeeded %v, want none", *got)
	}
}

// A2026: an ALLOW the Recorder says is SHADOW stands with no grant, says so, and is still an ALLOW decision (the one Trust would have made).
func TestAShadowAllowStandsWithNoGrantAndSaysSo(t *testing.T) {
	f := newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0001", Shadow: true}
	res := run13(t, newEval13(t, f))
	if res.Decision.Outcome() != decide.Allow || !res.Shadow || len(res.GrantIDs) != 0 || res.DecisionID != "dec_synth0001" {
		t.Fatalf("%v shadow %v grants %v id %q", res.Decision.Outcome(), res.Shadow, res.GrantIDs, res.DecisionID)
	}
}

// A2026: SHADOW is not a way to skip a grant: with the flag unset, a missing grant is UNKNOWN as before; with it set, a grant IS a contradiction (a SHADOW decision issues none).
func TestAMissingGrantIsUnknownUnlessTheRecorderSaysShadowAndAGrantWithShadowIsUnknown(t *testing.T) {
	f := newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0001"}
	wantUnknown(t, "no grant and no shadow", run13(t, newEval13(t, f)), "INTERNAL_ERROR", decide.T15DecisionRecorded, decide.StepFailed)
	f = newFake13()
	f.rec = RecordResult{DecisionID: "dec_synth0001", GrantIDs: []string{"grt_synth0001"}, Shadow: true}
	wantUnknown(t, "a grant and shadow", run13(t, newEval13(t, f)), "INTERNAL_ERROR", decide.T15DecisionRecorded, decide.StepFailed)
}

// A2026: a CONFIRM the Recorder says is SHADOW stands with no request: nobody is prompted.
func TestAShadowConfirmStandsWithNoRequestAndSaysSo(t *testing.T) {
	f := pendingNew(newFake13())
	f.rec = RecordResult{DecisionID: "dec_synth0001", Shadow: true}
	res := run13(t, confirmEval(t, f))
	if res.Decision.Outcome() != decide.Confirm || !res.Shadow || res.ConfirmationRequestID != "" {
		t.Fatalf("%v shadow %v request %q", res.Decision.Outcome(), res.Shadow, res.ConfirmationRequestID)
	}
}

// A CONFIRM with no shadow and no request ID is still UNKNOWN, and a request with shadow is not a SHADOW CONFIRM.
func TestAConfirmWithNoRequestIsUnknownUnlessShadow(t *testing.T) {
	for name, rec := range map[string]RecordResult{"no request": {DecisionID: "dec_synth0001"}, "shadow and a request": {DecisionID: "dec_synth0001", ConfirmationRequestID: "cfr_synth0001", Shadow: true}} {
		f := pendingNew(newFake13())
		f.rec = rec
		res := run13(t, confirmEval(t, f))
		if res.Decision.Outcome() != decide.Unknown {
			t.Errorf("%s: outcome %v, want UNKNOWN", name, res.Decision.Outcome())
		}
	}
}

// A2026: the flag is the Recorder's alone: no other decision carries it.
func TestOnlyAnAllowOrAConfirmCarriesShadow(t *testing.T) {
	f := newFake13()
	res := run13(t, newEval13(t, f))
	if res.Shadow || !reflect.DeepEqual(res.GrantIDs, []string{"grt_synth0001"}) {
		t.Errorf("a decision the Recorder did not mark carries shadow %v", res.Shadow)
	}
}

// A2026: a CONFIRM that names an open request makes none, so it cannot be a SHADOW one: the flag with an open request is UNKNOWN.
func TestAShadowAnswerToAConfirmThatMadeNoRequestIsUnknown(t *testing.T) {
	f := pendingOpen(newFake13())
	f.rec = RecordResult{DecisionID: "dec_synth0001", Shadow: true}
	if res := run13(t, confirmEval(t, f)); res.Decision.Outcome() != decide.Unknown {
		t.Errorf("outcome %v, want UNKNOWN", res.Decision.Outcome())
	}
}
