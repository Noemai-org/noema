package db_test

// UI-08 console rates and the voided count (REQ-UI-003, REQ-AUD-003, REQ-AUD-005, REQ-SEC-004; INV-04, INV-12, INV-25, AGENT-21; A1903, A2306; migrations 0241 and 0242). What the console reads, through its
// read-only role, to count the resolution and autonomy rates and to show how many wrong anchors a verified correction voided:
//   * console_action_requirements_t(from, to): per action of the window, whether the request needed a write and the mode, as the NEWEST DECISION_MADE of the action that carries the member recorded them
//     (newest by the Record's sequence, never by its stamp), and whether the action's verdicts disagree about which is the latest (by stamp and by id): such an action is never counted as achieved.
//   * console_health_anchor_voided_t(): the voided count of the newest stored verification result (newest by id).
// All data is SYNTHETIC.

import (
	"strconv"
	"strings"
	"testing"
)

func (w *consoleWorld) requirements(t *testing.T, p string) map[string]string {
	t.Helper()
	pool := w.a
	if p == "B" {
		pool = w.b
	}
	rows := w.dashCall(t, pool, `SELECT o_investigation_id, o_needs_write, o_recorded_mode, o_verdict_disputed FROM console_action_requirements_t($1, $2) ORDER BY 1`, dFrom, dTo)
	out := map[string]string{}
	for _, r := range rows {
		nw, md := "unknown", "-"
		if r[1] != nil {
			nw = map[bool]string{true: "write", false: "no-write"}[r[1].(bool)]
		}
		if r[2] != nil {
			md = r[2].(string)
		}
		out[r[0].(string)] = nw + "|" + md + "|" + map[bool]string{true: "disputed", false: "agreed"}[r[3].(bool)]
	}
	return out
}

// seedRequirements adds the DECISION_MADE members and the verdicts the requirements read, on top of the dashboard seed. The Record's chain machinery is not needed to be read, so the rows are put in with
// the replication role of the administrator, as the health tests do; the sequence numbers are far above the seed's so insertion order is what the rows say.
func (w *consoleWorld) seedRequirements(t *testing.T) {
	t.Helper()
	conn, err := w.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx(t), q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	run(`SET session_replication_role = replica`)
	defer run(`SET session_replication_role = origin`)
	run(`ALTER TABLE record_event DISABLE TRIGGER record_event_verify`)
	defer run(`ALTER TABLE record_event ENABLE ALWAYS TRIGGER record_event_verify`)
	dm := func(tenant, corr string, seq int, at, payload string) {
		t.Helper()
		run(`INSERT INTO record_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body, payload, sig_key_id, sig_value, signed_jcs)
			VALUES ('evt_dm_' || $2::text || '_' || $3::text, $1, $3::bigint, 'p', 'h_dm_' || $2::text || '_' || $3::text, 'core-trust', 'DECISION_MADE', 'dec_x', 'ph', $2, $4::timestamptz, '4.16', 'core-trust', '{}', $5::jsonb, 'k', 'v', '\x00'::bytea)`,
			tenant, corr, strconv.Itoa(seq), at, payload)
	}
	dm("ten_aa", "corr_c1", 1001, at(26, 8, 5), `{"decision_id":"dec_c1","decision_outcome":"ALLOW","write_needed":true,"mode":"GOVERNED"}`)
	dm("ten_aa", "corr_c1", 1002, at(26, 8, 6), `{"decision_id":"dec_c1b","decision_outcome":"CLARIFY"}`) // a later decision that does not say: the earlier answer stands
	dm("ten_aa", "corr_c2", 1003, at(26, 7, 25), `{"decision_id":"dec_c2","decision_outcome":"ALLOW","write_needed":true,"mode":"ASSISTED"}`)
	dm("ten_aa", "corr_c3", 1004, at(26, 6, 0), `{"decision_id":"dec_c3","decision_outcome":"REJECT","write_needed":false}`)
	dm("ten_aa", "corr_c6", 1005, at(26, 8, 12), `{"decision_id":"dec_c6","decision_outcome":"ALLOW","write_needed":"yes","mode":"GOVERNED"}`) // not a boolean: unknown, never false
	dm("ten_aa", "corr_c8", 1006, at(26, 2, 0), `{"decision_id":"dec_c8","decision_outcome":"CONFIRM","write_needed":true,"mode":"SUPER"}`)    // a mode that is not one of the four: no mode
	dm("ten_aa", "corr_c9", 1010, at(26, 9, 0), `{"decision_id":"dec_c9","decision_outcome":"ALLOW","write_needed":false}`)
	dm("ten_aa", "corr_c9", 1011, at(25, 6, 0), `{"decision_id":"dec_c9b","decision_outcome":"ALLOW","write_needed":true,"mode":"GOVERNED"}`) // inserted LAST, stamped EARLIER: the newest by sequence
	dm("ten_bb", "corr_c10", 2001, at(26, 8, 5), `{"decision_id":"dec_c10","decision_outcome":"ALLOW","write_needed":true,"mode":"GOVERNED"}`)
	verdict := func(id, tenant, corr, receipt, verdict, pred, at string) {
		t.Helper()
		run(`INSERT INTO outcome_verdict (verdict_id, tenant_id, correlation_id, receipt_id, verification_id, outcome_definition, verdict, reason, predicate_result, evidence_reads, verified_at, json, sig_key_id, sig_value)
			VALUES ($1,$2,$3,$4,'vrf_' || $1,'od',$5,'synthetic',`+pred+`,ARRAY['evr_x'],$6::timestamptz,'{}','k','v')`, id, tenant, corr, receipt, verdict, at)
	}
	verdict("ver_d1", "ten_aa", "corr_c1", "rcp_1", "UNKNOWN", "NULL", at(26, 8, 10))         // c1: the later id, the EARLIER stamp: by stamp ACHIEVED is latest, by id UNKNOWN is
	verdict("ver_b9", "ten_aa", "corr_c9", "rcp_4", "PENDING_EXTERNAL", "NULL", at(25, 8, 0)) // c9: the earlier id, the LATER stamp
	verdict("ver_a2", "ten_aa", "corr_c2", "rcp_2", "ACHIEVED", "true", at(26, 7, 30))        // c2: an earlier ACHIEVED beside the latest ACHIEVED: the two orders agree
}

func TestTheRequirementsOfAnActionAreTheNewestDecisionThatSaysItBySequenceAndAVerdictOrderThatDisagreesIsMarked(t *testing.T) { // REQ-UI-003, INV-04, INV-12, AGENT-21
	w := newDashWorld(t)
	w.seedDash(t)
	w.seedRequirements(t)
	got := w.requirements(t, "A")
	want := map[string]string{
		"inv_c1": "write|GOVERNED|disputed", // the later decision did not say: the first answer stands; the verdicts disagree about the latest, so it is not achieved
		"inv_c2": "write|ASSISTED|agreed",
		"inv_c3": "no-write|-|agreed",
		"inv_c4": "unknown|-|agreed", // no DECISION_MADE with the member: unknown, never "no write"
		"inv_c5": "unknown|-|agreed",
		"inv_c6": "unknown|-|agreed", // the member is not a boolean, so the decision does not carry it: unknown, and no mode
		"inv_c7": "unknown|-|agreed",
		"inv_c8": "write|-|agreed",
		"inv_c9": "write|GOVERNED|disputed", // the newest by sequence is the one stamped earlier
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: have %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("A reads %d rows, want %d (one for each action of the window): %v", len(got), len(want), got)
	}
	if _, leaked := got["inv_c10"]; leaked {
		t.Errorf("another tenant's action is in A's rows: %v", got)
	}
	b := w.requirements(t, "B")
	if len(b) != 1 || b["inv_c10"] != "write|GOVERNED|agreed" {
		t.Errorf("B reads %v, want only its own action with its own member", b)
	}
}

func TestTheRequirementsReadRefusesAnEmptyOrBackwardsWindowATrustLoginAndAnyColumnBeyondItsFour(t *testing.T) { // INV-25, AGENT-13
	w := newDashWorld(t)
	w.seedDash(t)
	if _, err := w.a.Exec(ctx(t), `SELECT * FROM console_action_requirements_t($1, $2)`, dTo, dFrom); err == nil {
		t.Error("a backwards window was answered")
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_action_requirements_t($1, $2)`, dFrom, dTo); sqlState(err) != "42501" {
		t.Errorf("a trust login ran the requirements read: %v", err)
	}
	rows, err := w.a.Query(ctx(t), `SELECT * FROM console_action_requirements_t($1, $2)`, dFrom, dTo)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var cols []string
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, f.Name)
	}
	if got, want := strings.Join(cols, ","), "o_investigation_id,o_needs_write,o_recorded_mode,o_verdict_disputed"; got != want {
		t.Errorf("the requirements read answers %q, want %q", got, want)
	}
}

func TestTheVoidedCountIsTheNewestStoredResultByIdOfTheLoginsOwnTenantAndNoRowWhenNothingIsStored(t *testing.T) { // health.anchoring, REQ-AUD-005, INV-12
	w := newConsoleWorld(t)
	read := func(which string) []int32 {
		t.Helper()
		rows, err := w.pool(which).Query(ctx(t), `SELECT o_voided FROM console_health_anchor_voided_t()`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []int32
		for rows.Next() {
			var n int32
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			out = append(out, n)
		}
		return out
	}
	if got := read("A"); len(got) != 0 {
		t.Fatalf("nothing stored reads %v, want no row (never a zero)", got)
	}
	ins := func(tenant, at string, anchors, findings, voided int) {
		t.Helper()
		if _, err := w.admin.Exec(ctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_voided)
			VALUES ($1, $2::timestamptz, 'OK', 10, 'OK', $3, $4, $5)`, tenant, at, anchors, findings, voided); err != nil {
			t.Fatal(err)
		}
	}
	ins("ten_a", "2026-12-26T08:00:00Z", 5, 0, 3)
	ins("ten_a", "2026-12-25T08:00:00Z", 4, 0, 1) // inserted LAST, stamped EARLIER (a verifier whose clock jumped back): the newest by id
	ins("ten_b", "2026-12-26T09:00:00Z", 2, 0, 2)
	if got := read("A"); len(got) != 1 || got[0] != 1 {
		t.Errorf("A reads %v, want [1]: the newest by id, not the newest stamp", got)
	}
	if got := read("B"); len(got) != 1 || got[0] != 2 {
		t.Errorf("B reads %v, want only its own [2]", got)
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_voided)
		VALUES ('ten_a', now(), 'OK', 1, 'OK', 1, 0, 2)`); err == nil {
		t.Error("a result that voids more anchors than it read was stored")
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_health_anchor_voided_t()`); sqlState(err) != "42501" {
		t.Errorf("a trust login ran the voided read: %v", err)
	}
	if _, err := w.a.Exec(ctx(t), `SELECT anchor_voided FROM record_verification_result`); sqlState(err) != "42501" {
		t.Errorf("the console login read the result table directly: %v", err)
	}
}
