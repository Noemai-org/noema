package main

// A2315 (OD-P-326): an evaluation whose last repeat failed is decided by Trust, as an ESCALATE for that reason alone, and the normal handoff follows (REQ-TRU-010, REQ-STM-001, REQ-RCV-001, REQ-SEC-004; INV-03, INV-07,
// INV-12, INV-25, INV-30; EC-E16). PostgreSQL, the Record chain, Trust's intake and its recorder are real; the evaluation that fails and the start of the handoff's workflow are doubles. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// rfDecision is the one decision of a failed evaluation: no evidence, no policy and no freshness are claimed, and no layer of the authority is said to have been evaluated.
const rfDecision = `ESCALATE ["EVALUATION_FAILED"] snapshot=null policy=null freshness=null NOT_EVALUATED/NOT_EVALUATED/NOT_EVALUATED`

// decisions lists what Trust recorded, as the decision documents say it.
func (w *wtWorld) decisions() string {
	w.t.Helper()
	var s string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT coalesce(string_agg(outcome || ' ' || (json -> 'reason_codes')::text || ' snapshot=' || (json -> 'evidence_snapshot_id')::text || ' policy=' || (json -> 'policy_version')::text ||
		' freshness=' || (json -> 'evidence_freshness')::text || ' ' || (json -> 'authority' ->> 'technical') || '/' || (json -> 'authority' ->> 'policy') || '/' || (json -> 'authority' ->> 'business'), '; ' ORDER BY created_at, decision_id), '')
		FROM decision_record`).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// verified admits the next version of the intent with the hash of its own document, so that Trust, which verifies what it decides on, takes it.
func (w *wtWorld) verified() {
	w.t.Helper()
	const next = `SELECT version + 1, (json || jsonb_build_object('version', version + 1, 'supersedes', intent_id || '@' || version))::text FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 ORDER BY version DESC LIMIT 1`
	var version int
	var doc string
	if err := w.admin.QueryRow(clzCtx(w.t), next, clzTenant, ansIntent).Scan(&version, &doc); err != nil {
		w.t.Fatal(err)
	}
	dec, members := json.NewDecoder(strings.NewReader(doc)), map[string]any(nil)
	dec.UseNumber()
	if err := dec.Decode(&members); err != nil {
		w.t.Fatal(err)
	}
	hash, err := crypto.HashOf(members)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.admin.Exec(clzCtx(w.t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, supersedes, intent_node, intent_hash, correlation_id, json, subject_ref)
		SELECT tenant_id, intent_id, $3, intent_id || '@' || version, intent_node, $4, correlation_id, $5::jsonb, $6
		FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 AND version = $3 - 1`, clzTenant, ansIntent, version, hash, doc, wtSubject); err != nil {
		w.t.Fatal(err)
	}
}

// rfStarts stands in the place of the handoff's workflow. A start that works spends its first grant, as the workflow does at once.
type rfStarts struct {
	w    *wtWorld
	mu   sync.Mutex
	got  []orchestrator.EscalationRequest
	who  []orchestrator.Session
	then func(orchestrator.EscalationRequest) error
}

func (r *rfStarts) Start(_ context.Context, s orchestrator.Session, e orchestrator.EscalationRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got, r.who = append(r.got, e), append(r.who, s)
	if r.then != nil {
		return r.then(e)
	}
	r.w.append("GRANT_SPENT", "grt_synth01", nil)
	return nil
}

type rfQueue struct{}

func (rfQueue) QueueFor(context.Context, orchestrator.Session, string) (string, error) {
	return "SYNTHETIC_QUEUE", nil
}

// handsOff is keepsFailing for one repeat, with a handoff that can start.
func handsOff(t *testing.T) (*wtWorld, *rfStarts) {
	t.Helper()
	w := keepsFailing(t, 1)
	r := &rfStarts{w: w}
	w.resWorld.runner.WithEscalation(r).WithEscalationQueues(rfQueue{})
	return w, r
}

// one wants the investigation ESCALATING on Trust's one decision, and the handoff of that decision started so many times, every time for the same request.
func (w *wtWorld) one(when string, r *rfStarts, starts int) {
	w.t.Helper()
	if w.state() != "ESCALATING" || w.count("DECISION_MADE") != 1 || w.decisions() != rfDecision || w.count("OPS_ALERT_RAISED") != 1 || len(r.got) != starts {
		w.t.Fatalf("%s: state %s, decisions %s, %d starts of %d, events %v, failures %s", when, w.state(), w.decisions(), len(r.got), starts, w.events(), w.failed.all())
	}
	var id string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT decision_id FROM decision_record`).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	want := orchestrator.EscalationRequest{InvestigationID: resInv, DispositionDecisionID: id, IntentRef: w.about().IntentRef, Queue: "SYNTHETIC_QUEUE"}
	for i, got := range r.got {
		if got != want || r.who[i].TenantID != clzTenant || r.who[i].PrincipalID != clzUser {
			w.t.Errorf("%s: started %+v as %+v; want %+v", when, got, r.who[i], want)
		}
	}
}

func TestA2315AFailedEvaluationIsDecidedAndHandedOffOnce(t *testing.T) {
	w, r := handsOff(t)
	w.round()
	w.one("the last repeat failed", r, 1)
	events := strings.Join(w.events(), " ")
	if d := strings.Index(events, "DECISION_MADE"); d < 0 || d > strings.LastIndex(events, "INVESTIGATION_STATE_CHANGED") {
		t.Errorf("the decision comes before the move it causes: %s", events)
	}
	var matter string
	if err := w.admin.QueryRow(clzCtx(t), `SELECT (payload -> 'handoff' ->> 'target_confirmed') || ' ' || coalesce(payload -> 'handoff' ->> 'evidence_ref', 'none') || ' ' || coalesce(payload -> 'handoff' ->> 'target_masked', 'none')
		FROM record_event WHERE event_type = 'DECISION_MADE'`).Scan(&matter); err != nil || matter != "false none none" {
		t.Errorf("the handoff claims %q, %v; nothing was evaluated", matter, err)
	}
	for range 2 {
		w.round()
	}
	w.cont.resume(clzCtx(t))
	w.cont.wg.Wait()
	w.one("later rounds and a restart", r, 1)
	if w.state() == "ESCALATED" { // A1850
		t.Error("ESCALATED with no delivery")
	}
}

// A process can stop between any two steps. What follows makes no second decision and no second handoff, and leaves none unmade.
func TestA2315ACrashAtAnyStepLeavesOneDecisionAndOneHandoff(t *testing.T) {
	t.Run("after the decision, before the move", func(t *testing.T) {
		w, r := handsOff(t)
		mend := func() {}
		w.runner.then = func(wtCall) error { mend = w.breaks(clzTenant, noRecord); return errors.New(rpFault) }
		w.round()
		if w.state() != "EVALUATING" || w.count("DECISION_MADE") != 1 || len(r.got) != 0 {
			t.Fatalf("state %s, %d starts, events %v", w.state(), len(r.got), w.events())
		}
		mend()
		w.cont = w.process()
		w.states(w.cont, 1)
		w.round()
		w.one("the next process", r, 1)
	})
	t.Run("after the move, before the start", func(t *testing.T) {
		w, r := handsOff(t)
		r.then = func(orchestrator.EscalationRequest) error { return errors.New(rpFault) }
		w.round()
		w.one("the start did not happen", r, 1)
		r.then = nil
		w.cont = w.process()
		w.states(w.cont, 1)
		w.cont.resume(clzCtx(t))
		w.one("another process may still be starting it", r, 1)
		w.round()
		w.one("once none can be", r, 2)
		w.round()
		w.one("afterwards", r, 2)
	})
	t.Run("after the grant of the first write, before the start", func(t *testing.T) {
		w, r := handsOff(t)
		r.then = func(e orchestrator.EscalationRequest) error {
			w.append("DECISION_MADE", "dec_synthstep1", map[string]any{"decision_id": "dec_synthstep1", "decision_outcome": "ALLOW", "disposition_decision_id": e.DispositionDecisionID})
			w.append("GRANT_ISSUED", "grt_synth01", map[string]any{"grant_id": "grt_synth01", "decision_id": "dec_synthstep1"})
			return errors.New(rpFault)
		}
		w.round()
		r.then = nil
		w.round()
		w.round()
		if len(r.got) != 2 || r.got[0].CreateGrantID != "" || r.got[1].CreateGrantID != "grt_synth01" || r.got[1].DispositionDecisionID != r.got[0].DispositionDecisionID {
			t.Errorf("started %+v; the second start takes the grant that was issued", r.got)
		}
	})
	t.Run("Trust refused the first write", func(t *testing.T) { // as for every other handoff, the refusal stands: Trust is not asked until it agrees
		w, r := handsOff(t)
		r.then = func(e orchestrator.EscalationRequest) error {
			w.append("DECISION_MADE", "dec_synthstep1", map[string]any{"decision_id": "dec_synthstep1", "decision_outcome": "REJECT"})
			return errors.New(rpFault)
		}
		w.round()
		w.round()
		w.round()
		if len(r.got) != 1 {
			t.Errorf("started %d times", len(r.got))
		}
	})
}

func TestA2315TwoWorkersMakeOneDecisionAndOneHandoff(t *testing.T) {
	w, r := handsOff(t)
	other := w.process()
	w.states(other, 1)
	for range 3 {
		w.clk.Advance(w.cont.run + time.Second)
		var wg sync.WaitGroup
		for _, c := range []*waitContinuation{w.cont, other} {
			wg.Add(1)
			go func() { defer wg.Done(); c.pass(clzCtx(t)); c.wg.Wait() }()
		}
		wg.Wait()
	}
	w.one("two workers", r, 1)
}

// rfAway is Trust's Record while its store is away.
type rfAway struct{}

func (rfAway) Record(context.Context, intake.RecordRequest) (intake.RecordResult, error) {
	return intake.RecordResult{}, errors.New(rpFault)
}

// EC-E16: while Trust's decision cannot be written nothing is claimed and nothing is sent, however many rounds there are; it is written once the store answers.
func TestA2315WhileTheRecordIsAwayNothingIsClaimedOrSent(t *testing.T) {
	w, r := handsOff(t)
	real := w.svc.Ports.Recorder
	w.svc.Ports.Recorder = rfAway{}
	for range 3 {
		w.round()
		w.check("while it is away", "EVALUATING", 2, 1, 0)
	}
	if len(r.got) != 0 || !strings.Contains(w.failed.all(), resInv) {
		t.Errorf("%d starts, failures %q: the rounds that could not decide are reported", len(r.got), w.failed.all())
	}
	w.svc.Ports.Recorder = real
	w.round()
	w.one("once it answers", r, 1)
}

// INV-25: an evaluation that recorded a decision and then failed is a failed evaluation. Its own decision is left as it is, and the failure has its own.
func TestA2315AFailureAfterADecisionHasItsOwnDecision(t *testing.T) {
	w, r := handsOff(t)
	w.runner.then = func(c wtCall) error {
		if _, err := w.c.Ports.Trust.Decide(orchestrator.WithTurnID(clzCtx(t), c.turn), c.s, c.ref, orchestrator.EvidenceRef{}); err != nil {
			t.Error(err)
		}
		return errors.New(rpFault)
	}
	w.round()
	w.round()
	if got := w.decisions(); w.state() != "ESCALATING" || strings.Count(got, "; ") != 1 || !strings.HasSuffix(got, rfDecision) || strings.HasPrefix(got, rfDecision) || len(r.got) != 1 {
		t.Errorf("state %s, decisions %s, %d starts, failures %s", w.state(), got, len(r.got), w.failed.all())
	}
}
