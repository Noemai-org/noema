package db_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// EXE-15 (REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-33, INV-34; A865 migration 0050; ruling A1024; SYNTHETIC): a signed connector qualification record is stored as its bytes and their hash, the
// columns are derived from those bytes and checked on insert, and the only way in is the definer function an admin emitter login calls. Rows are insert-only. Execution and Trust may read.

type qualRec struct{ connector, command, tier, qualifiedAt, validUntil string }

func qualOkRec() qualRec {
	return qualRec{"x-conn", "x.cmd", "A", "2026-12-01T00:00:00Z", "2026-12-31T00:00:00Z"}
}

// bytes is a SYNTHETIC signed record as the ops signer would seal it (the database never reads the signature).
func (q qualRec) bytes() []byte {
	return []byte(fmt.Sprintf(`{"absence_conditions":{"dedup_window_seconds":86400,"in_flight_horizon_seconds":30,"lag_bound_seconds":120,"read_your_writes":false,"retry_horizon_seconds":3600},`+
		`"command":%q,"connector_id":%q,"kit_run_sha256":"sha256:%s","missing_guarantees":[],"qualified_at":%q,"schema_version":"1.0","sig":{"key_id":"qualification.hmac.1","value":"%s"},"tier":%q,"valid_until":%q}`,
		q.command, q.connector, strings.Repeat("c", 64), q.qualifiedAt, strings.Repeat("0", 64), q.tier, q.validUntil))
}

func qualHashOf(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }

const qualInsert = `INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256) VALUES ($1, $2, $3, $4, $5::timestamptz, $6::timestamptz, $7, $8)`

// insertArgs are the columns that agree with the record's bytes; a test changes one to disagree.
func (q qualRec) insertArgs(tenant string) []any {
	b := q.bytes()
	return []any{tenant, q.connector, q.command, q.tier, q.qualifiedAt, q.validUntil, b, qualHashOf(b)}
}

func qualTenants(t *testing.T, pool *pgxpool.Pool, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAQualificationRecordIsStoredWithItsTierAndWindow(t *testing.T) { // REQ-EXE-010
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	if _, err := pool.Exec(ctx(t), qualInsert, qualOkRec().insertArgs("ten_a")...); err != nil {
		t.Fatalf("a tier A record was refused: %v", err)
	}
}

func TestATierOutsideAToCIsRefused(t *testing.T) { // INV-33: there is no tier D
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	ctl := qualOkRec()
	ctl.command = "ctl.cmd"
	if _, err := pool.Exec(ctx(t), qualInsert, ctl.insertArgs("ten_a")...); err != nil { // the control: a valid record is stored, so the refusal below is the tier's
		t.Fatalf("the control record was refused: %v", err)
	}
	r := qualOkRec()
	r.tier = "D"
	if _, err := pool.Exec(ctx(t), qualInsert, r.insertArgs("ten_a")...); err == nil {
		t.Fatal("tier D was stored")
	}
}

func TestAQualificationRecordIsNeverEditedOrDeleted(t *testing.T) { // INV-34: a new qualification is a new row
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	r := qualOkRec()
	r.tier = "B"
	if _, err := pool.Exec(ctx(t), qualInsert, r.insertArgs("ten_a")...); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `UPDATE connector_qualification SET tier = 'A'`); err == nil {
		t.Error("a qualification was updated")
	}
	if _, err := pool.Exec(ctx(t), `DELETE FROM connector_qualification`); err == nil {
		t.Error("a qualification was deleted")
	}
	if _, err := pool.Exec(ctx(t), `TRUNCATE connector_qualification`); err == nil {
		t.Error("the qualifications were truncated")
	}
}

func TestAWindowThatEndsBeforeItStartsIsRefused(t *testing.T) { // REQ-OPS-006
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	ctl := qualOkRec()
	ctl.command = "ctl.cmd"
	if _, err := pool.Exec(ctx(t), qualInsert, ctl.insertArgs("ten_a")...); err != nil { // the control: a valid record is stored, so the refusal below is the window's
		t.Fatalf("the control record was refused: %v", err)
	}
	r := qualOkRec()
	r.qualifiedAt, r.validUntil = "2026-12-31T00:00:00Z", "2026-12-01T00:00:00Z"
	if _, err := pool.Exec(ctx(t), qualInsert, r.insertArgs("ten_a")...); err == nil {
		t.Fatal("a window that ends before it starts was stored")
	}
}

func TestNoPowerLoginWritesAQualification(t *testing.T) { // REQ-SEC-004: the powers read; the records come in through the definer function only
	pool := migrated(t)
	for _, role := range []string{"execution_rw", "trust_rw"} {
		if err := try(t, pool, role, `SELECT 1 FROM connector_qualification`); err != nil {
			t.Errorf("%s cannot read: %v", role, err)
		}
	}
	for _, role := range []string{"execution_rw", "trust_rw", "orchestrator_rw", "outcome_rw", "evidence_rw"} {
		wantCode(t, try(t, pool, role, `DELETE FROM connector_qualification`), denied, role+" deleting a qualification")
		wantCode(t, try(t, pool, role, qualInsert, qualOkRec().insertArgs("ten_a")...), denied, role+" inserting a qualification")
	}
}

// A1024, SR's hold on noema#1166 (1): the columns are tied to the stored bytes. Each case changes one column to a value that is itself valid (it passes its own CHECK), so only the tie to the
// bytes can refuse it. The superuser inserts: the tie binds every inserter, the owner and a superuser included.
func TestAColumnThatIsNotItsMemberOfTheStoredRecordIsRefused(t *testing.T) {
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	cases := []struct {
		name   string
		col    int // index into insertArgs
		change any
		named  string
	}{
		{"tier A over a record that says C", 3, "A", "tier"},
		{"another connector_id", 1, "y-conn", "connector_id"},
		{"another command", 2, "y.cmd", "command"},
		{"a qualified_at one second later", 4, "2026-12-01T00:00:01Z", "qualified_at"},
		{"a valid_until one day later", 5, "2027-01-01T00:00:00Z", "valid_until"},
	}
	for _, c := range cases {
		r := qualOkRec()
		if c.col == 3 {
			r.tier = "C" // the bytes say C; the column says A
		}
		args := r.insertArgs("ten_a")
		args[c.col] = c.change
		_, err := pool.Exec(ctx(t), qualInsert, args...)
		if err == nil {
			t.Errorf("%s: stored", c.name)
			continue
		}
		wantCode(t, err, "23514", c.name)
		if !strings.Contains(err.Error(), c.named) {
			t.Errorf("%s: refused for another reason: %v", c.name, err)
		}
	}
	if n := countRows(t, pool, "connector_qualification"); n != 0 {
		t.Fatalf("%d rows stored from mismatched records", n)
	}
}

func TestTheStoredHashMustBeTheSHA256OfTheBytes(t *testing.T) { // A1024
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	other := qualHashOf([]byte("another record"))
	for name, h := range map[string]string{
		"the hash of other bytes": other,
		"upper-case hex":          strings.ToUpper(qualOkRecHash()),
		"no prefix":               strings.TrimPrefix(qualOkRecHash(), "sha256:"),
	} {
		args := qualOkRec().insertArgs("ten_a")
		args[7] = h
		if _, err := pool.Exec(ctx(t), qualInsert, args...); err == nil {
			t.Errorf("%s: stored", name)
		}
	}
	args := qualOkRec().insertArgs("ten_a")
	_, err := pool.Exec(ctx(t), qualInsert, append(args[:7], other)...)
	wantCode(t, err, "23514", "a hash of other bytes")
	if !strings.Contains(err.Error(), "record_sha256") {
		t.Errorf("refused for another reason: %v", err)
	}
	if _, err := pool.Exec(ctx(t), qualInsert, qualOkRec().insertArgs("ten_a")...); err != nil {
		t.Fatalf("the matching hash was refused: %v", err)
	}
	var same bool
	if err := pool.QueryRow(ctx(t), `SELECT record_sha256 = 'sha256:' || encode(sha256(record), 'hex') FROM connector_qualification`).Scan(&same); err != nil || !same {
		t.Fatalf("the stored hash is not the SHA-256 of the stored bytes: %v %v", same, err)
	}
}

func qualOkRecHash() string { return qualHashOf(qualOkRec().bytes()) }

func TestStoredBytesThatAreNotAJSONObjectAreRefused(t *testing.T) { // A1024
	pool := migrated(t)
	qualTenants(t, pool, "ten_a")
	for name, b := range map[string][]byte{
		"not JSON":      []byte("tier A"),
		"a JSON array":  []byte(`["A"]`),
		"a JSON string": []byte(`"A"`),
		"not UTF-8":     {0xff, 0xfe, '{', '}'},
		"no members":    []byte(`{}`),
	} {
		args := qualOkRec().insertArgs("ten_a")
		args[6], args[7] = b, qualHashOf(b)
		_, err := pool.Exec(ctx(t), qualInsert, args...)
		if err == nil {
			t.Errorf("%s: stored", name)
			continue
		}
		wantCode(t, err, "23", name)
	}
}

// The columns' patterns are the contract's own (connector-qualification-record.v1), so a record the contract accepts is not refused by the table: the fixtures include a connector id with a hyphen.
func TestEveryContractFixtureOfAValidRecordIsStored(t *testing.T) { // REQ-OPS-006
	files, err := filepath.Glob("../../../../contracts/fixtures/valid/connector-qualification-record/*.json")
	if err != nil || len(files) < 6 {
		t.Fatalf("fixtures: %v %v", files, err)
	}
	pool := migrated(t)
	for i, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		tenant := fmt.Sprintf("ten_fx%d", i)
		qualTenants(t, pool, tenant)
		if _, err := pool.Exec(ctx(t), qualInsert, tenant, m["connector_id"], m["command"], m["tier"], m["qualified_at"], m["valid_until"], raw, qualHashOf(raw)); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
}

// A1024, SR's hold (2): rows come in only through connector_qualification_provision, as a tenant's admin emitter login (the ops process's own identity, 0042). This is tested as that login, which
// is not a superuser, and on a database the non-superuser migration login migrated.
func TestTheAdminEmitterLoginProvisionsARecordThroughTheDefinerFunction(t *testing.T) {
	admin, dsn := migratedDSN(t)
	qualTenants(t, admin, "ten_a", "ten_b")
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	r := qualOkRec()
	if _, err := ops.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, r.bytes()); err != nil {
		t.Fatalf("the admin emitter login's provisioning was refused: %v", err)
	}
	var tenant, connector, command, tier, h string
	var qa, vu time.Time
	var stored []byte
	if err := admin.QueryRow(ctx(t), `SELECT tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256 FROM connector_qualification`).
		Scan(&tenant, &connector, &command, &tier, &qa, &vu, &stored, &h); err != nil {
		t.Fatalf("one row expected: %v", err)
	}
	if tenant != "ten_a" || connector != "x-conn" || command != "x.cmd" || tier != "A" || string(stored) != string(r.bytes()) || h != qualHashOf(r.bytes()) ||
		!qa.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || !vu.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("row = %s %s %s %s %v %v %q", tenant, connector, command, tier, qa, vu, h)
	}
	// the tenant is the login's: ten_b has no row, and the one execution login of ten_b reads nothing
	execB := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_b")
	var n int
	if err := execB.QueryRow(ctx(t), `SELECT count(*) FROM connector_qualification`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("ten_b's execution login sees %d rows (%v)", n, err)
	}
	execA := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	if err := execA.QueryRow(ctx(t), `SELECT count(*) FROM connector_qualification`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("ten_a's execution login sees %d rows (%v)", n, err)
	}
	// the function inserts nothing the table would refuse: a window that ends before it starts, and a replay of the same record
	bad := qualOkRec()
	bad.validUntil = "2026-11-01T00:00:00Z"
	if _, err := ops.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, bad.bytes()); err == nil {
		t.Error("an empty window was provisioned")
	}
	if _, err := ops.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, r.bytes()); err == nil {
		t.Error("the same record was provisioned twice")
	}
	if _, err := ops.Exec(ctx(t), `SELECT connector_qualification_provision(NULL)`); err == nil {
		t.Error("a NULL record was provisioned")
	}
	if _, err := ops.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, []byte(`{"tier":"A"}`)); err == nil {
		t.Error("a record with no connector was provisioned")
	}
}

func TestNoLoginButAnAdminEmitterLoginMayCallTheDefinerFunction(t *testing.T) { // REQ-SEC-004, A1024
	admin, dsn := migratedDSN(t)
	qualTenants(t, admin, "ten_a")
	var public bool
	if err := admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', 'connector_qualification_provision(bytea)', 'EXECUTE')`).Scan(&public); err != nil || public {
		t.Fatalf("EXECUTE for PUBLIC = %v (%v)", public, err)
	}
	for _, other := range []string{"core-edge", "core-record", "model-service"} {
		l := testpg.EmitterLogin(t, admin, dsn, "ten_a", other)
		_, err := l.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, qualOkRec().bytes())
		wantCode(t, err, denied, "the "+other+" emitter login calling the function")
	}
	for _, group := range []string{"execution_rw", "trust_rw", "outcome_rw", "orchestrator_rw", "evidence_rw"} {
		l := testpg.TenantLogin(t, admin, dsn, group, "ten_a")
		_, err := l.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, qualOkRec().bytes())
		wantCode(t, err, denied, group+" calling the function")
	}
	if n := countRows(t, admin, "connector_qualification"); n != 0 {
		t.Fatalf("%d rows written by logins that may not call the function", n)
	}
}

func TestNoLoginInsertsDirectlyNotEvenTheAdminEmitterLogin(t *testing.T) { // A1024: only the definer function inserts
	admin, dsn := migratedDSN(t)
	qualTenants(t, admin, "ten_a")
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	_, err := ops.Exec(ctx(t), qualInsert, qualOkRec().insertArgs("ten_a")...)
	wantCode(t, err, denied, "the admin emitter login inserting directly")
	for _, group := range []string{"execution_rw", "trust_rw", "outcome_rw", "orchestrator_rw", "evidence_rw"} {
		l := testpg.TenantLogin(t, admin, dsn, group, "ten_a")
		_, err := l.Exec(ctx(t), qualInsert, qualOkRec().insertArgs("ten_a")...)
		wantCode(t, err, denied, group+" inserting directly")
	}
	if n := countRows(t, admin, "connector_qualification"); n != 0 {
		t.Fatalf("%d rows written directly", n)
	}
}

// A920 and SR's hold (2): the database is migrated by a login that is not a superuser (every migration applies as it, the guard of migrator_nonsuper_test.go). That login owns the table and holds
// no path in: its direct insert is refused by the forced row security, and it is not an admin emitter login, so the function refuses it too. The admin emitter login provisions.
func TestTheProvisioningPathWorksOnADatabaseTheNonSuperuserMigrationLoginMigrated(t *testing.T) {
	admin, mig, dsn := nonSuperMigrated(t)
	qualTenants(t, admin, "ten_a")
	_, err := mig.Exec(ctx(t), qualInsert, qualOkRec().insertArgs("ten_a")...)
	wantCode(t, err, denied, "the migration login inserting directly")
	_, err = mig.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, qualOkRec().bytes())
	wantCode(t, err, denied, "the migration login calling the function")
	ops := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	if _, err := ops.Exec(ctx(t), `SELECT connector_qualification_provision($1)`, qualOkRec().bytes()); err != nil {
		t.Fatalf("the admin emitter login's provisioning, on a database the non-superuser login migrated: %v", err)
	}
	if n := countRows(t, admin, "connector_qualification"); n != 1 {
		t.Fatalf("%d rows, want 1", n)
	}
	// still bound to the bytes: the owner's own insert of a mismatched row would be refused even if row security let it in
	var super bool
	if err := admin.QueryRow(ctx(t), `SELECT rolsuper FROM pg_roles WHERE rolname = 'noema_migrator'`).Scan(&super); err != nil || super {
		t.Fatalf("noema_migrator is a superuser: %v %v", super, err)
	}
}
