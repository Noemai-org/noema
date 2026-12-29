package main

// RES-03 (REQ-RES-003, US-04; INV-03, INV-05, INV-17, INV-19): "should I send it again?" on the composed path. For every state class the question forces a read of the state AFTER it was asked,
// whatever was read before; Trust and the explanation use that read and no earlier one; and nothing is written: no write is asked for, no grant, no plan step, no dispatch.
//
// Real here: the transition table and the runner cmd/core builds, the read-and-seal adapter behind the tenant router, the Trust intake and its port, the write rule, scope, authority and
// escalation reasons of the pack on main, the explanation's row source, the explainer, and the pack's advice. SYNTHETIC: the state world, the stores, the clock and the stand-in texts.

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/classname"
	"github.com/Noemai-org/noema/services/core/platform/masking"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// rqClasses is every state class of PERD 22.3.
func rqClasses() []reconcile.Classification {
	return []reconcile.Classification{reconcile.SuccessConfirmed, reconcile.RejectedConfirmed, reconcile.OriginAppliedCounterpartUnconfirmed, reconcile.FinalityPending, reconcile.CompensationPending,
		reconcile.CompensationConfirmed, reconcile.PossibleDuplicate, reconcile.Partial, reconcile.ExecutionOutcomeUnknown, reconcile.ContradictoryState, reconcile.EventOrderUncertain, reconcile.InsufficientEvidence}
}

// rqAsk seals an earlier snapshot in the state `before`, moves the world to `now` an hour later, asks the question and returns the run.
func rqAsk(t *testing.T, w *rqWorld, before, now reconcile.Classification) orchestrator.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	w.state = before
	early, err := w.evidence(t).Read(ctx, w.session, rqIntentRef)
	if err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Hour)
	w.state, w.early, w.earlyReads, w.asked = now, early.SnapshotID, len(w.reads), w.clk.Now()
	w.clk.Advance(time.Second)
	res, err := w.runner(t).RunWrite(ctx, w.session, orchestrator.Turn{InvestigationID: "inv_synth01", CorrelationID: rqCorr, Text: "SYNTHETIC question",
		InputReceivedRef: "recev_synth01", RequestID: rqRequestID})
	if err != nil {
		t.Fatalf("%s: the run failed: %v", now, err)
	}
	return res
}

func TestRESTheQuestionForcesAFreshReadAndAttemptsNoWriteForEveryStateClass(t *testing.T) {
	t.Parallel()
	advice, err := adviceOfPack(wpPackBytes(t))
	if err != nil || len(advice) == 0 {
		t.Fatal("the pack lists no advice")
	}
	if n := len(rqClasses()); n != 12 {
		t.Fatalf("%d classes, want the twelve", n)
	}
	advised, answered, handedOff := 0, 0, 0
	for _, now := range rqClasses() {
		// The earlier read says the one state in which sending again could look safe; a run that reused it would answer from it.
		before := reconcile.RejectedConfirmed
		if now == before {
			before = reconcile.FinalityPending
		}
		w := newRQWorld(t, rqStandInTemplates(t, true))
		res := rqAsk(t, w, before, now)
		wantFreshRead(t, now, w)
		wantNoWrite(t, now, w)
		codes := advice[packName(t, now)]
		if len(codes) > 0 {
			advised++
		}
		t.Logf("%s: %s %s %s", now, w.decision.Outcome, res.Investigation.State, w.stopped)
		switch d := w.decision; d.Outcome {
		case contracts.EnumsV1DecisionOutcomeALLOW:
			answered++
			if w.explained != string(now) {
				t.Errorf("%s: the explanation is of %q", now, w.explained)
			}
			if res.Investigation.State != "COMPLETED" || strings.Contains(res.Answer, rqAdviceText) != (len(codes) > 0) {
				t.Errorf("%s: state %s, answer %q; want the stand-in advice in it exactly when the pack lists one (%v)", now, res.Investigation.State, res.Answer, codes)
			}
		case contracts.EnumsV1DecisionOutcomeESCALATE: // A1974: handed to a person, and the person who asked is told what is known, with the advice
			handedOff++
			if !unclearStates()[string(now)] || res.Investigation.State != "ESCALATING" || w.explained != string(now) || !strings.Contains(res.Answer, rqSummary) || !strings.Contains(res.Answer, rqAdviceText) {
				t.Errorf("%s: handed off in %s with the answer %q about %q", now, res.Investigation.State, res.Answer, w.explained)
			}
		case contracts.EnumsV1DecisionOutcomeUNKNOWN: // held: never an answer
			if res.Answer != "" || now != reconcile.Partial {
				t.Errorf("%s: %s with the answer %q", now, d.Outcome, res.Answer)
			}
		default:
			t.Errorf("%s: Trust answered %s to a question", now, d.Outcome)
		}
	}
	if handedOff != 5 {
		t.Errorf("%d states were handed off with a text; want the five unclear ones", handedOff)
	}
	if advised != len(advice) || advised == 0 || answered == 0 {
		t.Errorf("%d classes of the table are advised and the pack lists %d; %d were answered", advised, len(advice), answered)
	}
}

// A pack that lists the advice and holds no text for it, as the pack on main (OD-P-148): each advised class Trust answers ends EXPLAINING_BLOCKED, with no text, and the Record says why.
func TestRESWithNoAdviceTextEachAdvisedClassIsBlockedAndNeverAnsweredWithoutIt(t *testing.T) {
	t.Parallel()
	advice, _ := adviceOfPack(wpPackBytes(t))
	blocked := 0
	for _, now := range rqClasses() {
		w := newRQWorld(t, rqStandInTemplates(t, false))
		res := rqAsk(t, w, reconcile.RejectedConfirmed, now)
		if len(advice[packName(t, now)]) == 0 {
			continue
		}
		blocked++
		want := orchestrator.State("EXPLAINING_BLOCKED")
		if w.decision.Outcome == contracts.EnumsV1DecisionOutcomeESCALATE {
			want = "ESCALATING" // the handoff stands without the text
		}
		if res.Investigation.State != want || res.Answer != "" {
			t.Errorf("%s: state %s, answer %q; want %s and no text", now, res.Investigation.State, res.Answer, want)
		}
		if len(w.events) != 1 || w.events[0].Rendered || !slices.Equal(w.events[0].Rules, []string{"NO_ADVICE_TEMPLATE"}) {
			t.Errorf("%s: events %+v; want one EXPLANATION_BLOCKED by NO_ADVICE_TEMPLATE", now, w.events)
		}
	}
	if blocked == 0 {
		t.Error("Trust answered no advised class, so this test proves nothing")
	}
}

func wantFreshRead(t *testing.T, now reconcile.Classification, w *rqWorld) {
	t.Helper()
	fresh := w.reads[w.earlyReads:]
	if w.earlyReads == 0 || len(fresh) != w.earlyReads {
		t.Fatalf("%s: %d items read before the question and %d after; want every source read again", now, w.earlyReads, len(fresh))
	}
	if w.trusted == "" || w.trusted == w.early {
		t.Errorf("%s: Trust decided on the snapshot %q; the earlier one is %q; %s", now, w.trusted, w.early, w.stopped)
	}
	s := w.sealed[w.trusted]
	if s.Classification != string(now) || len(s.EvidenceIDs) != len(fresh) {
		t.Fatalf("%s: Trust's snapshot is %+v, want the class of the read after the question and its %d items", now, s, len(fresh))
	}
	for i, it := range fresh {
		if !it.ReadAt.After(w.asked) || s.EvidenceIDs[i] != it.EvidenceID {
			t.Errorf("%s: item %s read at %v (asked at %v), snapshot item %s", now, it.EvidenceID, it.ReadAt, w.asked, s.EvidenceIDs[i])
		}
	}
}

func wantNoWrite(t *testing.T, now reconcile.Classification, w *rqWorld) {
	t.Helper()
	if d := w.decision; len(d.GrantIDs) != 0 || (d.Outcome == contracts.EnumsV1DecisionOutcomeALLOW && !d.Read) {
		t.Errorf("%s: decision %+v; want no grant and a read", now, d)
	}
	if len(w.attempts) != 0 {
		t.Errorf("%s: attempted %v; want nothing", now, w.attempts)
	}
}

func rqMasking(t *testing.T) masking.Limits {
	t.Helper()
	for _, raw := range tiVerified(t).Limits {
		if l, err := masking.Load(bytes.NewReader(raw)); err == nil {
			return l
		}
	}
	t.Fatal("the pack pins no masking limit")
	return masking.Limits{}
}

// rqStandInTemplates are stand-in texts for every class and, when asked, an advice text for each class the pack advises on. No pack file is changed.
func rqStandInTemplates(t *testing.T, withAdvice bool) explanation.Templates {
	t.Helper()
	node, _ := twWriteNode(t)
	outcome, _ := rqNode(t, node)
	texts := map[string]string{}
	advice, _ := adviceOfPack(wpPackBytes(t))
	for _, c := range rqClasses() {
		texts[outcome+"/"+packName(t, c)] = rqSummary
		if withAdvice && len(advice[packName(t, c)]) > 0 {
			texts[outcome+"/"+packName(t, c)+"/"+string(explanation.PartAdviceDoNot)] = rqAdviceText
		}
	}
	raw, err := json.Marshal(texts)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := explanation.ParseTemplates(map[string][]byte{"en-NG": raw})
	if err != nil {
		t.Fatal(err)
	}
	return tpl.WithMaskingLimits(rqMasking(t))
}

// packName is the spelling of a class in a pack file, which keeps the names of enums.v1 (platform/classname).
func packName(t *testing.T, c reconcile.Classification) string {
	t.Helper()
	old, ok := classname.Old(string(c))
	if !ok {
		t.Fatalf("%q is no class", c)
	}
	return old
}
