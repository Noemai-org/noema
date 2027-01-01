// Package consoleseed plants one SYNTHETIC set of actions, decisions, receipts, approvals, exposure and handoffs in a test database, small enough to count by hand, for the tests of the console's dashboard
// and analytics (UI-08 CONSOLE-5): open, unknown, expired, answered-without-an-action, SHADOW, two currencies and another tenant's actions are all in it. Tests only (like sigfixture and recordsig); no
// production code imports it, and every value is SYNTHETIC (AGENT-25).
package consoleseed

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The tenants of the set and the instants the tests ask about.
const (
	TenantA = "ten_aa"
	TenantB = "ten_bb"
)

var (
	AsOf = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	From = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	To   = time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
)

// Shift moves every instant of the set by the same duration. It is zero for the database tests, whose figures are counted by hand on the dates written here; the browser harness sets it before it plants
// the set, so that the set's "now" is the real now and a waiting approval is still waiting when a spec reads the page.
var Shift time.Duration

// Pools lets a harness that has made some of the logins already give them (testpg makes one login for each group, tenant and emitter in a database): it is asked for the group, the tenant and the emitter
// and answers a pool, or nil to have the set make its own.
var Pools func(group, tenant, emitter string) *pgxpool.Pool

func login(t testing.TB, admin *pgxpool.Pool, dsn, group, tenant, emitter string) *pgxpool.Pool {
	t.Helper()
	if Pools != nil {
		if p := Pools(group, tenant, emitter); p != nil {
			return p
		}
	}
	if emitter != "" {
		return testpg.EmitterLogin(t, admin, dsn, tenant, emitter)
	}
	return testpg.TenantLogin(t, admin, dsn, group, tenant)
}

// seedClock is the clock of the seeding, SYNTHETIC: it stands where the Record's events are appended in the time order of the set, and moves only when the seeding moves it. It is a clock of this test-support
// package alone (only tests import the package); the simulated clock of platform/clock is not built in non-test code (TestTEN05TheSimulatedClockIsBuiltOnlyInTestFiles), and this is not that clock: nothing
// here waits, fires or is injected into a production path.
type seedClock struct{ now time.Time }

var _ clock.Clock = (*seedClock)(nil)

func (c *seedClock) Now() time.Time { return c.now }

func (c *seedClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

// After answers at once with the instant d later: the seeding never waits.
func (c *seedClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- c.now.Add(d)
	return ch
}

// NoControlFacts leaves out the pack binding and the mode settings of the control plane. The browser specs share one database with the capabilities specs, which own those facts: a pack bound here changes
// what a capability is held down by and breaks them. The database tests leave it false.
var NoControlFacts bool

// Label names the world whose signing keys the set's Record events are signed with (recordsig): a harness that already registered the keys under its own label gives it here.
var Label = "dash"

// Instant is a time of December 2026, moved by Shift.
func Instant(day, h, m int) time.Time {
	return time.Date(2026, 12, day, h, m, 0, 0, time.UTC).Add(Shift)
}

// At is a time of December 2026 in the form the seed's SQL takes.
func At(day, h, m int) string { return Instant(day, h, m).Format("2006-01-02 15:04:05+00") }

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

type dashAction struct {
	n                              int
	tenant, state                  string
	requested, updated             string
	channel                        string
	pack                           string
	outcome                        string // the decision outcome, "" for none
	reasons                        string // a JSON array
	issued                         string
	capability                     string // grant binding, "" for none
	mode                           string
	receipt, verdict, verdictAt    string // "" for none
	approval                       string // "", ACCEPT, DECLINE, OPEN, EXPIRED
	askedAt, answeredAt, expiresAt string
	planCaps, sla                  string
	exposureUnit                   string
	exposure                       int64
	released                       bool
}

// Seed plants the set through the administrator of a migrated database (dsn is the database's address, for the logins the Record is appended through).
func Seed(t *testing.T, admin *pgxpool.Pool, dsn string) {
	t.Helper()
	conn, err := admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(context.Background(), q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	run(`SET session_replication_role = replica`)
	run(`ALTER TABLE execution_receipt DISABLE TRIGGER execution_receipt_verify`)             // a receipt is signed and bound to the recorded spend of its grant; the rows here are SYNTHETIC and the test database is its own
	defer run(`ALTER TABLE execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`) // the synthetic rows need none of the chain, hash, signature or foreign-key machinery: only the columns the functions read
	actions := []dashAction{
		{n: 1, tenant: TenantA, state: "COMPLETED", requested: At(26, 8, 0), updated: At(26, 8, 30), channel: "text", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: At(26, 8, 5), capability: "tst.item.one", mode: "GOVERNED",
			receipt: "rcp_1", verdict: "ACHIEVED", verdictAt: At(26, 8, 20), exposureUnit: "USD", exposure: 1000},
		{n: 2, tenant: TenantA, state: "COMPLETED", requested: At(26, 7, 0), updated: At(26, 7, 40), channel: "proposal", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: At(26, 7, 25), capability: "tst.item.two", mode: "ASSISTED",
			receipt: "rcp_2", verdict: "ACHIEVED", verdictAt: At(26, 7, 35), approval: "ACCEPT", askedAt: At(26, 7, 10), answeredAt: At(26, 7, 20), expiresAt: At(26, 19, 0), exposureUnit: "EUR", exposure: 700},
		{n: 3, tenant: TenantA, state: "REJECTED", requested: At(26, 6, 0), updated: At(26, 6, 5), channel: "text", pack: "1.0.0", outcome: "REJECT", reasons: `["tst.reason.not_theirs","STALE_EVIDENCE"]`},
		{n: 4, tenant: TenantA, state: "ESCALATED", requested: At(26, 5, 0), updated: At(26, 5, 30), channel: "text", pack: "1.0.0", outcome: "ESCALATE", reasons: `["tst.reason.needs_person"]`, planCaps: `["tst.item.one"]`, sla: "BREACHED"},
		{n: 5, tenant: TenantA, state: "AWAITING_CONFIRMATION", requested: At(26, 8, 50), updated: At(26, 8, 55), channel: "text", pack: "1.0.0", outcome: "CONFIRM", reasons: `[]`, approval: "OPEN", askedAt: At(26, 8, 52), expiresAt: At(26, 12, 0), capability: ""},
		{n: 6, tenant: TenantA, state: "AWAITING_EXTERNAL_OUTCOME", requested: At(26, 8, 10), updated: At(26, 8, 45), channel: "text", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: At(26, 8, 12), capability: "tst.item.one", mode: "GOVERNED",
			receipt: "rcp_3", verdict: "UNKNOWN", verdictAt: At(26, 8, 40)},
		{n: 7, tenant: TenantA, state: "COMPLETED", requested: At(25, 22, 0), updated: At(25, 22, 10), channel: "text", pack: "1.0.0"},
		{n: 8, tenant: TenantA, state: "EXPIRED", requested: At(26, 2, 0), updated: At(26, 3, 0), channel: "text", pack: "1.0.0", outcome: "CONFIRM", reasons: `[]`, approval: "EXPIRED", askedAt: At(26, 2, 5), expiresAt: At(26, 3, 0)},
		{n: 9, tenant: TenantA, state: "COMPLETED", requested: At(25, 7, 0), updated: At(25, 7, 30), channel: "text", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: At(25, 7, 5), capability: "tst.item.one", mode: "GOVERNED",
			receipt: "rcp_4", verdict: "ACHIEVED", verdictAt: At(25, 7, 20), exposureUnit: "USD", exposure: 500, released: true},
		{n: 10, tenant: TenantB, state: "COMPLETED", requested: At(26, 8, 0), updated: At(26, 8, 30), channel: "text", pack: "9.9.9", outcome: "ALLOW", reasons: `[]`, issued: At(26, 8, 5), capability: "tst.item.one", mode: "GOVERNED",
			receipt: "rcp_9", verdict: "ACHIEVED", verdictAt: At(26, 8, 20), exposureUnit: "USD", exposure: 9999},
	}
	// the Record's events, appended with a real signature in time order (the seeding clock only moves forward): the INPUT_RECEIVED of each action, which is the time the action was requested, and the
	// ESCALATE decisions of three handoffs (one live and waiting, one SHADOW that only would have been made, one opened the day before)
	type ev struct {
		tenant, corr, typ, ref, by string
		at                         string
		payload                    map[string]any
		actionN                    int
	}
	var evs []ev
	for _, c := range actions {
		evs = append(evs, ev{tenant: c.tenant, corr: fmt.Sprintf("corr_c%d", c.n), typ: "INPUT_RECEIVED", ref: "obj_in", by: "core-workflows", at: c.requested, actionN: c.n})
	}
	for _, h := range []struct{ id, corr, at, mode string }{{"h1", "corr_c4", At(26, 8, 55), "GOVERNED"}, {"h2", "corr_c3", At(26, 8, 56), "SHADOW"}, {"h3", "corr_c9", At(25, 8, 0), "ASSISTED"}} {
		evs = append(evs, ev{tenant: TenantA, corr: h.corr, typ: "DECISION_MADE", ref: "dec_" + h.id, by: "core-trust", at: h.at,
			payload: map[string]any{"decision_id": "dec_" + h.id, "decision_outcome": "ESCALATE", "mode": h.mode, "reason_codes": []string{"tst.reason.needs_person"}}})
	}
	evs = append(evs, ev{tenant: TenantA, typ: "OPEN", ref: "hof_h3", by: "admin", at: At(25, 8, 30)}) // an operator opens the third half an hour after it was made
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].at < evs[j].at })
	events := map[int]string{}
	clk := &seedClock{now: Instant(1, 0, 0)}
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(7))), Signers: recordsig.For(t, admin, Label, nil, "core-workflows", "core-trust", "admin")} // #nosec G404 -- a SYNTHETIC test seed fixed on purpose so the seeded ids replay
	logins := map[string]*pgxpool.Pool{}
	for _, e := range evs {
		key := e.tenant + e.by
		if logins[key] == nil {
			if e.by == "core-trust" || e.by == "admin" {
				logins[key] = login(t, admin, dsn, "record_emitter", e.tenant, e.by)
			} else {
				logins[key] = login(t, admin, dsn, "orchestrator_rw", e.tenant, "")
			}
		}
		tm, err := time.Parse("2006-01-02 15:04:05+00", e.at)
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance(tm.Sub(clk.Now()))
		tx, err := logins[key].BeginTx(ctx(t), pgx.TxOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if e.typ == "OPEN" {
			if _, _, err := (&openstore.Store{Appender: app}).Open(ctx(t), tx, e.tenant, "operator:usr_opsone", e.ref); err != nil {
				_ = tx.Rollback(ctx(t))
				t.Fatal(err)
			}
			if err := tx.Commit(ctx(t)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		ce := chain.Event{TenantID: e.tenant, CorrelationID: e.corr, WrittenBy: e.by, Actor: e.by, EventType: e.typ, ObjectRef: e.ref}
		if e.payload != nil {
			ce.Payload = e.payload
			ce.SchemaVersion, _ = contracts.EventMinor(e.typ)
		}
		st, err := app.Append(ctx(t), tx, ce)
		if err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatal(err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		if e.actionN > 0 {
			events[e.actionN] = st.EventID
		}
	}
	for _, c := range actions {
		corr := fmt.Sprintf("corr_c%d", c.n)
		inv := fmt.Sprintf("inv_c%d", c.n)
		dec := fmt.Sprintf("dec_c%d", c.n)
		run(`INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, updated_at, principal_ref, principal_role, authn_ref)
			VALUES ($1,$2,$3,$4,$5,1,$6::timestamptz,'usr_01','ops','ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`, c.tenant, inv, events[c.n], corr, c.state, c.updated)
		run(`INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at)
			VALUES ($1,$2,1,'n','sha256:'||repeat('a',64),$3, jsonb_build_object('intent_id',$2::text,'tenant_id',$1::text,'correlation_id',$3::text,'version',1,'status','VALIDATED','intent_node','n','source',jsonb_build_object('channel',$4::text)), $5::timestamptz)`,
			c.tenant, "int_c"+fmt.Sprint(c.n), corr, c.channel, c.requested)
		if c.outcome != "" {
			created := c.requested
			if c.issued != "" {
				created = c.issued
			}
			run(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value, created_at)
				VALUES ($1,$2, `+testpg.BoundFieldsSQL+` || jsonb_build_object('decision_id',$1::text,'tenant_id',$2::text,'correlation_id',$3::text,'outcome',$4::text,'reason_codes',$5::jsonb,'pack_version',$6::text,'issued_at',COALESCE($7::text, '2026-12-26T00:00:00Z'),'sig',jsonb_build_object('key_id','k','value','v')), $4, 'sha256:'||repeat('0',64), '[]', 'k', 'v', $8::timestamptz)`,
				dec, c.tenant, corr, c.outcome, c.reasons, c.pack, nullIfEmpty(isoOf(c.issued)), created)
		}
		if c.planCaps != "" {
			run(`INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts, sla_phase, recorded_at) VALUES ($1,$2,$3::jsonb,'{}','{}',$4,$5::timestamptz)`, c.tenant, dec, c.planCaps, c.sla, c.requested)
		}
		if c.capability != "" {
			run(`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, status, policy_id, policy_version, expires_at, sig_key_id, sig_value, created_at) VALUES ($1,$2,$3,$4,'{}','SPENT','p','1',$5::timestamptz + interval '1 hour','k','v',$5::timestamptz)`,
				fmt.Sprintf("grt_c%d", c.n), c.tenant, dec, fmt.Sprintf("n_c%d", c.n), c.issued)
			run(`INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode, bound_at) VALUES ($1,$2,$3,'',1,$4,$5::timestamptz)`, c.tenant, fmt.Sprintf("grt_c%d", c.n), c.capability, c.mode, c.issued)
		}
		if c.receipt != "" {
			state := "ACKNOWLEDGED"
			if c.verdict == "UNKNOWN" {
				state = "OUTCOME_UNKNOWN"
			}
			run(`INSERT INTO execution_receipt (receipt_id, tenant_id, grant_id, attempt, idempotency_key, logical_action, execution_state, raw_status, dispatched_at, json, sig_key_id, sig_value, signed_jcs, created_at)
				VALUES ($1,$2,$3,1,$4,'TST_ACTION',$5,'OK',$6::timestamptz,'{}','k','v','\x00',$6::timestamptz)`, c.receipt, c.tenant, fmt.Sprintf("grt_c%d", c.n), "idk_v1_"+c.receipt, state, c.issued)
			run(`INSERT INTO outcome_verdict (verdict_id, tenant_id, correlation_id, receipt_id, verification_id, outcome_definition, verdict, reason, predicate_result, evidence_reads, verified_at, json, sig_key_id, sig_value)
				VALUES ($1,$2,$3,$4,$5,'od','`+c.verdict+`','synthetic',true,ARRAY['evr_x'],$6::timestamptz,'{}','k','v')`, "ver_c"+fmt.Sprint(c.n), c.tenant, corr, c.receipt, "vrf_c"+fmt.Sprint(c.n), c.verdictAt)
		}
		if c.approval != "" {
			run(`INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref, params_hash, evidence_set_hash,
				plan_hash, policy_version, binding_hash, requirement, requester_id, requested_at, expires_at)
				SELECT v.t, v.id, v.corr, 'int_' || v.id, 1, 'prn_1', 'sha256:i', v.cap, 'tgt_' || v.id, 'p', 'e', 'l', 'pol',
				  'sha256:' || encode(sha256(convert_to('{"capability_id":"' || v.cap || '","evidence_set_hash":"e","intent_hash":"sha256:i","params_hash":"p","plan_hash":"l","policy_version":"pol","principal_id":"prn_1","target_ref":"tgt_' || v.id || '"}', 'UTF8')), 'hex'),
				  'SELF', 'prn_1', v.asked::timestamptz, v.ex::timestamptz
				  FROM (VALUES ($1::text, $2::text, $3::text, COALESCE(NULLIF($4::text,''),'tst.item.two'), $5::text, $6::text)) v(t, id, corr, cap, asked, ex)`, c.tenant, fmt.Sprintf("cfr_c%d", c.n), corr, c.capability, c.askedAt, c.expiresAt)
			switch c.approval {
			case "ACCEPT", "DECLINE":
				run(`INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles, answered_at, recorded_at, packet_hash) VALUES ($1,$2,$3,$4,'prn_2',ARRAY['r'],$5::timestamptz,$5::timestamptz,'sha256:'||repeat('b',64))`,
					c.tenant, fmt.Sprintf("cfe_c%d", c.n), fmt.Sprintf("cfr_c%d", c.n), c.approval, c.answeredAt)
			case "EXPIRED":
				run(`INSERT INTO confirmation_expiry (tenant_id, confirmation_request_id, observed_at, recorded_at) VALUES ($1,$2,$3::timestamptz,$3::timestamptz)`, c.tenant, fmt.Sprintf("cfr_c%d", c.n), c.expiresAt)
			}
		}
		if c.exposureUnit != "" {
			run(`INSERT INTO exposure_entry (tenant_id, decision_id, currency, magnitude, recorded_at, unit) VALUES ($1,$2,$3,$4,$5::timestamptz,$3)`, c.tenant, dec, c.exposureUnit, c.exposure, c.issued)
			if c.released {
				run(`INSERT INTO exposure_release (tenant_id, decision_id, reason, released_at) VALUES ($1,$2,'WATCH_CLOSED',$3::timestamptz)`, c.tenant, dec, c.verdictAt)
			}
		}
	}
	// a decision of a non-currency unit is not money and is left out; an envelope per unit
	run(`INSERT INTO exposure_envelope (tenant_id, currency, limit_magnitude, provisioned_by, unit) VALUES ('ten_aa','USD',100000,'x','USD'),('ten_aa',NULL,50,'x','tst.unit.items')`)
	run(`INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, published_at) VALUES ('ten_aa','pol_1','2.0',policy_version_key('2.0'),'x',$1::timestamptz)`, At(25, 7, 0))
	if NoControlFacts {
		return
	}
	run(`INSERT INTO tenant_pack_set (tenant_id, pack_ref, manifest_sha256, bound_by, bound_at) VALUES ('ten_aa','tst@1','sha256:'||repeat('a',64),'x',$1::timestamptz)`, At(24, 9, 0))
	run(`INSERT INTO capability_mode_config (tenant_id, capability_id, segment, config_version, read_enabled, write_mode, changed_by, changed_at) VALUES ('ten_aa','tst.item.one','',1,true,'GOVERNED','operator:x',$1::timestamptz),('ten_bb','tst.item.one','',1,true,'GOVERNED','operator:x',$1::timestamptz)`, At(25, 14, 0))
}

func isoOf(s string) string {
	if s == "" {
		return ""
	}
	tm, err := time.Parse("2006-01-02 15:04:05+00", s)
	if err != nil {
		return ""
	}
	return tm.Format("2006-01-02T15:04:05Z")
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
