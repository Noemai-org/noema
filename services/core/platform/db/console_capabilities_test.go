package db_test

// UI-08 slice 2 (REQ-UI-003, REQ-SEC-004; INV-12, INV-25; A1901 item 3): what the capabilities screen reads through the console's read-only role: the versions of each setting, newest first, and what a change
// would do to work in flight (approvals waiting, grants unspent). Two more functions, executable by console_read only, each of the login's own tenant. No privilege on any table is added to the role.

import (
	"context"
	"testing"
)

type settingRow struct {
	Capability string
	Version    int64
	Write      string
	ChangedBy  string
}

func (w *consoleWorld) readSettings(t *testing.T, which string, per int) []settingRow {
	t.Helper()
	p := w.a
	if which == "B" {
		p = w.b
	}
	rows, err := p.Query(ctx(t), `SELECT o_capability, o_version, o_write_mode, o_changed_by FROM console_capability_settings_t($1)`, per)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []settingRow
	for rows.Next() {
		var r settingRow
		if err := rows.Scan(&r.Capability, &r.Version, &r.Write, &r.ChangedBy); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (w *consoleWorld) seedModes(t *testing.T) {
	t.Helper()
	for _, s := range []string{
		`('ten_a','tst.cap.example_write','',1,false,'OFF',NULL,NULL,'operator:alice',now() - interval '3 hour')`,
		`('ten_a','tst.cap.example_write','',2,true,'SHADOW',NULL,NULL,'operator:bob',now() - interval '2 hour')`,
		`('ten_a','tst.cap.example_write','',3,true,'ASSISTED',NULL,NULL,'operator:alice',now() - interval '1 hour')`,
		`('ten_a','tst.cap.other_write','',1,true,'SHADOW',NULL,NULL,'operator:alice',now())`,
		`('ten_b','tst.cap.example_write','',1,true,'GOVERNED',NULL,NULL,'operator:carol',now())`,
	} {
		if _, err := w.admin.Exec(ctx(t), `INSERT INTO capability_mode_config (tenant_id, capability_id, segment, config_version, read_enabled, write_mode, not_before, not_after, changed_by, changed_at) VALUES `+s); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheConsoleReadsTheVersionsOfItsOwnTenantNewestFirstAndBounded(t *testing.T) { // REQ-UI-003, INV-12
	w := newConsoleWorld(t)
	w.seedModes(t)
	got := w.readSettings(t, "A", 10)
	want := []settingRow{{"tst.cap.example_write", 3, "ASSISTED", "operator:alice"}, {"tst.cap.example_write", 2, "SHADOW", "operator:bob"}, {"tst.cap.example_write", 1, "OFF", "operator:alice"}, {"tst.cap.other_write", 1, "SHADOW", "operator:alice"}}
	if len(got) != len(want) {
		t.Fatalf("A reads %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if b := w.readSettings(t, "B", 10); len(b) != 1 || b[0].ChangedBy != "operator:carol" {
		t.Fatalf("B reads %+v: another tenant's versions leaked or B's are missing", b)
	}
	if two := w.readSettings(t, "A", 2); len(two) != 3 || two[0].Version != 3 || two[1].Version != 2 || two[2].Capability != "tst.cap.other_write" { // at most two newest versions of each capability
		t.Fatalf("a bound of two gives %+v", two)
	}
	for _, bad := range []int{0, -1, 100001} {
		if _, err := w.a.Exec(ctx(t), `SELECT * FROM console_capability_settings_t($1)`, bad); err == nil {
			t.Errorf("a bound of %d was accepted", bad)
		}
	}
}

func TestWhatAChangeWouldDoToWorkInFlightIsCountedForTheLoginsTenantOnly(t *testing.T) { // operator-role.md section 6
	w := newConsoleWorld(t)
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
	run(`SET session_replication_role = replica`) // the synthetic rows below need none of the chain, hash or foreign-key machinery: only the columns the function reads
	req := func(tenant, id, capability, expires string, supersedes *string) {
		run(`INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref, params_hash, evidence_set_hash,
			plan_hash, policy_version, binding_hash, requirement, requester_id, requested_at, expires_at, supersedes_request_id)
			SELECT v.t, v.id, 'cor_1', 'int_' || v.id, 1, 'prn_1', 'sha256:i', v.cap, 'tgt_' || v.id, 'p', 'e', 'l', 'pol',
			  'sha256:' || encode(sha256(convert_to('{"capability_id":"' || v.cap || '","evidence_set_hash":"e","intent_hash":"sha256:i","params_hash":"p","plan_hash":"l","policy_version":"pol","principal_id":"prn_1","target_ref":"tgt_' || v.id || '"}', 'UTF8')), 'hex'),
			  'SELF', 'prn_1', now() - interval '1 minute', now() + v.ex::interval, v.sup
			  FROM (VALUES ($1::text, $2::text, $3::text, $4::text, $5::text)) v(t, id, cap, ex, sup)`, tenant, id, capability, expires, supersedes)
	}
	cap := "tst.cap.example_write"
	req("ten_a", "cfr_W1", cap, "1 hour", nil)   // waiting
	req("ten_a", "cfr_W2", cap, "1 hour", nil)   // waiting
	req("ten_a", "cfr_X1", cap, "1 second", nil) // expires below
	req("ten_a", "cfr_O1", "tst.cap.other_write", "1 hour", nil)
	req("ten_a", "cfr_A1", cap, "1 hour", nil) // answered below
	sup := "cfr_W2"
	req("ten_a", "cfr_S2", cap, "1 hour", &sup) // supersedes W2: W2 no longer waits, S2 does
	req("ten_b", "cfr_B1", cap, "1 hour", nil)
	run(`INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles) VALUES ('ten_a','cfe_A1','cfr_A1','DECLINE','prn_2',ARRAY['r'])`)
	run(`UPDATE confirmation_request SET expires_at = now() - interval '1 second', requested_at = now() - interval '2 minute' WHERE confirmation_request_id = 'cfr_X1'`)
	grant := func(tenant, id, status, expires, capability string) {
		run(`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, status, policy_id, policy_version, expires_at, sig_key_id, sig_value) VALUES ($1,$2,'dec_1','n_'||$1,'{}',$3,'p','1', now() + $4::interval,'k','v')`, id, tenant, status, expires)
		run(`INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ($1,$2,$3,'',1,'ASSISTED')`, tenant, id, capability)
	}
	grant("ten_a", "grt_1", "ISSUED", "1 hour", cap)
	grant("ten_a", "grt_2", "ISSUED", "1 hour", cap)
	grant("ten_a", "grt_3", "SPENT", "1 hour", cap)
	grant("ten_a", "grt_4", "ISSUED", "-1 hour", cap)
	grant("ten_a", "grt_5", "ISSUED", "1 hour", "tst.cap.other_write")
	grant("ten_b", "grt_6", "ISSUED", "1 hour", cap)
	run(`SET session_replication_role = origin`)
	var approvals, grants int64
	if err := w.a.QueryRow(ctx(t), `SELECT o_approvals, o_grants FROM console_capability_pending_t($1)`, cap).Scan(&approvals, &grants); err != nil {
		t.Fatal(err)
	}
	if approvals != 2 || grants != 2 { // W1 and S2 wait; grt_1 and grt_2 are unspent and unexpired
		t.Fatalf("A: %d approvals waiting and %d grants unspent, want 2 and 2", approvals, grants)
	}
	if err := w.b.QueryRow(ctx(t), `SELECT o_approvals, o_grants FROM console_capability_pending_t($1)`, cap).Scan(&approvals, &grants); err != nil || approvals != 1 || grants != 1 {
		t.Fatalf("B: %d %d %v", approvals, grants, err)
	}
	if err := w.a.QueryRow(ctx(t), `SELECT o_approvals, o_grants FROM console_capability_pending_t('tst.cap.nothing_here')`).Scan(&approvals, &grants); err != nil || approvals != 0 || grants != 0 {
		t.Fatalf("a capability with no work: %d %d %v", approvals, grants, err)
	}
	if _, err := w.a.Exec(ctx(t), `SELECT * FROM console_capability_pending_t('NOT A CAPABILITY')`); err == nil {
		t.Fatal("a value that is not a capability ID was accepted")
	}
}

func TestOnlyAConsoleLoginMayCallTheCapabilityReads(t *testing.T) { // INV-25
	w := newConsoleWorld(t)
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_capability_settings_t(5)`); sqlState(err) != "42501" {
		t.Errorf("trust reads the console's settings: %v", err)
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_capability_pending_t('tst.cap.x_y')`); sqlState(err) != "42501" {
		t.Errorf("trust reads the console's pending work: %v", err)
	}
}
