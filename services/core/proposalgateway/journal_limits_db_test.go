package proposalgateway

// BEN-39 P7 on a real PostgreSQL (A1490 §1.3 "No probing"; A1490 D9; A1512 threat table; cases 32 and 33; INV-30; REQ-SEC-004; SYNTHETIC): the agent-edge limits are
// counted from the Record alone, the only store; there is no counter table and no in-process count. An agent over its rate in the window is refused before
// anything is appended (case 33), and its repeats count. A principal whose proposals for one target were refused that many times in the window is throttled
// on that target, whatever agent sends the next one (case 32); another target, another principal, an ALLOW and an old refusal do not move it. The windows count
// back from the receipt's time. The tests that append run in CI (the local database has no pgsodium); the lock test appends nothing.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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
	under := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", "4b1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_UNDER1", h1, sig("3")), target, w.clk.Now())
	if err := receive(under); err != nil {
		t.Fatalf("one denial of two: %v", err)
	}
	w.decide("ten_aa", under, "DECISION_MADE", "ALLOW") // decided, so it is not counted as a refusal it may become (A1675)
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

// A1675 (case 32 under a burst): the denial throttle is hard. k agents of one principal send a new proposal for one target at once, with one refusal already recorded
// on it and a limit of two. Exactly one is received: an undecided proposal counts as a possible refusal, under the lock of the tenant, the principal and the target, so
// the principal's refusals on the target can never pass the limit, however its agents race. The others are throttled and append nothing.
func TestKParallelAgentsOfOnePrincipalCannotPassTheDenialThrottle(t *testing.T) {
	const limit = 2
	const k = limit + 3
	w := withLimits(newDBWorld(t), Limits{AgentRequests: 1000, AgentWindow: time.Hour, TargetDenials: limit, DenialWindow: time.Hour, SecurityEvents: 1000, SecurityWindow: time.Hour})
	ctx := context.Background()
	const target = "work.item:IT-9"
	sig := func(i int) string { return "sha256:" + repeat(string("bcdef789"[i])) } // hex, as a real signature hash
	first := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH09", "0c1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_DENYK0", h1, sig(6)), target, w.clk.Now())
	if _, err := w.j.Receive(ctx, first); err != nil {
		t.Fatal(err)
	}
	w.decide("ten_aa", first, "DECISION_MADE", "REJECT")
	rs := make([]Received, k)
	for i := range rs {
		rs[i] = onTarget(received("ten_aa", "usr_SYNTH01", fmt.Sprintf("agt_SYNTHK%d", i), fmt.Sprintf("%db1c2d3e-4f50-4617-8899-aabbccddeef0", i), fmt.Sprintf("prp_RACEK%d", i), h1, sig(i)), target, w.clk.Now())
	}
	errs := make([]error, k)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < k; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = w.j.Receive(ctx, rs[i])
		}()
	}
	close(start)
	wg.Wait()
	var admitted []Received
	for i, err := range errs {
		switch {
		case err == nil:
			admitted = append(admitted, rs[i])
		case !errors.Is(err, ErrThrottled):
			t.Fatalf("agent %d: %v; want a receipt or ErrThrottled", i, err)
		}
	}
	if len(admitted) != limit-1 {
		t.Fatalf("%d of %d racing agents were received on a target with one refusal of a limit of %d; want %d", len(admitted), k, limit, limit-1)
	}
	if n := w.events("ten_aa", "PROPOSAL_RECEIVED"); n != limit {
		t.Fatalf("%d proposals received; a throttled proposal was appended", n)
	}
	for _, r := range admitted {
		w.decide("ten_aa", r, "DECISION_MADE", "REJECT")
	}
	next := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH09", "0d1c2d3e-4f50-4617-8899-aabbccddeeff", "prp_AFTERK", h1, sig(7)), target, w.clk.Now())
	if _, err := w.j.Receive(ctx, next); !errors.Is(err, ErrThrottled) {
		t.Fatalf("after the limit's refusals: %v; want ErrThrottled", err)
	}
}

// A1675: the denial throttle is counted under the lock of the tenant, the principal and the target. While another receipt holds it, the count waits and, past the
// deadline, refuses; a holder of another target's or another principal's lock does not hold it up. Nothing is appended, so this runs without pgsodium too.
func TestTheDenialThrottleIsCountedUnderTheLockOfThePrincipalAndTheTarget(t *testing.T) {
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
	holder := begin() // one transaction holds every lock of the test, so the pool is never exhausted
	hold := func(r Received) {
		if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, throttleLockName(r)); err != nil {
			t.Fatal(err)
		}
	}
	r := onTarget(received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1), "work.item:IT-7", dbT0)
	hold(onTarget(r, "work.item:IT-8", dbT0))
	other := r
	other.Actor, other.PrincipalID = "end_user:usr_SYNTH02", "usr_SYNTH02"
	hold(other)
	free, cancelFree := context.WithTimeout(ctx, 5*time.Second)
	defer cancelFree()
	counter := begin()
	if err := w.j.underDenialThrottle(free, counter, w.j.Read["ten_aa"], r); err != nil {
		t.Fatalf("a holder of another target's or another principal's lock held the count up: %v", err)
	}
	_ = counter.Rollback(ctx) // gives its lock back
	hold(r)
	another := r
	another.Payload.AgentId = "agt_SYNTH02" // another agent of the same principal waits too
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := w.j.underDenialThrottle(short, begin(), w.j.Read["ten_aa"], another); err == nil {
		t.Fatal("the denial throttle was counted beside a holder of the principal's lock on the target")
	}
}

// A1725 on a real PostgreSQL (case 33; A1510; A1683; INV-30): the agent's rate counts what its requests appended in the window, read from the Record alone: its
// receipts and repeats, each request of it refused after its signature verified (a correlation holding a signed SECURITY_EVENT, once however many it holds), and
// the gate's refusal of a body that failed the contract on the agent route (a gate refusal of the principal on a correlation with no receipt and no Mode 1
// input). It does not count a refusal of the unsigned class (a stolen token alone cannot use up the rate), another agent's signed refusal, the gate's refusal of
// a received proposal (the receipt already counts), a Mode 1 refusal, another principal's or another agent's. At the limit AgentRate and Receive both refuse,
// and nothing is appended; past the window nothing counts. CI only: the setup appends.
func TestA1725TheAgentsRateCountsEveryRequestThatReachedSettle(t *testing.T) {
	w := withLimits(newDBWorld(t), Limits{AgentRequests: 5, AgentWindow: time.Hour, TargetDenials: 1000, DenialWindow: time.Hour, SecurityEvents: 1000, SecurityWindow: time.Hour})
	ctx := context.Background()
	stored := chain.StoredKind("end_user") + ":usr_SYNTH01" // the principal as the gate's refusal stores it
	rate := func() error { return w.j.AgentRate(ctx, "ten_aa", "agt_SYNTH01", stored, w.clk.Now()) }
	sec := func(agent, kind, corr string) {
		if err := w.j.Security(ctx, SecurityEvent{TenantID: "ten_aa", CorrelationID: corr, PrincipalKind: "end_user", PrincipalID: "usr_SYNTH01", AgentID: agent,
			Kind: kind, Code: "SESSION_INVALID", At: w.clk.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	// Not counted: unsigned refusals, another agent's signed refusal, another principal's body refusal, another agent's receipt, a Mode 1 refusal.
	sec("agt_SYNTH01", "SIGNATURE_INVALID", "corr_UNSIG1")
	sec("agt_SYNTH01", "CREDENTIAL_REVOKED", "corr_UNSIG2")
	sec("agt_SYNTH02", "DELEGATION_INVALID", "corr_AGENT2")
	w.decide("ten_aa", received("ten_aa", "usr_SYNTH02", "agt_SYNTH01", rq1, "prp_OTHERP", h1, s1), "INTENT_REJECTED_AT_GATE", "")
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH02", rq1, "prp_AGENT2", h1, s2)); err != nil {
		t.Fatal(err)
	}
	mode1 := received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_MODE11", h1, s1)
	w.mode1Input("ten_aa", mode1.CorrelationID)
	w.decide("ten_aa", mode1, "INTENT_REJECTED_AT_GATE", "")
	if err := rate(); err != nil {
		t.Fatalf("nothing of the agent's counted yet: %v", err)
	}
	// Counted: a receipt (its gate refusal adds nothing), its repeat, a body that failed the contract, one correlation with two signed refusals.
	mine := received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_MINE01", h1, s3)
	if _, err := w.j.Receive(ctx, mine); err != nil {
		t.Fatal(err)
	}
	w.decide("ten_aa", mine, "INTENT_REJECTED_AT_GATE", "")
	if got, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_MINE02", h1, "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")); err != nil || !got.Deduplicated {
		t.Fatalf("the repeat: %+v %v", got, err)
	}
	w.decide("ten_aa", received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_SHAPE1", h1, s1), "INTENT_REJECTED_AT_GATE", "")
	sec("agt_SYNTH01", "DELEGATION_INVALID", "corr_SIGND1")
	sec("agt_SYNTH01", "PROPOSAL_REPLAYED", "corr_SIGND1")
	if err := rate(); err != nil {
		t.Fatalf("four of five (a receipt, its repeat, a bad body, one signed correlation): %v", err)
	}
	w.decide("ten_aa", received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_SHAPE2", h1, s1), "INTENT_REJECTED_AT_GATE", "")
	if err := rate(); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("five of five: %v; want ErrRateLimited (A1725)", err)
	}
	received0 := w.events("ten_aa", "PROPOSAL_RECEIVED")
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_OVER01", h2, "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd")); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("a receipt at the limit: %v; want ErrRateLimited", err)
	}
	if w.events("ten_aa", "PROPOSAL_RECEIVED") != received0 {
		t.Fatal("a receipt at the limit was appended")
	}
	// Past the window nothing counts, the refusals included, even at a rate of one.
	one := withLimits(w, Limits{AgentRequests: 1, AgentWindow: time.Hour, TargetDenials: 1000, DenialWindow: time.Hour, SecurityEvents: 1000, SecurityWindow: time.Hour})
	if err := one.j.AgentRate(ctx, "ten_aa", "agt_SYNTH01", stored, w.at(time.Hour+time.Second)); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

// mode1Input appends a Mode 1 request's INPUT_RECEIVED on the correlation, as the orchestrator's login writes it (SYNTHETIC, no payload).
func (w dbWorld) mode1Input(tenant, correlationID string) {
	w.t.Helper()
	pool, ok := w.logins[tenant+"/core-workflows"]
	if !ok {
		pool = testpg.EmitterLogin(w.t, w.admin, w.dsn, tenant, "core-workflows")
		w.logins[tenant+"/core-workflows"] = pool
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := w.j.Appender.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: correlationID, WrittenBy: "core-workflows", Actor: "core-workflows",
		EventType: "INPUT_RECEIVED", ObjectRef: "obj_INPUT_RECEIVED"}); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		w.t.Fatal(err)
	}
}
