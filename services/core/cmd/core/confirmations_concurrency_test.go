package main

// TRU-23 (REQ-TRU-017 (a), (c), REQ-TRU-009, REQ-AUD-001; INV-03, INV-12, INV-25; SYNTHETIC): the approval route over the REAL store, with real parallel callers and a real tenant login.
// Exactly one answer is recorded, the requester never wins, every other approver is a conflict, a same-approver duplicate is the stored result, and an approval whose continuation never ran
// leaves no decision and no grant. The Record is a counting sink (the store appends in its own transaction; the signed chain is tested in trust/recorder).

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

type countingEvents struct {
	mu       sync.Mutex
	received []trustpg2.ReceivedEvent
}

func (c *countingEvents) Received(_ context.Context, _ pgx.Tx, e trustpg2.ReceivedEvent) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.received = append(c.received, e)
	return nil
}
func (c *countingEvents) Expired(context.Context, pgx.Tx, trustpg2.ExpiredEvent) error { return nil }
func (c *countingEvents) Refused(context.Context, pgx.Tx, trustpg2.RefusedEvent) error { return nil }
func (c *countingEvents) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.received)
}

type dbRig struct {
	h         http.Handler
	iss       *edgetest.Issuer
	admin     *pgxpool.Pool
	events    *countingEvents
	mu        sync.Mutex
	continued int
}

func (r *dbRig) rows(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := r.admin.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (r *dbRig) continuations() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.continued
}

// newDBRig stores one MAKER_CHECKER (or the given requirement) request of requester prn_req with its packet, and mounts the route over the real store.
func newDBRig(t *testing.T, requirement string, src confirm.StandingSource, cont func(*dbRig)) *dbRig {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'T')`, confTenant); err != nil {
		t.Fatal(err)
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", confTenant)
	b := confirm.BindingInput{PrincipalID: confRequester, IntentHash: "sha256:i1", CapabilityID: "cap.change", TargetRef: "tgt_1", ParamsHash: "sha256:p1", EvidenceSetHash: "sha256:e1", PlanHash: "sha256:l1", PolicyVersion: "pol_v1"}
	h, err := confirm.BindingHash(b)
	if err != nil {
		t.Fatal(err)
	}
	keys := granttest.New(t, "concurrency")
	var expires time.Time
	if err := admin.QueryRow(ctx, `SELECT date_trunc('microseconds', now() + interval '1 hour')`).Scan(&expires); err != nil {
		t.Fatal(err)
	}
	if _, err := trust.Exec(ctx, `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
		target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at)
		VALUES ($1, $2, 'cor_1', 'int_C1', 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $3, $13)`,
		confTenant, confRequestID, b.PrincipalID, b.IntentHash, b.CapabilityID, b.TargetRef, b.ParamsHash, b.EvidenceSetHash, b.PlanHash, b.PolicyVersion, h, requirement, expires); err != nil {
		t.Fatalf("the request: %v", err)
	}
	// A1678: the request names a person's admitted intent (intent-object.v3, no kind), which the route reads for the requester's kind.
	if _, err := admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at) VALUES ($1, 'int_C1', 1, 'syn.change', 'sha256:80273f27f742ca9151cbfe0776dd1b01a2b642d839294d613876dad23345ef0a', 'corr_C1', $2::jsonb, now())`,
		confTenant, `{"schema_version":"3.0","intent_id":"int_C1","tenant_id":"`+confTenant+`","correlation_id":"corr_C1","version":1,"status":"VALIDATED","intent_node":"syn.change"}`); err != nil {
		t.Fatalf("the intent: %v", err)
	}
	if err := testpg.StorePacket(ctx, admin, trust, confTenant, confRequestID); err != nil {
		t.Fatal(err)
	}
	// The request's binding covers its packet (TRU-15): the writer knows the packet before the request, this rig only after it, so it sets the hash as the owner of the table.
	if err := admin.QueryRow(ctx, `SELECT packet_hash FROM approval_packet WHERE tenant_id = $1 AND confirmation_request_id = $2`, confTenant, confRequestID).Scan(&b.PacketHash); err != nil {
		t.Fatal(err)
	}
	if h, err = confirm.BindingHash(b); err != nil {
		t.Fatal(err)
	}
	// A2276: the request is signed over its final binding (the packet hash is known only now), the way the writer signs it, and the row is completed as the owner of the table.
	sig, kid := requestSignature(t, keys, confTenant, confRequestID, b.PrincipalID, b.PrincipalID, "int_C1", h, b.PacketHash, b.CapabilityID, requirement, expires)
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`ALTER TABLE confirmation_request DISABLE TRIGGER USER`, nil},
		{`UPDATE confirmation_request SET approval_packet_hash = $1, binding_hash = $2, signature = $3, sig_key_id = $4`, []any{b.PacketHash, h, sig, kid}},
		{`ALTER TABLE confirmation_request ENABLE TRIGGER USER`, nil},
	} {
		if _, err := admin.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	r := &dbRig{iss: edgetest.NewIssuer(t), admin: admin, events: &countingEvents{}}
	clk := clock.NewManual(apiEpoch)
	stores := confirmationStores{confTenant: trustpg2.Requests{Pool: trust, IDs: ids.New(clk, nil), Events: r.events, Verifier: keys.V}}
	requests, gate := dbEvidenceGate(kindStores{confirmationStores: stores, Timeout: 10 * time.Second}, admin) // A1678: as compose_confirmations.go wires it
	e := sessionEnv(t, r.iss)
	e[edge.EnvTenants] = confTenant
	cfg := confirmationRouteConfig{Standing: inForce{}, Requests: requests, Answers: stores, Clock: clk, Timeout: 10 * time.Second, Evidence: gate, Logger: slog.New(slog.DiscardHandler),
		Continue: func(_, _ string) {
			r.mu.Lock()
			r.continued++
			r.mu.Unlock()
			if cont != nil {
				cont(r)
			}
		}}
	if src != nil {
		cfg.Standing = src
	}
	handler, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{confirmationRoute(cfg)})
	if err != nil || handler == nil {
		t.Fatalf("edge: %v, %v", handler, err)
	}
	r.h = handler
	return r
}

func (r *dbRig) post(sub, response string) int {
	return confPost(r.h, confToken(r.iss, session.RoleApprover, sub), confPath, confAnswer(confRequestID, response)).Code
}

// (a) and (c): the requester and five other approvers answer at once, one approver twice. One answer, one CONFIRMATION_RECEIVED, the requester is refused, the winner's duplicate is the stored
// result, every other approver is a conflict. No decision, grant, resolution or spend exists: an approval alone is not permission to dispatch.
func TestParallelAnswersAtTheRouteRecordOneAndNeverTheRequesters(t *testing.T) {
	r := newDBRig(t, "MAKER_CHECKER", nil, nil)
	callers := []string{confRequester, "prn_a1", "prn_a2", "prn_a3", "prn_a4", "prn_a5", "prn_a1", "prn_a2", confRequester, "prn_a3"}
	codes := make([]int, len(callers))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = r.post(callers[i], "ACCEPT")
		}()
	}
	close(start)
	wg.Wait()
	var winner string
	if err := r.admin.QueryRow(context.Background(), `SELECT approver_id FROM confirmation_answer`).Scan(&winner); err != nil || winner == confRequester {
		t.Fatalf("winner %q (%v): the requester must never win", winner, err)
	}
	for i, c := range callers {
		want := http.StatusConflict
		switch {
		case c == confRequester:
			want = http.StatusForbidden
		case c == winner:
			want = http.StatusAccepted
		}
		if codes[i] != want {
			t.Errorf("caller %d (%s): %d, want %d (winner %s)", i, c, codes[i], want, winner)
		}
	}
	if n := r.rows(t, "confirmation_answer"); n != 1 || r.events.count() != 1 {
		t.Fatalf("%d answers, %d CONFIRMATION_RECEIVED events, want 1 and 1", n, r.events.count())
	}
	for _, table := range []string{"decision_record", "decision_grant", "confirmation_resolution", "confirmation_spend"} {
		if n := r.rows(t, table); n != 0 {
			t.Fatalf("%s holds %d rows: an approval alone is not permission to dispatch", table, n)
		}
	}
	// every 202 is an answer the Record holds and starts the continuation; the continuation is idempotent downstream (one confirmation_spend per confirmation, trust/recorder), so a duplicate
	// 202 can start it again but can never make a second grant
	accepted := 0
	for _, c := range codes {
		if c == http.StatusAccepted {
			accepted++
		}
	}
	if got := r.continuations(); got != accepted || accepted < 1 {
		t.Fatalf("%d continuations for %d accepted answers", got, accepted)
	}
}

// Crash between the approval and the grant: the approval is recorded and the process ends before the continuation does anything. After the restart nothing exists but the approval; the
// approver's retry is the same stored answer (202), records nothing more, and is what restarts the continuation.
func TestAnApprovalWhoseContinuationNeverRanLeavesNoGrantAndTheRetryContinues(t *testing.T) {
	r := newDBRig(t, "MAKER_CHECKER", nil, func(*dbRig) {}) // the continuation "crashes": it returns having done nothing
	if code := r.post("prn_a1", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("first approval: %d", code)
	}
	for _, table := range []string{"decision_record", "decision_grant", "confirmation_spend"} {
		if n := r.rows(t, table); n != 0 {
			t.Fatalf("%s holds %d rows after an approval whose continuation never ran", table, n)
		}
	}
	if code := r.post("prn_a1", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("the retry after the restart: %d", code)
	}
	if n := r.rows(t, "confirmation_answer"); n != 1 || r.events.count() != 1 || r.continuations() != 2 {
		t.Fatalf("%d answers, %d events, %d continuations; want 1, 1, 2 (the retry restarts the continuation and records nothing)", n, r.events.count(), r.continuations())
	}
}

// (b) over the real store: an approver revoked while the request waited is refused and nothing is recorded; a different, active approver then answers.
func TestARevokedApproverIsRefusedOverTheRealStoreAndAnotherApproverThenAnswers(t *testing.T) {
	src := activeFor("prn_a2")
	r := newDBRig(t, "MAKER_CHECKER", src, nil)
	if code := r.post("prn_a1", "ACCEPT"); code != http.StatusForbidden { // prn_a1 is unknown to the source: not shown in force
		t.Fatalf("an approver not shown in force: %d", code)
	}
	src.set("prn_a2", confirm.StandingRevoked)
	if code := r.post("prn_a2", "ACCEPT"); code != http.StatusForbidden {
		t.Fatalf("a revoked approver: %d", code)
	}
	if n := r.rows(t, "confirmation_answer"); n != 0 || r.events.count() != 0 || r.continuations() != 0 {
		t.Fatalf("%d answers, %d events, %d continuations after refusals", n, r.events.count(), r.continuations())
	}
	src.set("prn_a3", confirm.StandingActive)
	if code := r.post("prn_a3", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("an active approver after the refusals: %d", code)
	}
}

// (a) The requester of a ROLE request, who holds the role (a session of the approver role), is refused over the real store, and a DECLINE does not close the request for the others.
func TestTheRequesterOfARoleRequestCannotAnswerItOverTheRealStore(t *testing.T) {
	r := newDBRig(t, "ROLE:approver", nil, nil)
	for _, response := range []string{"ACCEPT", "DECLINE"} {
		if code := r.post(confRequester, response); code != http.StatusForbidden {
			t.Fatalf("%s by the requester: %d", response, code)
		}
	}
	if n := r.rows(t, "confirmation_answer"); n != 0 || r.events.count() != 0 {
		t.Fatalf("%d answers, %d events after the requester's refused answers", n, r.events.count())
	}
	if code := r.post("prn_a1", "ACCEPT"); code != http.StatusAccepted {
		t.Fatalf("another holder of the role: %d", code)
	}
}
