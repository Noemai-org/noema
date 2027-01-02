package db_test

// DEBT-121 (MEM-01, A2164; REQ-MEM-001, REQ-SEC-004, INV-12, INV-29): the benchmark's memory writer has a login of its own, memory_writer_rw, that can call memory_observation_record
// and nothing else. Until this login existed the writer held the orchestrator's login, which reads and writes intents, waits, investigations, inbound events and the outbox, and
// appends Record events in the orchestrator's name. These tests run on a real PostgreSQL with every migration applied. All tenants, logins and observations are SYNTHETIC.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func TestTheMemoryWriterLoginRecordsAnObservationInItsOwnTenant(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	w := testpg.TenantLogin(t, admin, dsn, "memory_writer_rw", "ten_a")
	if _, err := w.Exec(ctx(t), recordObservation, goodObservation()...); err != nil {
		t.Fatalf("the memory writer's login of ten_a must record an observation: %v", err)
	}
	var tenant string
	if err := admin.QueryRow(ctx(t), `SELECT tenant_id FROM memory_observation WHERE memory_id = 'mem_01'`).Scan(&tenant); err != nil || tenant != "ten_a" {
		t.Fatalf("stored tenant %q err %v; the tenant must be the login's", tenant, err)
	}
	_, err := w.Exec(ctx(t), recordObservation, goodObservation()...)
	wantCode(t, err, "23505", "the memory writer recording the same memory_id twice")
}

// The login is refused every read and every write of every table of the database, and the one function it may call is memory_observation_record: not the Record's append and lock
// functions, not any read function, not one of Trust's, Execution's or Outcome's (the closure condition of DEBT-121).
func TestTheMemoryWriterLoginIsRefusedEverythingElse(t *testing.T) {
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`); err != nil {
		t.Fatal(err)
	}
	w := testpg.TenantLogin(t, admin, dsn, "memory_writer_rw", "ten_a")
	tables := catalogTenantTables(t, admin)
	tables = append(tables, "tenant", "tenant_login", "memory_observation", "record_event", "record_chain_head")
	if len(tables) < 20 {
		t.Fatalf("the catalog gave %d tables; the check would prove little", len(tables))
	}
	for _, tb := range tables {
		_, err := w.Exec(ctx(t), `SELECT 1 FROM public.`+tb+` LIMIT 1`)
		wantCode(t, err, denied, "the memory writer reading "+tb)
		_, err = w.Exec(ctx(t), `DELETE FROM public.`+tb)
		wantCode(t, err, denied, "the memory writer deleting from "+tb)
		_, err = w.Exec(ctx(t), `INSERT INTO public.`+tb+` DEFAULT VALUES`)
		wantCode(t, err, denied, "the memory writer inserting into "+tb)
	}
	for _, name := range executableFunctions(t, admin, "memory_writer_rw") {
		if name != "memory_observation_record" {
			t.Errorf("memory_writer_rw may execute %s; it may call memory_observation_record and nothing else (DEBT-121)", name)
		}
	}
	for _, stmt := range []string{
		`SELECT * FROM record_lock_head_t()`,
		`SELECT * FROM record_read_chain_t()`,
		`SELECT record_login_tenant('write')`,
	} {
		_, err := w.Exec(ctx(t), stmt)
		wantCode(t, err, denied, "the memory writer calling "+stmt)
	}
	var member int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.member WHERE r.rolname = 'memory_writer_rw'`).Scan(&member); err != nil || member != 0 {
		t.Fatalf("memory_writer_rw is a member of %d roles (err %v); it is a member of none", member, err)
	}
}

// A login of the writer's group is bound to one tenant and the function has no tenant argument, so the writer of ten_a cannot write ten_b; and a power other than the
// orchestrator's and the writer's is still refused.
func TestTheMemoryWriterLoginCannotWriteAnotherTenantAndNoOtherPowerGainsTheFunction(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	b := testpg.TenantLogin(t, admin, dsn, "memory_writer_rw", "ten_b")
	if _, err := b.Exec(ctx(t), recordObservation, goodObservation()...); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM memory_observation WHERE tenant_id = 'ten_a'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows for ten_a after a write by the login of ten_b (err %v)", n, err)
	}
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "record_read"} {
		p := testpg.TenantLogin(t, admin, dsn, role, "ten_a")
		args := goodObservation()
		args[0] = "mem_" + role
		_, err := p.Exec(ctx(t), recordObservation, args...)
		wantCode(t, err, denied, role+" calling memory_observation_record")
	}
}

// A login that is also a member of another power's role is refused, whichever group it joined first: the writer's group never combines with a decision path (the check of 0021 kept).
func TestAMemoryWriterLoginThatIsAlsoAnotherPowerIsRefused(t *testing.T) {
	admin, dsn := migratedDSN(t)
	for i, other := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw"} {
		tenant := fmt.Sprintf("ten_%d", i)
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, tenant); err != nil {
			t.Fatal(err)
		}
		w := testpg.TenantLogin(t, admin, dsn, "memory_writer_rw", tenant)
		var login string
		if err := w.QueryRow(ctx(t), `SELECT session_user`).Scan(&login); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx(t), `GRANT `+other+` TO "`+login+`"`); err != nil {
			t.Fatal(err)
		}
		args := goodObservation()
		args[0] = "mem_" + other
		_, err := w.Exec(ctx(t), recordObservation, args...)
		wantCode(t, err, denied, "a memory writer login that is also a member of "+other)
	}
}

// executableFunctions lists the functions the role may call. A trigger function is left out: PostgreSQL refuses to call one by name, and it runs only as the trigger of a table.
func executableFunctions(t *testing.T, pool *pgxpool.Pool, role string) []string {
	t.Helper()
	rows, err := pool.Query(ctx(t), `SELECT p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public' AND p.prorettype <> 'pg_catalog.trigger'::regtype AND has_function_privilege($1, p.oid, 'EXECUTE') ORDER BY 1`, role)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// R60 (REQ-SEC-004, INV-12): the power list of tenant_login is main's plus memory_writer. A migration that rewrites the list must keep every power an earlier migration added, or a login of that power cannot be mapped.
func TestThePowerListKeepsEveryEarlierPowerAndAddsTheMemoryWriter(t *testing.T) {
	admin, _ := migratedDSN(t)
	var def string
	if err := admin.QueryRow(ctx(t), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'tenant_login_power_check'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"trust", "execution", "outcome", "evidence", "orchestrator", "record_read", "record_emitter", "console_read", "memory_writer"} {
		if !strings.Contains(def, "'"+p+"'") {
			t.Errorf("the power list lacks %q: %s", p, def)
		}
	}
}
