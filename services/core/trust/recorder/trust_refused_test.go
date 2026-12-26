package recorder_test

// TRU-14 (A205 Q4, A680, A1290; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001; INV-03, EC-E16): a decision recorded as REJECT is also one TRUST_REFUSED event of its own kind, naming the decision and its
// reason codes, in the decision's own transaction, after DECISION_MADE and never in place of it, with no grant, no plan and no dispatch. No other outcome has one. Real PostgreSQL. All data is
// SYNTHETIC.

import (
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// policyRefusal is a REJECT over a complete basis with the given reasons, two policy versions, two step events and two clocks: every event that may come before a decision.
func policyRefusal(t *testing.T, reasons ...decide.ReasonCode) recorder.Request {
	t.Helper()
	b := evaluatedRules(t, twoVersions...)
	d, err := resolved(t).Reject(decide.Authority{Technical: decide.Pass, Policy: decide.Fail, Business: decide.NotEvaluated}, reasons...)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	return withClocks(withStepEvents(policyRequest(t, d, b)))
}

// earlyRefusal is a REJECT for the reason that was reached before the policy was read: its basis is null and the turn keys it (A680).
func earlyRefusal(t *testing.T, reason string) recorder.Request {
	t.Helper()
	r := gateRequest(t, decide.T4Capability, turnA, principalA)
	d, err := resolved(t).Reject(decide.Authority{Technical: decide.Pass, Policy: decide.NotEvaluated, Business: decide.NotEvaluated}, reasonCode(t, reason))
	if err == nil {
		d, err = r.Evaluated.Attach(d)
	}
	if err != nil {
		t.Fatal(err)
	}
	r.Decision = d
	return r
}

func reasonCode(t *testing.T, code string) decide.ReasonCode {
	t.Helper()
	r, err := decide.Core(code)
	if err != nil {
		r, err = decide.Pack("test", code)
	}
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// refusedAccept is the REJECT that refuses an ACCEPT whose binding changed (A897).
func refusedAccept(t *testing.T, w *world) recorder.Request {
	t.Helper()
	r := policyRefusal(t, reasonCode(t, "NOT_AUTHORIZED"))
	r.RefusedRequestID = w.openRequest(t)
	return r
}

// eventNames is the chain's event types, in order.
func (w *world) eventNames(t *testing.T) string {
	t.Helper()
	var out []string
	for _, e := range w.events(t) {
		name, _, _ := strings.Cut(e, ":")
		out = append(out, name)
	}
	return strings.Join(out, ",")
}

const refusalOrder = "CANDIDATES_RESOLVED,STATE_RECONCILED,POLICY_EVALUATED,POLICY_EVALUATED,SLA_EVALUATED,SLA_EVALUATED,DECISION_MADE,SECURITY_EVENT,TRUST_REFUSED"

func TestEachRefusalAppendsOneTrustRefusedWithItsReasonsBesideItsDecisionAndNothingElse(t *testing.T) { // the plan row; A205 Q4, A680; REQ-TRU-001
	for name, c := range map[string]struct {
		request func(*world) recorder.Request
		events  string
		reasons []any
	}{
		"T1, no valid intent":  {func(*world) recorder.Request { return gateRequest(t, decide.T1AdmittedIntent, turnA, principalA) }, "DECISION_MADE,TRUST_REFUSED", []any{"INTENT_INVALID"}},
		"T2, no session":       {func(*world) recorder.Request { return gateRequest(t, decide.T2Session, turnA, principalA) }, "DECISION_MADE,TRUST_REFUSED", []any{"UNAUTHENTICATED"}},
		"T4, a prohibited one": {func(*world) recorder.Request { return gateRequest(t, decide.T4Capability, turnA, principalA) }, "DECISION_MADE,TRUST_REFUSED", []any{"PROHIBITED_CAPABILITY"}},
		"T5, out of scope":     {func(*world) recorder.Request { return gateRequest(t, decide.T5Scope, turnA, principalA) }, "DECISION_MADE,TRUST_REFUSED", []any{"OUT_OF_SCOPE"}},
		"T6, not permitted":    {func(*world) recorder.Request { return gateRequest(t, decide.T6TechnicalAuthority, turnA, principalA) }, "DECISION_MADE,TRUST_REFUSED", []any{"NOT_AUTHORIZED"}},
		"T8, another person's": {func(*world) recorder.Request { return earlyRefusal(t, "NOT_FOUND_OR_NOT_AUTHORIZED") }, "DECISION_MADE,TRUST_REFUSED", []any{"NOT_FOUND_OR_NOT_AUTHORIZED"}},
		"T11, over the rate":   {func(*world) recorder.Request { return earlyRefusal(t, "RATE_LIMITED") }, "DECISION_MADE,TRUST_REFUSED", []any{"RATE_LIMITED"}},
		"T11, no rule at all":  {func(*world) recorder.Request { return earlyRefusal(t, "NO_PERMITTING_RULE") }, "DECISION_MADE,TRUST_REFUSED", []any{"NO_PERMITTING_RULE"}},
		"T11, a policy, two reasons": {func(*world) recorder.Request {
			return policyRefusal(t, reasonCode(t, "NO_PERMITTING_RULE"), reasonCode(t, "test.reason.admission_hold"))
		}, strings.Replace(refusalOrder, "SECURITY_EVENT,", "", 1), []any{"NO_PERMITTING_RULE", "test.reason.admission_hold"}},
		"T13, a decline":         {func(w *world) recorder.Request { return declinedReject(t, "evs_01ABC", w.openRequest(t)) }, "POLICY_EVALUATED,DECISION_MADE,TRUST_REFUSED", []any{"DECLINED_BY_APPROVER"}},
		"T13, an ACCEPT refused": {func(w *world) recorder.Request { return refusedAccept(t, w) }, refusalOrder, []any{"NOT_AUTHORIZED"}},
	} {
		w := newWorld(t)
		res, err := w.write(t, c.request(w), true)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := w.eventNames(t); got != c.events {
			t.Errorf("%s: events %s\nwant %s", name, got, c.events)
		}
		dec := string(res.Record.DecisionId)
		rows := w.eventsOf(t, "TRUST_REFUSED")
		if len(rows) != 1 {
			t.Fatalf("%s: %d TRUST_REFUSED events, want one", name, len(rows))
		}
		if r := rows[0]; r.ObjectRef != dec || r.WrittenBy != "core-trust" || r.Actor != "core-trust" || r.CorrelationID != "corr_ABC123" || r.SchemaVersion != "4.11" {
			t.Errorf("%s: the event is %+v", name, r)
		}
		if got, want := payloadOf(t, rows[0]), (map[string]any{"decision_id": dec, "reason_codes": c.reasons}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: payload %v, want %v", name, got, want)
		}
		made := payloadOf(t, w.eventsOf(t, "DECISION_MADE")[0]) // the decision keeps its own event (REQ-TRU-001 "Audit")
		if made["decision_outcome"] != "REJECT" || made["decision_id"] != dec || !reflect.DeepEqual(made["reason_codes"], c.reasons) {
			t.Errorf("%s: DECISION_MADE %v", name, made)
		}
		if n := w.count(t, recordsQ); n != 1 || len(res.Grants) != 0 {
			t.Errorf("%s: %d decision records and %d grants, want 1 and 0", name, n, len(res.Grants))
		}
		for _, table := range []string{"decision_grant", "decision_plan_inputs", "idempotency_record", "outbox_event", "effect_slot"} { // INV-03: no grant, no plan, no dispatch
			if n := w.count(t, "SELECT count(*) FROM "+table); n != 0 {
				t.Errorf("%s: %d rows in %s after a refusal", name, n, table)
			}
		}
		if n, err := chain.Verify(ctx(t), w.admin, tenant); err != nil || n != int64(strings.Count(c.events, ",")+1) {
			t.Errorf("%s: chain verify: %d %v", name, n, err)
		}
	}
}

func TestADecisionThatIsNoRefusalWritesNoTrustRefused(t *testing.T) { // PERD 23.1: only REJECT is "not permitted"
	requests := map[string]func(*world) recorder.Request{
		"ALLOW": func(*world) recorder.Request {
			b := evaluated(t)
			return request(t, decision(t, decide.Allow, b), b, step(t))
		},
		"WAIT": func(*world) recorder.Request { b := evaluated(t); return request(t, decision(t, decide.Wait, b), b) },
		"ESCALATE": func(*world) recorder.Request {
			b := evaluated(t)
			return request(t, decision(t, decide.Escalate, b), b)
		},
		"CONFIRM": func(w *world) recorder.Request { return confirmRequest(t, w, "evs_01ABC", true) },
		"CLARIFY": func(*world) recorder.Request { return earlyClarifyRequest(t, turnA, principalA, optionFacts()) },
		"UNKNOWN": func(*world) recorder.Request {
			d, err := decide.FailAtGate(decide.T3WritesEnabled, 2)
			b := evaluated(t)
			if err == nil {
				d, err = b.Attach(d)
			}
			if err != nil {
				t.Fatal(err)
			}
			return request(t, d, b)
		},
	}
	for outcome, build := range requests {
		w := newWorld(t)
		res, err := w.write(t, build(w), true)
		if err != nil || string(res.Record.Outcome) != outcome {
			t.Fatalf("%s: %s, %v", outcome, res.Record.Outcome, err)
		}
		if got := w.eventsOf(t, "TRUST_REFUSED"); len(got) != 0 {
			t.Errorf("%s: %d TRUST_REFUSED events, want none", outcome, len(got))
		}
	}
}

func TestAFailedAppendAtAnyEventOfARefusalLeavesNothing(t *testing.T) { // EC-E16, REQ-AUD-001: a crash at each of the nine events
	for i, name := range strings.Split(refusalOrder, ",") {
		w := newWorld(t)
		clk := clock.NewManual(epoch)
		w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: i + 1})
		res, err := w.write(t, refusedAccept(t, w), true)
		if !errors.Is(err, errBoom) || (i >= 2 && !strings.Contains(err.Error(), "append "+name)) {
			t.Fatalf("append %d: got %v, want the failure of %s", i+1, err, name)
		}
		if res.Record.DecisionId != "" {
			t.Errorf("append %d: a failed write returned %+v", i+1, res)
		}
		w.nothingRemains(t, name)
	}
}

func TestARolledBackRefusalLeavesNoTrustRefused(t *testing.T) { // EC-E16
	w := newWorld(t)
	if _, err := w.write(t, gateRequest(t, decide.T4Capability, turnA, principalA), false); err != nil {
		t.Fatal(err)
	}
	w.nothingRemains(t, "a rolled-back refusal")
}

func TestConcurrentWritersAndAReplayOfOneRefusalRecordItOnce(t *testing.T) { // A186, A581
	for name, build := range map[string]func() recorder.Request{
		"early":  func() recorder.Request { return gateRequest(t, decide.T4Capability, turnA, principalA) },
		"policy": func() recorder.Request { return policyRefusal(t, reasonCode(t, "NOT_AUTHORIZED")) },
	} {
		w := newWorld(t)
		c := ctx(t)
		errs := make([]error, 4)
		var wg sync.WaitGroup
		for i := range errs {
			r := build()
			wg.Add(1)
			go func() {
				defer wg.Done()
				tx, err := w.trust.Begin(c)
				if err != nil {
					errs[i] = err
					return
				}
				defer func() { _ = tx.Rollback(c) }()
				if _, err = w.w.Write(c, tx, r); err == nil {
					err = tx.Commit(c)
				}
				errs[i] = err
			}()
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		before := w.events(t)
		if _, err := w.write(t, build(), true); err != nil { // and a later replay
			t.Fatalf("%s: %v", name, err)
		}
		if after := w.events(t); !reflect.DeepEqual(after, before) {
			t.Errorf("%s: a replay changed the chain from %v to %v", name, before, after)
		}
		if refused, made := len(w.eventsOf(t, "TRUST_REFUSED")), len(w.eventsOf(t, "DECISION_MADE")); refused != 1 || made != 1 {
			t.Errorf("%s: %d TRUST_REFUSED and %d DECISION_MADE, want one of each", name, refused, made)
		}
	}
}

func TestARefusalNamingAnotherTenantLeavesNothing(t *testing.T) { // REQ-SEC-004, INV-12
	w := newWorld(t)
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_bb', 'B')`); err != nil {
		t.Fatal(err)
	}
	r := gateRequest(t, decide.T4Capability, turnA, principalA)
	r.TenantID = "ten_bb"
	if _, err := w.write(t, r, true); err == nil {
		t.Fatal("a refusal naming ten_bb was written through ten_aa's login")
	}
	w.nothingRemains(t, "another tenant named in a refusal")
}
