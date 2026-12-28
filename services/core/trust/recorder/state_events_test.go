package recorder_test

// A1290 (REQ-AUD-001, REQ-AMB-002, REQ-RES-001; EC-E16; RES-02): the Writer appends CANDIDATES_RESOLVED and STATE_RECONCILED with the decision, in its transaction, before DECISION_MADE, written by
// core-trust; an event for a step the evaluation did not run is never written; a malformed request is refused before anything is written; a failed append rolls the decision back. Real PostgreSQL.
// All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func syntheticResolution() candidaterank.Resolution {
	return candidaterank.Resolution{State: candidaterank.AutoResolved, Ranked: []candidaterank.Scored{{ID: "cand_01", ScoreBP: 9100}}, TopBP: 9100, MarginBP: 9100, AboveFloor: 1, ResolvedID: "cand_01"}
}

func withStepEvents(r recorder.Request) recorder.Request {
	r.Resolution = &recorder.ResolutionRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, Resolution: syntheticResolution()}
	r.Reconciliation = &recorder.ReconciliationRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, Classification: "SUCCESS_CONFIRMED", FactStatus: "KNOWN", Source: "mock-source"}
	return r
}

func TestEachStepEventIsWrittenWithTheDecisionBeforeItByCoreTrust(t *testing.T) { // A1290, EC-E16
	w := newWorld(t)
	b := evaluated(t)
	d := decision(t, decide.Escalate, b)
	if _, err := w.write(t, withStepEvents(request(t, d, b)), true); err != nil {
		t.Fatal(err)
	}
	rows, err := chain.ReadChain(ctx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, r := range rows {
		order = append(order, r.EventType)
		if (r.EventType == "CANDIDATES_RESOLVED" || r.EventType == "STATE_RECONCILED") && (r.WrittenBy != "core-trust" || r.Actor != "core-trust") {
			t.Errorf("%s written by %q as %q, want core-trust", r.EventType, r.WrittenBy, r.Actor)
		}
		if r.EventType == "CANDIDATES_RESOLVED" && !strings.HasPrefix(r.ObjectRef, "cns_") || r.EventType == "STATE_RECONCILED" && !strings.HasPrefix(r.ObjectRef, "rec_") {
			t.Errorf("%s object %q has the wrong prefix", r.EventType, r.ObjectRef)
		}
		if r.EventType == "STATE_RECONCILED" {
			var got map[string]any
			if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &got) != nil || got["classification"] != "SUCCESS_CONFIRMED" || got["fact_status"] != "KNOWN" || got["source"] != "mock-source" || len(got) != 3 {
				t.Errorf("STATE_RECONCILED payload %v", got)
			}
		}
	}
	if got := strings.Join(order, ","); !strings.HasSuffix(got, "CANDIDATES_RESOLVED,STATE_RECONCILED,POLICY_EVALUATED,DECISION_MADE") {
		t.Errorf("events %s, want CANDIDATES_RESOLVED, STATE_RECONCILED, POLICY_EVALUATED, DECISION_MADE in that order", got)
	}
}

func TestNoStepEventIsWrittenForAStepTheEvaluationDidNotRun(t *testing.T) { // A1290
	w := newWorld(t)
	b := evaluated(t)
	if _, err := w.write(t, request(t, decision(t, decide.Escalate, b), b), true); err != nil {
		t.Fatal(err)
	}
	for _, e := range w.events(t) {
		if strings.HasPrefix(e, "CANDIDATES_RESOLVED") || strings.HasPrefix(e, "STATE_RECONCILED") {
			t.Errorf("event %s written for a step that was not run", e)
		}
	}
}

func TestAMalformedStepEventIsRefusedBeforeAnythingIsWritten(t *testing.T) { // A1290
	w := newWorld(t)
	b := evaluated(t)
	for name, mutate := range map[string]func(*recorder.Request){
		"an unknown classification":        func(r *recorder.Request) { r.Reconciliation.Classification = "WELL_ISH" },
		"a fact status that is not one":    func(r *recorder.Request) { r.Reconciliation.FactStatus = "FINE" },
		"a source that is free text":       func(r *recorder.Request) { r.Reconciliation.Source = "a b\nc" },
		"another tenant's reconciliation":  func(r *recorder.Request) { r.Reconciliation.TenantID = "ten_other" },
		"another correlation's resolution": func(r *recorder.Request) { r.Resolution.CorrelationID = "corr_other" },
		"a resolution with no state":       func(r *recorder.Request) { r.Resolution.Resolution.State = "" },
		"a malformed candidate set":        func(r *recorder.Request) { r.Resolution.SetID = "set 1" },
	} {
		r := withStepEvents(request(t, decision(t, decide.Escalate, b), b))
		mutate(&r)
		if _, err := w.write(t, r, true); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: got %v, want ErrRequest", name, err)
		}
	}
	w.nothingRemains(t, "a refused step event")
}

func TestAFailedStepEventAppendRollsTheDecisionBack(t *testing.T) { // A1290, EC-E16: the Record comes first
	w := newWorld(t)
	clk := clock.NewManual(epoch)
	base := ids.New(clk, rand.New(rand.NewSource(3)))
	w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: base, prefix: "recev", nth: 1}) // the first event of the decision, CANDIDATES_RESOLVED, fails
	b := evaluated(t)
	_, err := w.write(t, withStepEvents(request(t, decision(t, decide.Escalate, b), b)), true)
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "append CANDIDATES_RESOLVED") {
		t.Fatalf("got %v, want the CANDIDATES_RESOLVED append failure", err)
	}
	if got := w.events(t); len(got) != 0 {
		t.Fatalf("events remain: %v", got)
	}
	w.nothingRemains(t, "a failed step event")
}
