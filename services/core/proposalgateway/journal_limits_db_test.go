package proposalgateway

// BEN-39 P7 on a real PostgreSQL (A1490 §1.3 "No probing"; A1490 D9; A1512 threat table; cases 32 and 33; INV-30; REQ-SEC-004; SYNTHETIC): the agent-edge limits are
// counted from the Record alone, the only store; there is no counter table and no in-process count. An agent over its rate in the window is refused before
// anything is appended (case 33), and its repeats count. A principal whose proposals for one target were refused that many times in the window is throttled
// on that target, whatever agent sends the next one (case 32); another target, another principal, an ALLOW and an old refusal do not move it. The windows count
// back from the receipt's time. The tests that append run in CI (the local database has no pgsodium); the lock test appends nothing.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// at moves the Record's clock and gives the time a receipt made now carries.
func (w dbWorld) at(d time.Duration) time.Time {
	w.clk.Advance(d)
	return w.clk.Now()
}

func onTarget(r Received, target string, at time.Time) Received {
	r.Payload.TargetRef = contracts.CommonV3ResourceRef(target)
	r.At = at
	return r
}

// decide appends what Trust or the gate would append on the proposal's correlation: a DECISION_MADE with the outcome, or an INTENT_REJECTED_AT_GATE.
func (w dbWorld) decide(tenant string, r Received, eventType, outcome string) {
	w.t.Helper()
	emitter, payload := "core-trust", map[string]any{"decision_id": "dec_" + r.CorrelationID[5:], "decision_outcome": outcome, "reason_codes": []string{"NO_PERMITTING_RULE"}, "sig_key_id": "k1"}
	if eventType == "INTENT_REJECTED_AT_GATE" {
		emitter, payload = "core-workflows", map[string]any{"reason_codes": []string{"INTENT_INVALID"}}
	}
	pool, ok := w.logins[tenant+"/"+emitter]
	if !ok {
		pool = testpg.EmitterLogin(w.t, w.admin, w.dsn, tenant, emitter)
		w.logins[tenant+"/"+emitter] = pool
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Both are record-event.v3 types: their actor names the principal's kind in its stored name (chain.StoredKind), not the v6 spelling of PROPOSAL_RECEIVED's actor.
	kind, id, _ := strings.Cut(r.Actor, ":")
	if _, err := w.j.Appender.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: chain.StoredKind(kind) + ":" + id, EventType: eventType,
		ObjectRef: string(r.Payload.ProposalId), Payload: payload}); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		w.t.Fatal(err)
	}
}

func withLimits(w dbWorld, l Limits) dbWorld {
	j := *w.j
	j.Limits = l
	w.j = &j
	return w
}

func TestAnAgentOverItsRateIsRefusedBeforeAnythingIsAppended(t *testing.T) {
	w := withLimits(newDBWorld(t), Limits{AgentRequests: 2, AgentWindow: 10 * time.Minute, TargetDenials: 1000, DenialWindow: time.Hour, SecurityEvents: 1000, SecurityWindow: time.Hour})
	ctx := context.Background()
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1)); err != nil {
		t.Fatal(err)
	}
	if got, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_AGAIN1", h1, s2)); err != nil || !got.Deduplicated {
		t.Fatalf("the repeat: %+v %v", got, err) // the second request of the window: a repeat counts
	}
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_THIRD1", h2, s3)); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("the third request of a rate of two: %v; want ErrRateLimited", err)
	}
	if w.events("ten_aa", "PROPOSAL_RECEIVED") != 1 || w.events("ten_aa", "PROPOSAL_DEDUPLICATED") != 1 {
		t.Fatal("a request over the rate was appended")
	}
	// Another agent of the same principal has its own rate; another tenant's agent is not counted.
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH02", rq2, "prp_AGENT2", h2, "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd")); err != nil {
		t.Fatalf("another agent: %v", err)
	}
	if _, err := w.j.Receive(ctx, received("ten_bb", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_TENB01", h2, "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee")); err != nil {
		t.Fatalf("another tenant: %v", err)
	}
	// Past the window the agent's earlier requests no longer count.
	later := received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_LATER1", h2, s3)
	later.At = w.at(10*time.Minute + time.Second)
	if _, err := w.j.Receive(ctx, later); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestRefusedProposalsForOneTargetThrottleThePrincipalOnItAcrossAgents(t *testing.T) {
	w := withLimits(newDBWorld(t), Limits{AgentRequests: 1000, AgentWindow: time.Hour, TargetDenials: 2, DenialWindow: 30 * time.Minute, SecurityEvents: 1000, SecurityWindow: time.Hour})
	ctx := context.Background()
	const target, other = "work.item:IT-7", "work.item:IT-8"
	sig := func(c string) string { return "sha256:" + repeat(c) }
	receive := func(r Received) error {
		_, err := w.j.Receive(ctx, r)
		return err
	}
	r1 := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", "2b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_DENY01", h1, sig("1")), target, w.clk.Now())
	if err := receive(r1); err != nil {
		t.Fatal(err)
	}
	w.decide("ten_aa", r1, "DECISION_MADE", "REJECT")
	allowed := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", "3b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_ALLOW1", h1, sig("2")), target, w.clk.Now())
	if err := receive(allowed); err != nil {
		t.Fatal(err)
	}
	w.decide("ten_aa", allowed, "DECISION_MADE", "ALLOW") // an ALLOW is not a denial
	if err := receive(onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", "4b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_UNDER1", h1, sig("3")), target, w.clk.Now())); err != nil {
		t.Fatalf("one denial of two: %v", err)
	}
	r2 := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH02", "5b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_DENY02", h1, sig("4")), target, w.clk.Now())
	if err := receive(r2); err != nil {
		t.Fatal(err)
	}
	w.decide("ten_aa", r2, "INTENT_REJECTED_AT_GATE", "")
	// Two denials on the target, by two agents of one principal: the next proposal on it, from either agent, is throttled.
	for _, agent := range []string{"agt_SYNTH01", "agt_SYNTH02", "agt_SYNTH03"} {
		r := onTarget(received("ten_aa", "usr_SYNTH01", agent, "6b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_OVER01", h1, sig("5")), target, w.clk.Now())
		if err := receive(r); !errors.Is(err, ErrThrottled) {
			t.Fatalf("%s on a target with two denials: %v; want ErrThrottled", agent, err)
		}
	}
	// Another target and another principal are not throttled.
	if err := receive(onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", "7b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_OTHER1", h1, sig("6")), other, w.clk.Now())); err != nil {
		t.Fatalf("another target: %v", err)
	}
	if err := receive(onTarget(received("ten_aa", "usr_SYNTH02", "agt_SYNTH01", "8b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_PRIN02", h1, sig("7")), target, w.clk.Now())); err != nil {
		t.Fatalf("another principal: %v", err)
	}
	// A repeat of a proposal received before the throttle is answered with the original, never throttled.
	if got, err := w.j.Receive(ctx, r1); err != nil || !got.Deduplicated {
		t.Fatalf("a repeat of the first proposal: %+v %v; want the original", got, err)
	}
	// Past the window the old denials no longer count.
	if err := receive(onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", "9b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_LATER1", h1, sig("8")), target, w.at(30*time.Minute+time.Second))); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func repeat(c string) string {
	out := ""
	for len(out) < 64 {
		out += c + "a"
	}
	return out[:64]
}

// Case 33 under a burst: the agent's rate is counted under the agent's lock. While another receipt of the same agent holds it, the count waits and, past the
// deadline, refuses; it never counts beside the holder. Another agent's count does not wait. Nothing is appended, so this runs without pgsodium too.
func TestTheAgentsRateIsCountedUnderTheAgentsLock(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	begin := func() pgx.Tx {
		tx, err := w.j.Append["ten_aa"].Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(ctx) }) // before the database is dropped
		return tx
	}
	holder := begin()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "agent-rate|ten_aa|agt_SYNTH01"); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := w.j.underAgentRate(short, begin(), w.j.Read["ten_aa"], received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1)); err == nil {
		t.Fatal("the agent's rate was counted beside a holder of the agent's lock")
	}
	other, cancelOther := context.WithTimeout(ctx, 5*time.Second)
	defer cancelOther()
	if err := w.j.underAgentRate(other, begin(), w.j.Read["ten_aa"], received("ten_aa", "usr_SYNTH01", "agt_SYNTH02", rq1, "prp_AGENT2", h1, s2)); err != nil {
		t.Fatalf("another agent waited on the first agent's lock: %v", err)
	}
}
