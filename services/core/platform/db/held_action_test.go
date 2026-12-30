package db_test

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-07, INV-11, INV-12; AGENT-16): the stored hold of an action, on a real PostgreSQL with every migration. A hold is written by Trust's own
// login, never edited, bound to its tenant by row security, sealed with a version the database makes, and given an expiry by its writer (no default). The console reads one through one function and
// holds no privilege on any table. The decision an operator takes on a hold is held to its Record event by a trigger (the decision store's own tests append the event). All data is SYNTHETIC (AGENT-25).

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const insertHold = `INSERT INTO held_action (tenant_id, hold_ref, investigation_id, correlation_id, decision_id, intent_hash, requested_by, execution_state, reason_code, hold_reason, advice, release_condition,
  action_text, target_masked, evidence, policy_version, override_disabled_reason, created_at, not_after)
  VALUES ($1, $2, $3, 'corr_held01', $4, 'sha256:' || repeat('ab', 32), 'usr_requester', $5, 'identity_unreachable', 'The identity source could not be reached.', $6, 'The identity source answers again.',
  'Change the delivery address', 'Account ending ****', '[{"label":"Source","value":"identity"}]'::jsonb, 'synth_policy@1.0', $7, '2026-12-30T10:00:00Z', $8)`

type heldWorld struct {
	admin           *pgxpool.Pool
	trustA, trustB  *pgxpool.Pool
	consoleA, conB  *pgxpool.Pool
	emitterA, emitB *pgxpool.Pool
}

func newHeldWorld(t *testing.T) *heldWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'Tenant A'), ('ten_b', 'Tenant B')`); err != nil {
		t.Fatal(err)
	}
	return &heldWorld{admin: admin,
		trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"), trustB: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b"),
		consoleA: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_a"), conB: testpg.TenantLogin(t, admin, dsn, "console_read", "ten_b"),
		emitterA: testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin"), emitB: testpg.EmitterLogin(t, admin, dsn, "ten_b", "admin")}
}

func (w *heldWorld) hold(t *testing.T, p *pgxpool.Pool, tenant, ref, inv, dec, state string, disabled any, notAfter string) error {
	t.Helper()
	var advice any
	if state == "SENT_RESULT_UNKNOWN" {
		advice = "DO_NOT_RESEND"
	}
	_, err := p.Exec(ctx(t), insertHold, tenant, ref, inv, dec, state, advice, disabled, notAfter)
	return err
}

// A hold has an expiry its writer gives and a clock time it was made at: a row with neither is refused (AGENT-16: no default for a limit).
func TestAHoldWithNoExpiryOrNoTimeIsRefused(t *testing.T) {
	w := newHeldWorld(t)
	if err := w.hold(t, w.trustA, "ten_a", "hld_one", "inv_one", "dec_one", "NOT_SENT", nil, "2026-12-31T10:00:00Z"); err != nil {
		t.Fatalf("a hold with an expiry is refused: %v", err)
	}
	for name, q := range map[string]string{
		"no expiry":    `INSERT INTO held_action (tenant_id, hold_ref, investigation_id, correlation_id, decision_id, intent_hash, requested_by, execution_state, reason_code, hold_reason, release_condition, action_text, evidence, policy_version, created_at) VALUES ('ten_a', 'hld_two', 'inv_two', 'corr_held01', 'dec_two', 'sha256:' || repeat('ab', 32), 'usr_r', 'NOT_SENT', 'x_y', 'w', 'r', 'a', '[]', 'p@1.0', now())`,
		"no time made": `INSERT INTO held_action (tenant_id, hold_ref, investigation_id, correlation_id, decision_id, intent_hash, requested_by, execution_state, reason_code, hold_reason, release_condition, action_text, evidence, policy_version, not_after) VALUES ('ten_a', 'hld_two', 'inv_two', 'corr_held01', 'dec_two', 'sha256:' || repeat('ab', 32), 'usr_r', 'NOT_SENT', 'x_y', 'w', 'r', 'a', '[]', 'p@1.0', now())`,
	} {
		if _, err := w.trustA.Exec(ctx(t), q); err == nil || !strings.Contains(err.Error(), "null value") {
			t.Errorf("%s: want a not-null refusal, got %v", name, err)
		}
	}
	if err := w.hold(t, w.trustA, "ten_a", "hld_two", "inv_two", "dec_two", "NOT_SENT", nil, "2026-12-30T10:00:00Z"); err == nil {
		t.Error("a hold that expires at the instant it was made is admitted")
	}
	if err := w.hold(t, w.trustA, "ten_a", "hld_two", "inv_two", "dec_two", "NOT_SENT", nil, "2026-12-30T09:00:00Z"); err == nil {
		t.Error("a hold that expires before it was made is admitted")
	}
}

// The version is the database's: a writer cannot choose it, and it names the content (a different expiry is a different version). It is letters only (no run of digits in the Record).
func TestTheVersionOfAHoldIsMadeByTheDatabaseFromItsContent(t *testing.T) {
	w := newHeldWorld(t)
	if err := w.hold(t, w.trustA, "ten_a", "hld_one", "inv_one", "dec_one", "NOT_SENT", nil, "2026-12-31T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := w.hold(t, w.trustA, "ten_a", "hld_two", "inv_two", "dec_two", "NOT_SENT", nil, "2026-12-31T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	var v1, v2 string
	if err := w.admin.QueryRow(ctx(t), `SELECT (SELECT version FROM held_action WHERE hold_ref = 'hld_one'), (SELECT version FROM held_action WHERE hold_ref = 'hld_two')`).Scan(&v1, &v2); err != nil {
		t.Fatal(err)
	}
	if v1 == v2 || len(v1) != 65 || strings.Trim(v1, "abcdefghijklmnopqrstuvwxyz") != "" {
		t.Errorf("versions %q and %q: want two different letters-only versions of 65 characters", v1, v2)
	}
	if _, err := w.trustA.Exec(ctx(t), `INSERT INTO held_action (tenant_id, hold_ref, investigation_id, correlation_id, decision_id, intent_hash, requested_by, execution_state, reason_code, hold_reason, release_condition, action_text, evidence, policy_version, created_at, not_after, version) VALUES ('ten_a', 'hld_three', 'inv_three', 'corr_held01', 'dec_three', 'sha256:' || repeat('ab', 32), 'usr_r', 'NOT_SENT', 'x_y', 'w', 'r', 'a', '[]', 'synth_policy@1.0', '2026-12-30T10:00:00Z', '2026-12-31T10:00:00Z', 'hchosenbywriteraaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')`); err != nil {
		t.Fatalf("the row is refused: %v", err)
	}
	var v3 string
	if err := w.admin.QueryRow(ctx(t), `SELECT version FROM held_action WHERE hold_ref = 'hld_three'`).Scan(&v3); err != nil || v3 == "hchosenbywriteraaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Errorf("a writer chose the version: %q (%v)", v3, err)
	}
}

// A hold whose result is unknown must say DO_NOT_RESEND (O1); and a hold is never edited, deleted or truncated by any role, the owner included (INV-11).
func TestAHoldIsInsertOnlyAndAnUnknownResultSaysDoNotResend(t *testing.T) {
	w := newHeldWorld(t)
	if err := w.hold(t, w.trustA, "ten_a", "hld_one", "inv_one", "dec_one", "SENT_RESULT_UNKNOWN", nil, "2026-12-31T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.trustA.Exec(ctx(t), strings.Replace(insertHold, "$6", "NULL", 1), "ten_a", "hld_two", "inv_two", "dec_two", "SENT_RESULT_UNKNOWN", nil, "2026-12-31T10:00:00Z"); err == nil {
		t.Error("an unknown result with no DO_NOT_RESEND advice is admitted")
	}
	for name, q := range map[string]string{"update": `UPDATE held_action SET hold_reason = 'x'`, "delete": `DELETE FROM held_action`, "truncate": `TRUNCATE held_action`} {
		for who, p := range map[string]*pgxpool.Pool{"trust": w.trustA, "owner": w.admin} {
			if _, err := p.Exec(ctx(t), q); err == nil {
				t.Errorf("%s by %s is admitted", name, who)
			}
		}
	}
}

// REQ-SEC-004, INV-12: another tenant's login neither writes nor reads a tenant's hold; the console of another tenant reads none of it.
func TestAHoldIsOfItsTenantAlone(t *testing.T) {
	w := newHeldWorld(t)
	if err := w.hold(t, w.trustA, "ten_a", "hld_one", "inv_one", "dec_one", "NOT_SENT", nil, "2026-12-31T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := w.hold(t, w.trustB, "ten_a", "hld_two", "inv_two", "dec_two", "NOT_SENT", nil, "2026-12-31T10:00:00Z"); err == nil {
		t.Error("tenant B's Trust login wrote a hold of tenant A")
	}
	var n int
	if err := w.trustB.QueryRow(ctx(t), `SELECT count(*) FROM held_action`).Scan(&n); err != nil || n != 0 {
		t.Errorf("tenant B's Trust login reads %d holds of tenant A (%v)", n, err)
	}
	for who, p := range map[string]*pgxpool.Pool{"console A": w.consoleA, "console B": w.conB} {
		rows, err := p.Query(ctx(t), `SELECT o_hold_ref, o_version, o_execution_state, o_action_text, o_hold_reason, o_override_disabled_reason, o_terminal FROM console_held_t('inv_one')`)
		if err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		got := 0
		for rows.Next() {
			got++
		}
		rows.Close()
		if (who == "console A") != (got == 1) {
			t.Errorf("%s reads %d holds of tenant A's action", who, got)
		}
	}
}

// The console holds no privilege on the tables and cannot call the decision's functions; a login that is no console login is refused by the function; a bad reference is refused.
func TestTheConsoleReadsAHoldOnlyThroughItsOneFunction(t *testing.T) {
	w := newHeldWorld(t)
	for _, q := range []string{`SELECT count(*) FROM held_action`, `SELECT count(*) FROM held_decision`, `SELECT * FROM held_decide_lock_t('inv_one')`, `SELECT held_decide_apply_t('evt_x', 'r', NULL)`,
		`INSERT INTO held_action (tenant_id) VALUES ('ten_a')`} {
		if _, err := w.consoleA.Exec(ctx(t), q); err == nil {
			t.Errorf("the console login ran %q", q)
		}
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_held_t('inv_one')`); err == nil {
		t.Error("a Trust login ran the console function")
	}
	if _, err := w.consoleA.Exec(ctx(t), `SELECT * FROM console_held_t('not a reference')`); err == nil {
		t.Error("a bad reference was read")
	}
	if _, err := w.emitterA.Exec(ctx(t), `SELECT * FROM console_held_t('inv_one')`); err == nil {
		t.Error("an admin emitter login ran the console function")
	}
}

// The decision's two functions are the admin emitter login's alone, and refuse any other (a Trust login, an approver's, the console's).
func TestOnlyTheAdminEmitterReachesTheDecisionFunctions(t *testing.T) {
	w := newHeldWorld(t)
	if err := w.hold(t, w.trustA, "ten_a", "hld_one", "inv_one", "dec_one", "NOT_SENT", nil, "2026-12-31T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	for who, p := range map[string]*pgxpool.Pool{"trust": w.trustA, "console": w.consoleA} {
		for _, q := range []string{`SELECT * FROM held_decide_lock_t('inv_one')`, `SELECT held_decide_apply_t('evt_x', 'because', NULL)`} {
			if _, err := p.Exec(ctx(t), q); err == nil {
				t.Errorf("%s ran %q", who, q)
			}
		}
	}
	var ref string
	if err := w.emitterA.QueryRow(ctx(t), `SELECT o_hold_ref FROM held_decide_lock_t('inv_one')`).Scan(&ref); err != nil || ref != "hld_one" {
		t.Errorf("the admin emitter of the tenant reads %q (%v)", ref, err)
	}
	if err := w.emitB.QueryRow(ctx(t), `SELECT o_hold_ref FROM held_decide_lock_t('inv_one')`).Scan(&ref); err == nil {
		t.Errorf("the admin emitter of another tenant reads %q", ref)
	}
	// a decision with no Record event is refused by the database whoever calls it (the Record first)
	if _, err := w.emitterA.Exec(ctx(t), `SELECT held_decide_apply_t('evt_none', 'because', NULL)`); err == nil {
		t.Error("a decision with no Record event was stored")
	}
}
