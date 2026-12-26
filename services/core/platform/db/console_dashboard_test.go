package db_test

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-12, INV-25, AGENT-21; A1901 items 1 and 2, A1903, A1904): what the dashboard and the analytics read through the console's read-only role: eight
// functions of the login's own tenant that give facts (a row per case, decision, receipt, approval, handoff, exposure and version change) and no document, no word and no clock. The seeded set below is
// SYNTHETIC and small enough to count by hand: open, unknown, expired, answered-without-an-action, two currencies and another tenant's cases are all in it.

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var (
	dAsOf = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	dFrom = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	dTo   = time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
)

func newDashWorld(t *testing.T) *consoleWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'Tenant A'), ('ten_bb', 'Tenant B')`); err != nil {
		t.Fatal(err)
	}
	return &consoleWorld{admin: admin, dsn: dsn, a: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_aa"), b: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_bb"),
		trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_aa")}
}

func at(day, h, m int) string {
	return time.Date(2026, 12, day, h, m, 0, 0, time.UTC).Format("2006-01-02 15:04:05+00")
}

// dashSeed holds one investigation and what hangs on it. Every column the functions read is set; every other NOT NULL column has a synthetic value.
type dashCase struct {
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

func (w *consoleWorld) seedDash(t *testing.T) {
	t.Helper()
	conn, err := w.admin.Acquire(ctx(t))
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
	cases := []dashCase{
		{n: 1, tenant: "ten_aa", state: "COMPLETED", requested: at(26, 8, 0), updated: at(26, 8, 30), channel: "text", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: at(26, 8, 5), capability: "tst.cap.one", mode: "GOVERNED",
			receipt: "rcp_1", verdict: "ACHIEVED", verdictAt: at(26, 8, 20), exposureUnit: "USD", exposure: 1000},
		{n: 2, tenant: "ten_aa", state: "COMPLETED", requested: at(26, 7, 0), updated: at(26, 7, 40), channel: "proposal", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: at(26, 7, 25), capability: "tst.cap.two", mode: "ASSISTED",
			receipt: "rcp_2", verdict: "ACHIEVED", verdictAt: at(26, 7, 35), approval: "ACCEPT", askedAt: at(26, 7, 10), answeredAt: at(26, 7, 20), expiresAt: at(26, 19, 0), exposureUnit: "EUR", exposure: 700},
		{n: 3, tenant: "ten_aa", state: "REJECTED", requested: at(26, 6, 0), updated: at(26, 6, 5), channel: "text", pack: "1.0.0", outcome: "REJECT", reasons: `["tst.reason.not_theirs","STALE_EVIDENCE"]`},
		{n: 4, tenant: "ten_aa", state: "ESCALATED", requested: at(26, 5, 0), updated: at(26, 5, 30), channel: "text", pack: "1.0.0", outcome: "ESCALATE", reasons: `["tst.reason.needs_person"]`, planCaps: `["tst.cap.one"]`, sla: "BREACHED"},
		{n: 5, tenant: "ten_aa", state: "AWAITING_CONFIRMATION", requested: at(26, 8, 50), updated: at(26, 8, 55), channel: "text", pack: "1.0.0", outcome: "CONFIRM", reasons: `[]`, approval: "OPEN", askedAt: at(26, 8, 52), expiresAt: at(26, 12, 0), capability: ""},
		{n: 6, tenant: "ten_aa", state: "AWAITING_EXTERNAL_OUTCOME", requested: at(26, 8, 10), updated: at(26, 8, 45), channel: "text", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: at(26, 8, 12), capability: "tst.cap.one", mode: "GOVERNED",
			receipt: "rcp_3", verdict: "UNKNOWN", verdictAt: at(26, 8, 40)},
		{n: 7, tenant: "ten_aa", state: "COMPLETED", requested: at(25, 22, 0), updated: at(25, 22, 10), channel: "text", pack: "1.0.0"},
		{n: 8, tenant: "ten_aa", state: "EXPIRED", requested: at(26, 2, 0), updated: at(26, 3, 0), channel: "text", pack: "1.0.0", outcome: "CONFIRM", reasons: `[]`, approval: "EXPIRED", askedAt: at(26, 2, 5), expiresAt: at(26, 3, 0)},
		{n: 9, tenant: "ten_aa", state: "COMPLETED", requested: at(25, 10, 0), updated: at(25, 10, 30), channel: "text", pack: "1.0.0", outcome: "ALLOW", reasons: `[]`, issued: at(25, 10, 5), capability: "tst.cap.one", mode: "GOVERNED",
			receipt: "rcp_4", verdict: "ACHIEVED", verdictAt: at(25, 10, 20), exposureUnit: "USD", exposure: 500, released: true},
		{n: 10, tenant: "ten_bb", state: "COMPLETED", requested: at(26, 8, 0), updated: at(26, 8, 30), channel: "text", pack: "9.9.9", outcome: "ALLOW", reasons: `[]`, issued: at(26, 8, 5), capability: "tst.cap.one", mode: "GOVERNED",
			receipt: "rcp_9", verdict: "ACHIEVED", verdictAt: at(26, 8, 20), exposureUnit: "USD", exposure: 9999},
	}
	// the Record's INPUT_RECEIVED of each case, appended with a real signature in time order (the Manual clock only moves forward): the time the case was requested
	events := map[int]string{}
	order := append([]dashCase(nil), cases...)
	sort.Slice(order, func(i, j int) bool { return order[i].requested < order[j].requested })
	clk := clock.NewManual(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(7))), Signers: recordsig.For(t, w.admin, "dash", nil, "core-workflows")}
	logins := map[string]*pgxpool.Pool{}
	for _, c := range order {
		if logins[c.tenant] == nil {
			logins[c.tenant] = testpg.TenantLogin(t, w.admin, w.dsn, "orchestrator_rw", c.tenant)
		}
		tm, err := time.Parse("2006-01-02 15:04:05+00", c.requested)
		if err != nil {
			t.Fatal(err)
		}
		clk.Advance(tm.Sub(clk.Now()))
		tx, err := logins[c.tenant].BeginTx(ctx(t), pgx.TxOptions{})
		if err != nil {
			t.Fatal(err)
		}
		st, err := app.Append(ctx(t), tx, chain.Event{TenantID: c.tenant, CorrelationID: fmt.Sprintf("corr_c%d", c.n), WrittenBy: "core-workflows", Actor: "core-workflows", EventType: "INPUT_RECEIVED", ObjectRef: "obj_in"})
		if err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatal(err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		events[c.n] = st.EventID
	}
	for _, c := range cases {
		corr := fmt.Sprintf("corr_c%d", c.n)
		inv := fmt.Sprintf("inv_c%d", c.n)
		dec := fmt.Sprintf("dec_c%d", c.n)
		run(`INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, updated_at, principal_ref, principal_role, authn_ref)
			VALUES ($1,$2,$3,$4,$5,1,$6::timestamptz,'usr_01','customer','ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`, c.tenant, inv, events[c.n], corr, c.state, c.updated)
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
				  FROM (VALUES ($1::text, $2::text, $3::text, COALESCE(NULLIF($4::text,''),'tst.cap.two'), $5::text, $6::text)) v(t, id, corr, cap, asked, ex)`, c.tenant, fmt.Sprintf("cfr_c%d", c.n), corr, c.capability, c.askedAt, c.expiresAt)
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
	run(`INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, published_at) VALUES ('ten_aa','pol_1','2.0',policy_version_key('2.0'),'x',$1::timestamptz)`, at(25, 10, 0))
	run(`INSERT INTO tenant_pack_set (tenant_id, pack_ref, manifest_sha256, bound_by, bound_at) VALUES ('ten_aa','tst@1','sha256:'||repeat('a',64),'x',$1::timestamptz)`, at(24, 9, 0))
	run(`INSERT INTO capability_mode_config (tenant_id, capability_id, segment, config_version, read_enabled, write_mode, changed_by, changed_at) VALUES ('ten_aa','tst.cap.one','',1,true,'GOVERNED','operator:x',$1::timestamptz),('ten_bb','tst.cap.one','',1,true,'GOVERNED','operator:x',$1::timestamptz)`, at(25, 14, 0))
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

func (w *consoleWorld) dashCall(t *testing.T, p *pgxpool.Pool, sql string, args ...any) [][]any {
	t.Helper()
	rows, err := p.Query(ctx(t), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return out
}

const casesSQL = `SELECT o_investigation_id, o_state, o_channel, o_capability, o_pack_version, o_mode, o_has_grant, o_receipts, o_all_achieved, o_latest_unknown, o_approval FROM console_cases_t($1, $2, $3) ORDER BY 1`

func TestTheCasesOfTheWindowAreTheLoginsOwnWithTheirFacts(t *testing.T) { // REQ-UI-003, REQ-AUD-003, INV-12, AGENT-21
	w := newDashWorld(t)
	w.seedDash(t)
	got := w.dashCall(t, w.a, casesSQL, dFrom, dTo, dAsOf)
	str := func(v any) string {
		switch x := v.(type) {
		case nil:
			return "-"
		case string:
			return x
		case bool:
			return fmt.Sprint(x)
		}
		return fmt.Sprint(v)
	}
	var have []string
	for _, r := range got {
		have = append(have, fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s", str(r[0]), str(r[1]), str(r[2]), str(r[3]), str(r[4]), str(r[5]), str(r[6]), str(r[7]), str(r[8]), str(r[9]), str(r[10])))
	}
	want := []string{
		"inv_c1|COMPLETED|text|tst.cap.one|1.0.0|GOVERNED|true|1|true|false|NONE",
		"inv_c2|COMPLETED|proposal|tst.cap.two|1.0.0|ASSISTED|true|1|true|false|ACCEPT",
		"inv_c3|REJECTED|text|-|1.0.0|-|false|0|-|-|NONE",
		"inv_c4|ESCALATED|text|tst.cap.one|1.0.0|-|false|0|-|-|NONE", // the capability is the single one its plan was made for
		"inv_c5|AWAITING_CONFIRMATION|text|tst.cap.two|1.0.0|-|false|0|-|-|WAITING",
		"inv_c6|AWAITING_EXTERNAL_OUTCOME|text|tst.cap.one|1.0.0|GOVERNED|true|1|false|true|NONE",
		"inv_c7|COMPLETED|text|-|-|-|false|0|-|-|NONE",
		"inv_c8|EXPIRED|text|tst.cap.two|1.0.0|-|false|0|-|-|EXPIRED",
		"inv_c9|COMPLETED|text|tst.cap.one|1.0.0|GOVERNED|true|1|true|false|NONE",
	}
	if len(have) != len(want) {
		t.Fatalf("A reads %d cases, want %d:\n%v", len(have), len(want), have)
	}
	for i := range want {
		if have[i] != want[i] {
			t.Errorf("row %d:\n have %s\n want %s", i, have[i], want[i])
		}
	}
	if b := w.dashCall(t, w.b, casesSQL, dFrom, dTo, dAsOf); len(b) != 1 || b[0][0] != "inv_c10" {
		t.Fatalf("B reads %v: another tenant's case leaked or B's is missing", b)
	}
	// the window is half open: the cases of 25 Dec only (c7 and c9) when the window ends at midnight, and none when it ends at the first instant of c9's request
	if n := len(w.dashCall(t, w.a, casesSQL, dFrom, time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), dAsOf)); n != 2 {
		t.Errorf("the 25th has %d cases, want 2", n)
	}
	if n := len(w.dashCall(t, w.a, casesSQL, dFrom, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), dAsOf)); n != 0 { // c9 was requested AT `to`: out
		t.Errorf("a window ending at c9's request has %d cases, want 0", n)
	}
	if n := len(w.dashCall(t, w.a, casesSQL, time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 25, 10, 1, 0, 0, time.UTC), dAsOf)); n != 1 { // and AT `from`: in
		t.Errorf("a window starting at c9's request has %d cases, want 1", n)
	}
}

func TestTheDecisionsReceiptsAndApprovalsOfTheWindow(t *testing.T) { // REQ-UI-003, AGENT-21
	w := newDashWorld(t)
	w.seedDash(t)
	dec := w.dashCall(t, w.a, `SELECT o_decision_id, o_outcome, array_to_string(o_reasons, ','), o_sla_phase, o_correlation_id FROM console_decisions_t($1, $2) ORDER BY 1`, dFrom, dTo)
	if len(dec) != 8 { // c1 to c6, c8 and c9 each made one decision
		t.Fatalf("A reads %d decisions, want 8: %v", len(dec), dec)
	}
	for _, d := range dec {
		if d[0] == "dec_c3" && (d[1] != "REJECT" || d[2] != "tst.reason.not_theirs,STALE_EVIDENCE") {
			t.Errorf("c3: %v", d)
		}
		if d[0] == "dec_c4" && (d[1] != "ESCALATE" || d[3] != "BREACHED" || d[4] != "corr_c4") {
			t.Errorf("c4: %v", d)
		}
	}
	rc := w.dashCall(t, w.a, `SELECT o_receipt_id, o_latest_verdict, o_capability, o_unknown_at IS NOT NULL FROM console_receipts_t($1, $2) ORDER BY 1`, dFrom, dTo)
	if len(rc) != 4 || rc[2][0] != "rcp_3" || rc[2][1] != "UNKNOWN" || rc[2][3] != true || rc[0][1] != "ACHIEVED" {
		t.Fatalf("A reads receipts %v", rc)
	}
	if n := len(w.dashCall(t, w.a, `SELECT 1 FROM console_receipts_t($1, $2)`, at(1, 0, 0), at(2, 0, 0))); n != 1 { // only the receipt whose outcome is unknown now is read outside the window
		t.Errorf("an unknown outcome is read whatever the window: %d rows", n)
	}
	ap := w.dashCall(t, w.a, `SELECT o_request_id, o_state, o_capability FROM console_approvals_t($1, $2, $3) ORDER BY 1`, dFrom, dTo, dAsOf)
	wantAp := map[string]string{"cfr_c2": "ACCEPT", "cfr_c5": "WAITING", "cfr_c8": "EXPIRED"}
	if len(ap) != 3 {
		t.Fatalf("A reads approvals %v", ap)
	}
	for _, r := range ap {
		if wantAp[r[0].(string)] != r[1] {
			t.Errorf("approval %v", r)
		}
	}
	if w.dashCall(t, w.b, `SELECT 1 FROM console_approvals_t($1, $2, $3)`, dFrom, dTo, dAsOf) != nil {
		t.Error("B reads A's approvals")
	}
}

func TestMoneyIsPerCurrencyAndOnlyCurrenciesAreMoney(t *testing.T) { // A1903: money is never added across currencies
	w := newDashWorld(t)
	w.seedDash(t)
	got := w.dashCall(t, w.a, `SELECT o_unit, sum(o_magnitude)::bigint, count(*) FILTER (WHERE o_achieved_at IS NOT NULL), count(*) FILTER (WHERE NOT o_released) FROM console_exposure_t($1, $2) GROUP BY o_unit ORDER BY 1`, dFrom, dTo)
	if len(got) != 2 || got[0][0] != "EUR" || got[0][1] != int64(700) || got[1][0] != "USD" || got[1][1] != int64(1500) {
		t.Fatalf("A reads exposure %v", got)
	}
	lim := w.dashCall(t, w.a, `SELECT o_unit, o_limit, o_other_units FROM console_exposure_limits_t()`)
	if len(lim) != 1 || lim[0][0] != "USD" || lim[0][1] != int64(100000) || lim[0][2] != int64(1) {
		t.Fatalf("A reads limits %v (the pack's own unit is not money and is counted apart)", lim)
	}
	if b := w.dashCall(t, w.b, `SELECT o_unit, o_limit, o_other_units FROM console_exposure_limits_t()`); len(b) != 1 || b[0][0] != nil || b[0][1] != nil || b[0][2] != int64(0) {
		t.Fatalf("B has no envelope: one row with no unit and no other units, got %v", b)
	}
	if b := w.dashCall(t, w.b, `SELECT o_magnitude FROM console_exposure_t($1, $2)`, dFrom, dTo); len(b) != 1 || b[0][0] != int64(9999) {
		t.Fatalf("B reads %v", b)
	}
}

func TestTheVersionChangesOfTheWindow(t *testing.T) {
	w := newDashWorld(t)
	w.seedDash(t)
	got := w.dashCall(t, w.a, `SELECT o_kind, o_capability, o_mode_word FROM console_versions_t($1, $2) ORDER BY o_at`, dFrom, dTo)
	if len(got) != 2 || got[0][0] != "POLICY" || got[1][0] != "MODE" || got[1][1] != "tst.cap.one" || got[1][2] != "GOVERNED" { // the pack was bound on the 24th, before the window
		t.Fatalf("A reads %v", got)
	}
}

func TestTheHandoffFactsAreReadThroughTheSameViewAsTheList(t *testing.T) {
	w := newDashWorld(t)
	if n := len(w.dashCall(t, w.a, `SELECT 1 FROM console_handoff_facts_t($1, $2)`, dFrom, dTo)); n != 0 {
		t.Fatalf("an empty tenant has %d handoffs", n)
	}
}

func TestTheDashboardFunctionsRefuseWhatIsNotAWindowAndWhatIsNotAConsoleLogin(t *testing.T) {
	w := newDashWorld(t)
	for name, sql := range map[string]string{
		"an empty window":  `SELECT * FROM console_decisions_t(now(), now())`,
		"a reversed one":   `SELECT * FROM console_decisions_t(now(), now() - interval '1 day')`,
		"an unbounded one": `SELECT * FROM console_decisions_t(now() - interval '2000 days', now())`,
		"a null one":       `SELECT * FROM console_receipts_t(NULL, now())`,
		"no instant":       `SELECT * FROM console_cases_t(now() - interval '1 day', now(), NULL)`,
	} {
		if _, err := w.a.Exec(ctx(t), sql); err == nil || sqlState(err) != "22023" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_decisions_t($1, $2)`, dFrom, dTo); err == nil || sqlState(err) != "42501" {
		t.Errorf("a trust login ran console_decisions_t: %v", err)
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_cases_t($1, $2, $3)`, dFrom, dTo, dAsOf); err == nil || sqlState(err) != "42501" {
		t.Errorf("a trust login ran console_cases_t: %v", err)
	}
}

func TestNoFunctionOfTheDashboardMovesWhatItReads(t *testing.T) { // INV-03, INV-25: the functions are read-only and not callable by anyone but the console
	w := newDashWorld(t)
	for _, fn := range []string{"console_cases_t(timestamptz,timestamptz,timestamptz)", "console_decisions_t(timestamptz,timestamptz)", "console_receipts_t(timestamptz,timestamptz)", "console_approvals_t(timestamptz,timestamptz,timestamptz)",
		"console_handoff_facts_t(timestamptz,timestamptz)", "console_exposure_t(timestamptz,timestamptz)", "console_exposure_limits_t()", "console_versions_t(timestamptz,timestamptz)"} {
		var pub, trust, console, vol bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', $1::regprocedure, 'EXECUTE'), has_function_privilege('trust_rw', $1::regprocedure, 'EXECUTE'), has_function_privilege('console_read', $1::regprocedure, 'EXECUTE'),
			(SELECT p.provolatile = 'v' FROM pg_proc p WHERE p.oid = $1::regprocedure)`, fn).Scan(&pub, &trust, &console, &vol); err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if pub || trust || !console || vol {
			t.Errorf("%s: PUBLIC=%v trust_rw=%v console_read=%v volatile=%v", fn, pub, trust, console, vol)
		}
	}
	for _, helper := range []string{"console_case_attrs(text)", "console_tenant_required()", "console_window_ok(timestamptz,timestamptz)"} {
		var console bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('console_read', $1::regprocedure, 'EXECUTE')`, helper).Scan(&console); err != nil {
			t.Fatalf("%s: %v", helper, err)
		}
		if console {
			t.Errorf("the console login can call the helper %s", helper)
		}
	}
}
