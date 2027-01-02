package proposalgateway

// BEN-39 P7b on a real PostgreSQL (A1510 item 2; record-event.v6; REQ-AUD-001, REQ-SEC-003; INV-30; AGENT-13, AGENT-16; SYNTHETIC): a refusal after a valid agent
// session appends one SECURITY_EVENT, signed into the tenant's chain at its kind's version, with the agent as its object and P6's payload (the agent, the internal code and the signature's hash; A1518 + AGENTS §3b, BO2 merge decision; replaces P7b-3's {}). The agent's events
// are limited per agent from the Record alone (no counter table, no in-process count): at the configured count in the window the next is not appended, another
// agent and another tenant are counted apart, and the window counts back from the refusal's time. The count runs under a per-agent lock held to the commit. The
// tests that append run in CI (the local database has no pgsodium); the lock test appends nothing.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func refusal(tenant, agent, kind string, at time.Time) SecurityEvent {
	return SecurityEvent{TenantID: tenant, CorrelationID: "corr_SEC" + agent[4:], PrincipalKind: chain.KindEndUser, PrincipalID: "usr_SYNTH01", AgentID: agent, Kind: kind, At: at,
		SignatureSHA256: s1, Code: "SESSION_INVALID"}
}

func TestARefusalAfterTheSessionAppendsOneSecurityEventLimitedPerAgent(t *testing.T) {
	l := roomyLimits
	l.SecurityEvents, l.SecurityWindow = 2, 10*time.Minute
	w := withLimits(newDBWorld(t), l)
	ctx := context.Background()
	if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH01", "DELEGATION_INVALID", w.clk.Now())); err != nil {
		t.Fatal(err)
	}
	if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH01", "PRINCIPAL_OVERRIDE_ATTEMPT", w.clk.Now())); err != nil { // the signed class, as the first and third (A1683)
		t.Fatal(err)
	}
	if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH01", "PROPOSAL_REPLAYED", w.clk.Now())); !errors.Is(err, ErrSecurityEventsLimited) {
		t.Fatalf("the third event of a limit of two: %v; want ErrSecurityEventsLimited", err)
	}
	if n := w.events("ten_aa", "SECURITY_EVENT"); n != 2 {
		t.Fatalf("%d SECURITY_EVENTs; want 2: an event over the limit was appended", n)
	}
	// What the Record holds: the kind, its version, the principal as that version stores it, the agent as the object, P6's payload, and nothing else.
	// A1518 + AGENTS §3b, BO2 merge decision; replaces P7b-3's {}: the payload is the agent, the internal code and the signature's hash, exactly (jsonb text).
	rows, err := w.admin.Query(ctx, `SELECT schema_version, actor, object_ref, correlation_id, written_by, (body::jsonb)->>'kind', payload::text FROM record_event
		WHERE tenant_id = 'ten_aa' AND event_type = 'SECURITY_EVENT' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	type stored struct{ version, actor, object, corr, by, kind, payload string }
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (stored, error) {
		var s stored
		return s, r.Scan(&s.version, &s.actor, &s.object, &s.corr, &s.by, &s.kind, &s.payload)
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"agent_id": "agt_SYNTH01", "reason_code": "SESSION_INVALID", "signature_sha256": "` + s1 + `"}`
	want := []stored{
		{chain.SchemaVersionV6, chain.KindEndUser + ":usr_SYNTH01", "agt_SYNTH01", "corr_SECSYNTH01", "core-edge", "DELEGATION_INVALID", payload},
		{chain.SchemaVersion, chain.StoredKind(chain.KindEndUser) + ":usr_SYNTH01", "agt_SYNTH01", "corr_SECSYNTH01", "core-edge", "PRINCIPAL_OVERRIDE_ATTEMPT", payload},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("the Record holds %+v; want %+v", got, want)
	}
	vctx, vcancel := context.WithTimeout(ctx, 10*time.Second)
	defer vcancel()
	if _, err := chain.Verify(vctx, w.admin, "ten_aa"); err != nil {
		t.Fatalf("the chain with the SECURITY_EVENTs does not verify: %v", err)
	}
	// Another agent and another tenant's agent have their own limit; P6's receipts are not counted.
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH02", rq1, "prp_FIRST1", h1, s1)); err != nil {
		t.Fatal(err)
	}
	if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH02", "CREDENTIAL_REVOKED", w.clk.Now())); err != nil {
		t.Fatalf("another agent: %v", err)
	}
	if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH02", "CREDENTIAL_REVOKED", w.clk.Now())); err != nil {
		t.Fatalf("another agent's second: %v (a receipt was counted as an event)", err)
	}
	if err := w.j.Security(ctx, refusal("ten_bb", "agt_SYNTH01", "DELEGATION_INVALID", w.clk.Now())); err != nil {
		t.Fatalf("another tenant: %v", err)
	}
	// Past the window the agent's earlier events no longer count.
	if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH01", "PROPOSAL_REPLAYED", w.at(10*time.Minute+time.Second))); err != nil {
		t.Fatalf("after the window: %v", err)
	}
	if n := w.events("ten_aa", "SECURITY_EVENT"); n != 5 {
		t.Fatalf("%d SECURITY_EVENTs in the tenant; want 5", n)
	}
}

// The count runs under the agent's lock: while another refusal of the same agent holds it, the count waits and, past the deadline, fails; it never counts
// beside the holder. Another agent's count does not wait. Nothing is appended, so this runs without pgsodium too.
func TestTheSecurityEventCountIsUnderTheAgentsLock(t *testing.T) {
	l := roomyLimits
	l.SecurityEvents, l.SecurityWindow = 2, 10*time.Minute
	w := withLimits(newDBWorld(t), l)
	ctx := context.Background()
	begin := func() pgx.Tx {
		tx, err := w.j.Append["ten_aa"].Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(ctx) })
		return tx
	}
	holder := begin()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "agent-security|ten_aa|agt_SYNTH01"); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := w.j.underSecurityLimit(short, begin(), w.j.Read["ten_aa"], refusal("ten_aa", "agt_SYNTH01", "DELEGATION_INVALID", w.clk.Now())); err == nil {
		t.Fatal("the agent's events were counted beside a holder of the agent's lock")
	}
	other, cancelOther := context.WithTimeout(ctx, 5*time.Second)
	defer cancelOther()
	if err := w.j.underSecurityLimit(other, begin(), w.j.Read["ten_aa"], refusal("ten_aa", "agt_SYNTH02", "DELEGATION_INVALID", w.clk.Now())); err != nil {
		t.Fatalf("another agent waited on the first agent's lock: %v", err)
	}
}

// stolenTokenEvents are the SECURITY_EVENTs the real verify path gives an attacker who holds the agent's session token and not its signing key (A1683: "A stolen
// token cannot exhaust an agent's event budget"): no signature header, a signature under its own key with the agent's kid, a kid that is not the token's, and a
// revoked delegation with a signature that is not the agent's. Then the events the real agent's signed requests give: a body naming an identity and a capability
// outside the delegation. Each is taken from the gateway, not written by hand, and moved to the database world's tenant and time.
func stolenTokenEvents(t *testing.T, w dbWorld) (attacker, agent []SecurityEvent) {
	t.Helper()
	capture := func(mk func(g *world) Inbound) SecurityEvent {
		g := newWorld(t, true)
		if _, r := g.propose(mk(g)); r == nil || len(g.audit.got) != 1 {
			t.Fatalf("the request was not refused with one SECURITY_EVENT: %+v %+v", r, g.audit.got)
		}
		e := g.audit.got[0]
		e.TenantID, e.At = "ten_aa", w.clk.Now()
		return e
	}
	attacker = []SecurityEvent{
		// no signature: a proposal carries the RFC 9421 profile's (release 2)
		capture(func(g *world) Inbound {
			in := g.good()
			in.Header.Del(proposalsig.Header)
			in.Header.Del(proposalsig.SignatureHeader)
			in.Header.Del(proposalsig.SignatureInputHeader)
			return in
		}),
		capture(func(g *world) Inbound { return g.signed(g.other, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody)) }),
		capture(func(g *world) Inbound { return g.signed(g.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)) }),
		capture(func(g *world) Inbound {
			g.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return g.signed(g.other, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))
		}),
	}
	agent = []SecurityEvent{
		capture(func(g *world) Inbound {
			return g.signed(g.key, "agk_SYNTH01", http.MethodPost, tPath, withIdentity("principal_id", "usr_SYNTH09"))
		}),
		capture(func(g *world) Inbound {
			return g.signed(g.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1)))
		}),
	}
	return attacker, agent
}

// A1683 (P7b): an attacker with the stolen token sends more refused requests than the agent's configured limit; afterwards the real agent's signed refusals
// still append their SECURITY_EVENTs, up to the same limit. The attacker's events are limited too, apart. Runs in CI (it appends).
func TestAStolenTokenCannotExhaustTheAgentsSecurityEventBudget(t *testing.T) {
	l := roomyLimits
	l.SecurityEvents, l.SecurityWindow = 2, 10*time.Minute
	w := withLimits(newDBWorld(t), l)
	ctx := context.Background()
	attacker, agent := stolenTokenEvents(t, w)
	suppressed := 0
	for round := 0; round < 3; round++ { // 12 attempts against a limit of 2
		for _, e := range attacker {
			err := w.j.Security(ctx, e)
			switch {
			case errors.Is(err, ErrSecurityEventsLimited):
				suppressed++
			case err != nil:
				t.Fatal(err)
			}
		}
	}
	if suppressed != 3*len(attacker)-l.SecurityEvents {
		t.Fatalf("%d of the attacker's %d events suppressed; want all but %d", suppressed, 3*len(attacker), l.SecurityEvents)
	}
	for _, e := range agent {
		if err := w.j.Security(ctx, e); err != nil {
			t.Fatalf("the real agent's signed refusal %s after the attacker's flood: %v; want it appended", e.Kind, err)
		}
	}
	if err := w.j.Security(ctx, agent[0]); !errors.Is(err, ErrSecurityEventsLimited) {
		t.Fatalf("the agent's third signed event of a limit of two: %v; want ErrSecurityEventsLimited", err)
	}
	if n := w.events("ten_aa", "SECURITY_EVENT"); n != 2*l.SecurityEvents {
		t.Fatalf("%d SECURITY_EVENTs; want %d", n, 2*l.SecurityEvents)
	}
}

// The two classes are counted under two locks of the agent: a holder of one class's lock holds back a count of that class only (A1683).
func TestEachClassOfSecurityEventIsCountedUnderItsOwnLock(t *testing.T) {
	l := roomyLimits
	l.SecurityEvents, l.SecurityWindow = 2, 10*time.Minute
	w := withLimits(newDBWorld(t), l)
	ctx := context.Background()
	begin := func() pgx.Tx {
		tx, err := w.j.Append["ten_aa"].Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(ctx) })
		return tx
	}
	for _, tc := range []struct{ held, blocked, free string }{
		{"agent-security|ten_aa|agt_SYNTH01", "DELEGATION_INVALID", "SIGNATURE_INVALID"},
		{"tenant-security-unattributed|ten_aa", "CREDENTIAL_REVOKED", "PRINCIPAL_OVERRIDE_ATTEMPT"}, // A1778: the tenant's one unattributed budget
	} {
		holder := begin()
		if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, tc.held); err != nil {
			t.Fatal(err)
		}
		short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		if err := w.j.underSecurityLimit(short, begin(), w.j.Read["ten_aa"], refusal("ten_aa", "agt_SYNTH01", tc.blocked, w.clk.Now())); err == nil {
			t.Fatalf("%s was counted beside a holder of %s", tc.blocked, tc.held)
		}
		cancel()
		free, cancelFree := context.WithTimeout(ctx, 5*time.Second)
		other := begin()
		if err := w.j.underSecurityLimit(free, other, w.j.Read["ten_aa"], refusal("ten_aa", "agt_SYNTH01", tc.free, w.clk.Now())); err != nil {
			t.Fatalf("%s waited on %s: %v", tc.free, tc.held, err)
		}
		cancelFree()
		for _, tx := range []pgx.Tx{other, holder} { // both locks are free again for the next case
			if err := tx.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// BO2 merge decision 4 on the Record: SecurityLimited reads the agent's signed class only. Two signed events reach a limit of two; two unsigned events, the
// most a stolen token can cause (A1683), never do; another agent and a time past the window are below it. Runs in CI (it appends).
func TestTheSignedClassLimitIsReadFromTheRecord(t *testing.T) {
	l := roomyLimits
	l.SecurityEvents, l.SecurityWindow = 2, 10*time.Minute
	w := withLimits(newDBWorld(t), l)
	ctx := context.Background()
	over := func(agent string, at time.Time) bool {
		t.Helper()
		got, err := w.j.SecurityLimited(ctx, "ten_aa", agent, at)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, kind := range []string{"SIGNATURE_INVALID", "CREDENTIAL_REVOKED"} {
		if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH01", kind, w.clk.Now())); err != nil {
			t.Fatal(err)
		}
	}
	if over("agt_SYNTH01", w.clk.Now()) {
		t.Fatal("a full unsigned class reads as the signed class over its limit")
	}
	for _, kind := range []string{"DELEGATION_INVALID", "CROSS_SCOPE_ATTEMPT"} {
		if err := w.j.Security(ctx, refusal("ten_aa", "agt_SYNTH01", kind, w.clk.Now())); err != nil {
			t.Fatal(err)
		}
	}
	if !over("agt_SYNTH01", w.clk.Now()) {
		t.Fatal("two signed events of a limit of two: not over")
	}
	if over("agt_SYNTH02", w.clk.Now()) || over("agt_SYNTH01", w.at(10*time.Minute+time.Second)) {
		t.Fatal("another agent, or a time past the window, read as over the limit")
	}
}

// A1778 (A1734 and A1683 both kept, no new limit value): a flood of unsigned events naming two agents fills the tenant's one unattributed budget at the
// declared limit and no more; the real agents' signed events still append, each agent's up to the same declared limit and no more; an agent's
// PROPOSAL_IN_FLIGHT events count against that agent. No agent has more than the limit recorded against it. Runs in CI (it appends).
func TestA1778EventsAreCountedAgainstWhoTheyAreAttributedTo(t *testing.T) {
	l := roomyLimits
	l.SecurityEvents, l.SecurityWindow = 2, 10*time.Minute
	w := withLimits(newDBWorld(t), l)
	ctx := context.Background()
	appended := func(agent, kind string) bool {
		t.Helper()
		err := w.j.Security(ctx, refusal("ten_aa", agent, kind, w.clk.Now()))
		if err != nil && !errors.Is(err, ErrSecurityEventsLimited) {
			t.Fatal(err)
		}
		return err == nil
	}
	if !appended("agt_SYNTH01", kindSignatureInvalid) || !appended("agt_SYNTH02", kindCredentialRevoked) {
		t.Fatal("the first two unsigned events of a limit of two were not appended")
	}
	if appended("agt_SYNTH01", kindSignatureInvalid) || appended("agt_SYNTH03", kindSignatureInvalid) {
		t.Fatal("an unsigned event past the tenant's unattributed budget was appended")
	}
	for _, agent := range []string{"agt_SYNTH01", "agt_SYNTH02"} {
		if !appended(agent, kindDelegationInvalid) || !appended(agent, kindCrossScope) {
			t.Fatalf("%s's signed events after the forged flood were not appended", agent)
		}
		if appended(agent, kindPrincipalOverride) {
			t.Fatalf("%s's third signed event of a limit of two was appended", agent)
		}
	}
	if !appended("agt_SYNTH03", kindInFlight) || !appended("agt_SYNTH03", kindInFlight) || appended("agt_SYNTH03", kindDelegationInvalid) {
		t.Fatal("PROPOSAL_IN_FLIGHT's events are not counted against their agent")
	}
	if n := w.events("ten_aa", "SECURITY_EVENT"); n != 4*l.SecurityEvents {
		t.Fatalf("%d SECURITY_EVENTs; want %d (the unattributed budget and three agents', each at the limit)", n, 4*l.SecurityEvents)
	}
}
