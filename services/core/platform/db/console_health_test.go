package db_test

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-12, INV-25, AGENT-21; A1901 item 3, A1903, A2028; design note 8, metrics health.*): what the System health screen reads through the
// console's read-only role. Four functions, executable by console_read only, each of the login's OWN tenant and none taking a tenant: the newest qualification record of each connector command, the time of
// the newest write a target acknowledged, the failovers the Record holds, and the public signing keys (platform-wide, with no key id, no public key and no signature leaving). No privilege on any table is
// added to the role. All data is SYNTHETIC.

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedHealth puts the synthetic rows the four reads look at, for tenants A and B, through the admin pool. Rows that need none of the chain, hash or foreign-key machinery are written with the replication
// role replica, as the capability test does; the qualification record is written with its true bytes, so its own trigger holds.
func (w *consoleWorld) seedHealth(t *testing.T) {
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
	qual := func(tenant, connector, command, tier, from, until string) {
		rec := `{"command":"` + command + `","connector_id":"` + connector + `","qualified_at":"` + from + `","tier":"` + tier + `","valid_until":"` + until + `"}`
		run(`INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256)
			VALUES ($1,$2,$3,$4,$5::timestamptz,$6::timestamptz,convert_to($7,'UTF8'),'sha256:' || encode(sha256(convert_to($7,'UTF8')),'hex'))`, tenant, connector, command, tier, from, until, rec)
	}
	qual("ten_a", "bench-conn", "demo.cap.write", "C", "2026-11-01T08:00:00Z", "2026-12-01T08:00:00Z") // the older record of the same command: not shown
	qual("ten_a", "bench-conn", "demo.cap.write", "A", "2026-12-20T08:00:00Z", "2027-01-20T08:00:00Z")
	qual("ten_a", "bench-conn", "demo.cap.other", "B", "2026-11-02T08:00:00Z", "2026-12-02T08:00:00Z")
	qual("ten_b", "other-conn", "demo.cap.write", "A", "2026-12-21T08:00:00Z", "2027-01-21T08:00:00Z")

	run(`SET session_replication_role = replica`)
	run(`ALTER TABLE execution_receipt DISABLE TRIGGER execution_receipt_verify`) // the signed path needs the signing extension and a recorded spend; only the columns the read looks at matter here, as in voidWorld
	receipt := func(tenant, id, state string, dispatched string) {
		run(`INSERT INTO execution_receipt (receipt_id, tenant_id, grant_id, attempt, idempotency_key, logical_action, execution_state, raw_status, json, sig_key_id, sig_value, signed_jcs, created_at, dispatched_at)
			VALUES ($1,$2,'grt_' || $1,1,'k_' || $1,'demo.cap.write',$3,'200','{}','k','v','\x00'::bytea,$4::timestamptz,$4::timestamptz)`, id, tenant, state, dispatched)
	}
	receipt("ten_a", "rcp_1", "ACKNOWLEDGED", "2026-12-26T08:00:00Z")
	receipt("ten_a", "rcp_2", "ACKNOWLEDGED", "2026-12-26T08:41:00Z") // the newest acknowledged of A
	receipt("ten_a", "rcp_3", "OUTCOME_UNKNOWN", "2026-12-26T08:59:00Z")
	receipt("ten_a", "rcp_4", "DISPATCHED", "2026-12-26T08:58:00Z")
	receipt("ten_a", "rcp_5", "REJECTED_BY_TARGET", "2026-12-26T08:57:00Z")
	receipt("ten_a", "rcp_6", "FAILED_TERMINAL", "2026-12-26T08:56:00Z")
	receipt("ten_b", "rcp_7", "ACKNOWLEDGED", "2026-12-26T08:55:00Z")

	run(`ALTER TABLE record_event DISABLE TRIGGER record_event_verify`) // the signed append path needs the signing extension; the read looks only at the event type, the tenant and the time
	event := func(tenant string, seq int, typ, at string) {
		run(`INSERT INTO record_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body, sig_key_id, sig_value, signed_jcs)
			VALUES ($5, $1, $2::bigint, 'p', 'h_' || $5, 'core-orchestrator', $3, 'o', 'ph', 'cor_1', $4::timestamptz, '1', 'a', '{"secret":"must not leave"}', 'k', 'v', '\x00'::bytea)`, tenant, seq, typ, at, "evt_"+tenant+"_"+strconv.Itoa(seq))
	}
	event("ten_a", 1, "PROVIDER_FAILOVER", "2026-12-24T10:00:00Z")
	event("ten_a", 2, "PROVIDER_FAILOVER", "2026-12-25T14:02:00Z")
	event("ten_a", 3, "INTENT_ADMITTED", "2026-12-26T08:00:00Z") // another event type: not a failover
	event("ten_a", 4, "PROVIDER_FAILOVER", "2026-12-23T10:00:00Z")
	event("ten_b", 1, "PROVIDER_FAILOVER", "2026-12-26T09:30:00Z") // another tenant's failover: never counted for A
	run(`SET session_replication_role = origin`)

	key := func(identity string, version int) string {
		var id string
		if err := conn.QueryRow(context.Background(), `SELECT key_register($1, $2, decode(repeat($3, 32), 'hex'))`, identity, version, "ab").Scan(&id); err != nil {
			t.Fatalf("key_register %s %d: %v", identity, version, err)
		}
		return id
	}
	e1 := key("core-execution", 1)
	key("core-execution", 2) // the rotation overlap: two ACTIVE until the first is retired
	run(`SELECT key_retire($1)`, e1)
	o1 := key("core-outcome", 1)
	run(`SELECT key_revoke($1, now() - interval '1 day')`, o1) // revoked, and nothing active after it
	t1 := key("core-trust", 1)
	run(`SELECT key_retire($1)`, t1)
	key("core-trust", 2)
	run(`SELECT key_retire($1)`, "core-trust.ed25519.2")
	key("core-trust", 3)
}

func (w *consoleWorld) pool(which string) *pgxpool.Pool {
	if which == "B" {
		return w.b
	}
	return w.a
}

type connRow struct {
	Connector, Command, Tier string
	From, Until              time.Time
}

func (w *consoleWorld) connectors(t *testing.T, which string) []connRow {
	t.Helper()
	rows, err := w.pool(which).Query(ctx(t), `SELECT o_connector_id, o_command, o_tier, o_qualified_at, o_valid_until FROM console_health_connectors_t()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []connRow
	for rows.Next() {
		var r connRow
		if err := rows.Scan(&r.Connector, &r.Command, &r.Tier, &r.From, &r.Until); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheHealthOfConnectorsIsTheNewestRecordOfEachCommandOfTheLoginsOwnTenantOnly(t *testing.T) { // REQ-UI-003, INV-12, health.connectors
	w := newConsoleWorld(t)
	w.seedHealth(t)
	got := w.connectors(t, "A")
	if len(got) != 2 {
		t.Fatalf("A reads %+v, want the newest record of its two commands", got)
	}
	if got[0].Command != "demo.cap.other" || got[0].Tier != "B" || got[1].Command != "demo.cap.write" || got[1].Tier != "A" || got[1].Connector != "bench-conn" {
		t.Errorf("A reads %+v (ordered by connector and command; the older record of demo.cap.write must not show)", got)
	}
	if !got[1].Until.Equal(time.Date(2027, 1, 20, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("the window of the newest record: %v", got[1].Until)
	}
	if b := w.connectors(t, "B"); len(b) != 1 || b[0].Connector != "other-conn" {
		t.Errorf("B reads %+v: another tenant's record leaked or B's is missing", b)
	}
}

func TestTheHealthOfConnectorsOfATenantWithNoRecordIsEmptyAndNotAnError(t *testing.T) { // A1903
	w := newConsoleWorld(t)
	if got := w.connectors(t, "A"); len(got) != 0 {
		t.Errorf("a tenant with no record reads %+v", got)
	}
}

func TestTheNewestWriteATargetAcknowledgedIsOneTimeOfTheLoginsTenantAndNullWhenNone(t *testing.T) { // AGENT-21, health.connectors
	w := newConsoleWorld(t)
	var none *time.Time
	if err := w.a.QueryRow(ctx(t), `SELECT console_health_acknowledged_t()`).Scan(&none); err != nil || none != nil {
		t.Fatalf("a tenant with no receipt reads %v (%v), want NULL: never a time it did not read", none, err)
	}
	w.seedHealth(t)
	var at *time.Time
	if err := w.a.QueryRow(ctx(t), `SELECT console_health_acknowledged_t()`).Scan(&at); err != nil || at == nil || !at.Equal(time.Date(2026, 12, 26, 8, 41, 0, 0, time.UTC)) {
		t.Fatalf("A: %v (%v), want 08:41, the newest ACKNOWLEDGED receipt: an unknown, a rejected, a dispatched or a failed one is not one", at, err)
	}
	if err := w.b.QueryRow(ctx(t), `SELECT console_health_acknowledged_t()`).Scan(&at); err != nil || at == nil || !at.Equal(time.Date(2026, 12, 26, 8, 55, 0, 0, time.UTC)) {
		t.Fatalf("B: %v (%v)", at, err)
	}
}

func TestTheFailoversTheRecordHoldsAreCountedForTheLoginsTenantAndNothingElseOfTheRecordLeaves(t *testing.T) { // health.ai_providers, INV-12
	w := newConsoleWorld(t)
	var total int64
	var latest *time.Time
	if err := w.a.QueryRow(ctx(t), `SELECT o_total, o_latest FROM console_health_failovers_t()`).Scan(&total, &latest); err != nil || total != 0 || latest != nil {
		t.Fatalf("no failover: %d %v (%v), want 0 and NULL for the function (the console says No data, never 0)", total, latest, err)
	}
	w.seedHealth(t)
	if err := w.a.QueryRow(ctx(t), `SELECT o_total, o_latest FROM console_health_failovers_t()`).Scan(&total, &latest); err != nil {
		t.Fatal(err)
	}
	if total != 3 || latest == nil || !latest.Equal(time.Date(2026, 12, 25, 14, 2, 0, 0, time.UTC)) {
		t.Errorf("A: %d %v, want 3 failovers and the newest by time (an event of another type or of tenant B is not one)", total, latest)
	}
	if err := w.b.QueryRow(ctx(t), `SELECT o_total, o_latest FROM console_health_failovers_t()`).Scan(&total, &latest); err != nil || total != 1 {
		t.Errorf("B: %d %v", total, err)
	}
	// the function's result holds two columns and no body, hash, payload or object reference
	rows, err := w.a.Query(ctx(t), `SELECT * FROM console_health_failovers_t()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if n := len(rows.FieldDescriptions()); n != 2 {
		t.Errorf("the failover read answers %d columns, want 2", n)
	}
}

type keyRow struct {
	Identity         string
	ActiveSince      *time.Time
	Retired, Revoked int64
}

func (w *consoleWorld) keys(t *testing.T, which string) []keyRow {
	t.Helper()
	rows, err := w.pool(which).Query(ctx(t), `SELECT o_identity, o_active_since, o_retired, o_revoked FROM console_health_keys_t()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []keyRow
	for rows.Next() {
		var r keyRow
		if err := rows.Scan(&r.Identity, &r.ActiveSince, &r.Retired, &r.Revoked); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheKeysAreTheStateOfEachSigningIdentityWithNoKeyIdPublicKeyOrSignature(t *testing.T) { // health.key_status
	w := newConsoleWorld(t)
	if got := w.keys(t, "A"); len(got) != 0 {
		t.Fatalf("no key registered reads %+v", got)
	}
	w.seedHealth(t)
	got := w.keys(t, "A")
	if len(got) != 3 {
		t.Fatalf("keys: %+v", got)
	}
	by := map[string]keyRow{}
	for _, k := range got {
		by[k.Identity] = k
	}
	if k := by["core-execution"]; k.ActiveSince == nil || k.Retired != 1 || k.Revoked != 0 {
		t.Errorf("core-execution: %+v, want an active key since its registration and one retired", k)
	}
	if k := by["core-outcome"]; k.ActiveSince != nil || k.Retired != 0 || k.Revoked != 1 {
		t.Errorf("core-outcome: %+v, want no active key and one revoked: a revoked key is never shown as active", k)
	}
	if k := by["core-trust"]; k.ActiveSince == nil || k.Retired != 2 || k.Revoked != 0 {
		t.Errorf("core-trust: %+v, want version 3 active and two retired", k)
	}
	if b := w.keys(t, "B"); len(b) != 3 {
		t.Errorf("B reads %+v: the keys are the platform's, the same for every tenant (decision D-3)", b)
	}
	rows, err := w.a.Query(ctx(t), `SELECT * FROM console_health_keys_t()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, f := range rows.FieldDescriptions() {
		switch f.Name {
		case "o_identity", "o_active_since", "o_retired", "o_revoked":
		default:
			t.Errorf("the key read answers a column %q: only the identity, the time, and two counts may leave", f.Name)
		}
	}
}

func TestOnlyAConsoleLoginMayCallTheHealthReads(t *testing.T) { // INV-25
	w := newConsoleWorld(t)
	for _, q := range []string{`SELECT * FROM console_health_connectors_t()`, `SELECT console_health_acknowledged_t()`, `SELECT * FROM console_health_failovers_t()`, `SELECT * FROM console_health_keys_t()`} {
		if _, err := w.trustA.Exec(ctx(t), q); sqlState(err) != "42501" {
			t.Errorf("trust ran %s: %v", q, err)
		}
	}
}

func TestTheConsoleLoginStillReadsNoTableForTheHealthScreen(t *testing.T) { // INV-03, INV-25: the functions are the only way in
	w := newConsoleWorld(t)
	for _, rel := range []string{"connector_qualification", "execution_receipt", "signing_key", "record_event"} {
		if _, err := w.a.Exec(ctx(t), `SELECT * FROM `+rel); sqlState(err) != "42501" {
			t.Errorf("the console login read %s directly: %v", rel, err)
		}
	}
}
