package db_test

// REC-17 (REQ-AUD-008, REQ-AUD-001, REQ-AUD-006; INV-11, INV-14; AGENT-15), migration 0056: the emitters the database accepts are rows of
// emitter_registry, not names written into two function bodies. What each current emitter may do is unchanged, an unknown name is still
// refused, and adding an emitter is a row. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

type emitterRow struct {
	loginPower string // the tenant_login power whose logins write as the emitter
	signs      bool   // whether the identity may hold a Record signing key
}

// before0056 is what the database accepted before the registry: record_insert_t's CASE (0019), provision_emitter_login's list and
// noema_sig.signing_identity (both 0046). It is typed here and read from no migration. The contract's one emitter of another scope was never accepted.
var before0056 = map[string]emitterRow{
	"core-trust":       {"trust", true},
	"core-execution":   {"execution", true},
	"core-outcome":     {"outcome", true},
	"core-evidence":    {"evidence", true},
	"core-workflows":   {"orchestrator", true},
	"core-edge":        {"record_emitter", true},
	"core-record":      {"record_emitter", true},
	"core-explainer":   {"record_emitter", true},
	"admin":            {"record_emitter", true},
	"model-service":    {"record_emitter", false},
	"mock-ledger":      {"record_emitter", false},
	"mock-switch":      {"record_emitter", false},
	"mock-destination": {"record_emitter", false},
	"mock-customer":    {"record_emitter", false},
	"mock-policy":      {"record_emitter", false},
	"mock-case":        {"record_emitter", false},
	"mock-clock":       {"record_emitter", false},
}

// droppedMock is true for the seven target names the registry does not seed (A928): a target never writes into Noema's Record (A876). Before 0056 the database accepted a login
// bound to each of them, and none could hold a key.
func droppedMock(name string) bool { return strings.HasPrefix(name, "mock-") }

// after0056 is before0056 less the mocks: what a fresh database holds.
func after0056() map[string]emitterRow {
	out := map[string]emitterRow{}
	for n, r := range before0056 {
		if !droppedMock(n) {
			out[n] = r
		}
	}
	return out
}

var unknownEmitters = []string{"fault-controller", "fixture-loader", "core-unknown", "adapter-example", "mock-payments", "mock_ledger", "CORE-EDGE", "core-edge ", ""}

func sortedNames() []string {
	names := make([]string, 0, len(before0056))
	for n := range before0056 {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func synthPublicKey(i int) []byte { return []byte(strings.Repeat(string(rune('a'+i%26)), 32)) } // SYNTHETIC: 32 bytes, signs nothing

// canBind says what provision_emitter_login answers for a fresh emitter login and this name.
func canBind(t *testing.T, w *tenantWorld, i int, emitter string) error {
	t.Helper()
	login := fmt.Sprintf("emit_reg_%d_%s", i, w.suffix)
	createEmitterRole(t, w, login, "record_emitter")
	_, err := w.admin.Exec(ctx(t), `SELECT provision_emitter_login($1, 'ten_a', $2)`, login, emitter)
	return err
}

func wantRefusal(t *testing.T, err error, state, text, what string) {
	t.Helper()
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != state || !strings.Contains(pe.Message, text) {
		t.Errorf("%s: got %v, want SQLSTATE %s containing %q", what, err, state, text)
	}
}

// Preservation (holds before and after 0056): for every current emitter, which login binding and which signing key are accepted.
func TestEveryCurrentEmitterKeepsWhatItMayDo(t *testing.T) {
	w := newTenantWorld(t) // registers a key for every identity of recordsig.Identities
	for i, name := range sortedNames() {
		if droppedMock(name) {
			continue // refused since 0056: TestNoMockIsAnEmitter
		}
		e := before0056[name]
		err := canBind(t, w, i, name)
		if e.loginPower == "record_emitter" {
			if err != nil {
				t.Errorf("%s: a login could not be bound: %v", name, err)
			}
		} else {
			wantRefusal(t, err, "P0001", "is the identity of a power", name)
		}
		_, err = w.admin.Exec(ctx(t), `SELECT key_register($1, 2, $2)`, name, synthPublicKey(i))
		if e.signs && err != nil {
			t.Errorf("%s: a signing key was refused: %v", name, err)
		}
		if !e.signs {
			wantRefusal(t, err, "23000", "is not an identity that holds a signing key", name)
		}
	}
}

// Preservation: an unknown name gets neither a login binding nor a signing key, with the same refusals as before.
func TestAnUnknownEmitterIsRefused(t *testing.T) {
	w := newTenantWorld(t)
	// The emitters the contract lists and the core never appends as (a scope other than RUNTIME in actors.json) are unknown to the database too.
	names := slices.Clone(unknownEmitters)
	for _, e := range actorsEmitters(t) {
		if e.Scope != "RUNTIME" {
			names = append(names, e.Name)
		}
	}
	if len(names) == len(unknownEmitters) {
		t.Fatal("actors.json lists no emitter of another scope: that refusal is no longer exercised")
	}
	for i, name := range names {
		err := canBind(t, w, i, name)
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != "P0001" || !(strings.Contains(pe.Message, "is not a runtime emitter") || strings.Contains(pe.Message, "is not the shape of an emitter")) {
			t.Errorf("%q: provision_emitter_login got %v, want its refusal", name, err)
		}
		_, err = w.admin.Exec(ctx(t), `SELECT key_register($1, 1, $2)`, name, synthPublicKey(i))
		wantRefusal(t, err, "23000", "is not an identity that holds a signing key", fmt.Sprintf("key_register %q", name))
	}
}

// signedAppend appends one signed event as emitter through pool and rolls it back.
func (w *tenantWorld) signedAppend(t *testing.T, pool *pgxpool.Pool, tenant, emitter string) error {
	t.Helper()
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	var seq int64
	var head string
	if err := tx.QueryRow(ctx(t), `SELECT seq, hash FROM record_lock_head_t()`).Scan(&seq, &head); err != nil {
		t.Fatalf("lock head: %v", err)
	}
	return w.signedInsert(t, tx, "recev_r", seq+1, head, hashOf("5"), emitter, tenant, time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC))
}

// Preservation: each signing emitter appends through its own login, the power ones included.
func TestEverySigningEmitterStillAppendsThroughItsOwnLogin(t *testing.T) {
	w := newTenantWorld(t)
	for i, name := range sortedNames() {
		e := before0056[name]
		if !e.signs {
			continue
		}
		login := fmt.Sprintf("app_%d_%s", i, w.suffix)
		if e.loginPower == "record_emitter" {
			if err := canBind(t, w, i, name); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			login = fmt.Sprintf("emit_reg_%d_%s", i, w.suffix)
		} else {
			createEmitterRole(t, w, login, e.loginPower+"_rw")
			if _, err := w.admin.Exec(ctx(t), `SELECT provision_tenant_login($1, $2, 'ten_a')`, login, e.loginPower); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if err := w.signedAppend(t, w.login(t, login), "ten_a", name); err != nil {
			t.Errorf("%s could not append: %v", name, err)
		}
	}
}

// The registry holds the emitters the database accepted before, less the mocks, and nothing else.
func TestTheRegistryHoldsExactlyTheEmittersAcceptedBefore(t *testing.T) {
	pool := migrated(t)
	rows, err := pool.Query(ctx(t), `SELECT emitter, login_power, holds_signing_key, basis FROM emitter_registry`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]emitterRow{}
	for rows.Next() {
		var name, basis string
		var r emitterRow
		if err := rows.Scan(&name, &r.loginPower, &r.signs, &basis); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(basis) == "" {
			t.Errorf("%s has no basis", name)
		}
		got[name] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, after0056()) {
		t.Fatalf("registry = %v\nwant %v", got, after0056())
	}
}

type actorsEmitter struct{ Name, Scope string }

func actorsEmitters(t *testing.T) []actorsEmitter {
	t.Helper()
	raw, err := os.ReadFile("../../record/chain/actors.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Emitters []actorsEmitter `json:"emitters"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	return table.Emitters
}

// Drift guard: the core's own closed sets (record/chain/actors.json, the signing identities of the test signers) equal the registry a fresh
// database holds. A migration or a table change that adds an emitter on one side only fails here (an earlier-numbered migration included).
func TestTheSeededRegistryAgreesWithTheCoresClosedSets(t *testing.T) {
	var runtime []string
	for _, e := range actorsEmitters(t) {
		if e.Scope == "RUNTIME" && !droppedMock(e.Name) { // actors.json is the core's own set and still lists the mock names (A928 changes the database, not the contract)
			runtime = append(runtime, e.Name)
		}
	}
	slices.Sort(runtime)
	signing := slices.Clone(recordsig.Identities)
	slices.Sort(signing)
	pool := migrated(t)
	for q, want := range map[string][]string{
		`SELECT array_agg(emitter ORDER BY emitter COLLATE "C") FROM emitter_registry`:                         runtime,
		`SELECT array_agg(emitter ORDER BY emitter COLLATE "C") FROM emitter_registry WHERE holds_signing_key`: signing,
	} {
		var got []string
		if err := pool.QueryRow(ctx(t), q).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", q, got, want)
		}
	}
}

const addEmitter = `INSERT INTO emitter_registry (emitter, login_power, holds_signing_key, basis) VALUES ($1, 'record_emitter', $2, 'SYNTHETIC test row')`

// Adding an emitter is data: after one row, with no DDL, its login binds, its key registers and it appends. Without a signing key it
// binds and cannot append.
func TestAddingAnEmitterIsARowAndNoCodeChange(t *testing.T) {
	w := newTenantWorld(t)
	if _, err := w.admin.Exec(ctx(t), addEmitter, "adapter-example", true); err != nil {
		t.Fatalf("add the emitter: %v", err)
	}
	if err := canBind(t, w, 1, "adapter-example"); err != nil {
		t.Fatalf("bind: %v", err)
	}
	w.signers = recordsig.For(t, w.admin, "db", w.signers, "adapter-example")
	pool := w.login(t, "emit_reg_1_"+w.suffix)
	if err := w.signedAppend(t, pool, "ten_a", "adapter-example"); err != nil {
		t.Fatalf("the new emitter could not append: %v", err)
	}
	wantCode(t, w.signedAppend(t, pool, "ten_a", "core-edge"), denied, "the new emitter's login writing as core-edge")

	if _, err := w.admin.Exec(ctx(t), addEmitter, "adapter-unsigned", false); err != nil {
		t.Fatal(err)
	}
	if err := canBind(t, w, 2, "adapter-unsigned"); err != nil {
		t.Fatalf("bind: %v", err)
	}
	_, err := w.admin.Exec(ctx(t), `SELECT key_register('adapter-unsigned', 1, $1)`, synthPublicKey(1))
	wantRefusal(t, err, "23000", "is not an identity that holds a signing key", "a key for an emitter registered without one")
	wantCode(t, w.signedAppend(t, w.login(t, "emit_reg_2_"+w.suffix), "ten_a", "adapter-unsigned"), "NS001", "an emitter without a key appending")
}

// The rules a row must meet, each by its named constraint.
func TestTheRegistryRefusesAMalformedRow(t *testing.T) {
	pool := migrated(t)
	for name, c := range map[string]struct {
		values, constraint string
	}{
		"an upper-case name":                     {`('Core-X', 'record_emitter', false, 'x')`, "emitter_registry_emitter_shape"},
		"a name with an underscore":              {`('mock_ledger', 'record_emitter', false, 'x')`, "emitter_registry_emitter_shape"},
		"a signing name its key ID cannot carry": {`('adapter-v2', 'record_emitter', true, 'x')`, "emitter_registry_signing_name"},
		"a mock that signs (A876)":               {`('mock-payments', 'record_emitter', true, 'x')`, "emitter_registry_mock_never_signs"},
		"a power that does not append":           {`('core-reader', 'record_read', false, 'x')`, "emitter_registry_login_power"},
		"a second emitter for one power":         {`('core-trust-two', 'trust', true, 'x')`, "emitter_registry_power_emitter_key"},
		"a name twice":                           {`('core-edge', 'record_emitter', false, 'x')`, "emitter_registry_pkey"},
		"a blank basis":                          {`('core-x', 'record_emitter', false, '  ')`, "emitter_registry_basis_present"},
	} {
		_, err := pool.Exec(ctx(t), `INSERT INTO emitter_registry (emitter, login_power, holds_signing_key, basis) VALUES `+c.values)
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.ConstraintName != c.constraint {
			t.Errorf("%s: got %v, want constraint %s", name, err, c.constraint)
		}
	}
	var nullable int
	if err := pool.QueryRow(ctx(t), `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'emitter_registry'
		AND (is_nullable = 'YES' OR data_type = 'timestamp without time zone')`).Scan(&nullable); err != nil || nullable != 0 {
		t.Errorf("%d columns are nullable or lack a time zone (%v)", nullable, err)
	}
}

// A row is never changed or removed, by the owner or a superuser either.
func TestTheRegistryIsAppendOnly(t *testing.T) {
	pool := migrated(t)
	for _, stmt := range []string{
		`UPDATE emitter_registry SET holds_signing_key = true WHERE emitter = 'model-service'`,
		`DELETE FROM emitter_registry WHERE emitter = 'model-service'`,
		`TRUNCATE emitter_registry CASCADE`,
		`SET session_replication_role = replica; DELETE FROM emitter_registry WHERE emitter = 'model-service'`,
	} {
		conn, err := pool.Acquire(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		_, err = conn.Conn().PgConn().Exec(ctx(t), stmt).ReadAll()
		_ = conn.Conn().Close(ctx(t)) // the session setting of the last case must not return to the pool
		conn.Release()
		if err == nil {
			t.Errorf("%s was accepted", stmt)
		}
	}
}

// Per-power grants: no power and no runtime role holds any privilege on the registry, save SELECT for record_append, whose definer
// function reads it. Nobody that runs a service can add an emitter.
func TestOnlyTheOwnerCanAddAnEmitter(t *testing.T) {
	pool := migrated(t)
	var owner string
	if err := pool.QueryRow(ctx(t), `SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'emitter_registry'::regclass`).Scan(&owner); err != nil || owner != "noema_migrator" {
		t.Fatalf("owner = %q, %v; want noema_migrator", owner, err)
	}
	for _, role := range append(slices.Clone(runtimeRoles), "evidence_verify", "public") {
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
			var has bool
			if err := pool.QueryRow(ctx(t), `SELECT has_table_privilege($1, 'public.emitter_registry', $2)`, role, priv).Scan(&has); err != nil {
				t.Fatalf("%s %s: %v", role, priv, err)
			}
			if want := role == "record_append" && priv == "SELECT"; has != want {
				t.Errorf("%s has %s = %v, want %v", role, priv, has, want)
			}
		}
	}
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "orchestrator_rw", "record_emitter"} {
		wantCode(t, try(t, pool, role, addEmitter, "adapter-example", true), denied, role+" adding an emitter")
	}
}

// A login cannot be bound to a name the registry does not hold, even by a direct insert that skips provision_emitter_login.
func TestAnEmitterBindingNeedsARegistryRow(t *testing.T) {
	w := newTenantWorld(t)
	_, err := w.admin.Exec(ctx(t), `INSERT INTO tenant_login (login_role, power, tenant_id, emitter) VALUES ('nobody', 'record_emitter', 'ten_a', 'core-unknown')`)
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.ConstraintName != "tenant_login_emitter_registered" {
		t.Fatalf("got %v, want the foreign key tenant_login_emitter_registered", err)
	}
}

func migrationsBelow(t *testing.T, limit int) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		m := migrationNumber.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n < limit {
			b, err := fs.ReadFile(migrations.FS, e.Name())
			if err != nil {
				t.Fatal(err)
			}
			out[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	return out
}

// 0056 fails closed on a database that holds an emitter it does not seed (an identity another migration added): nothing of it is kept.
func TestTheRegistryMigrationRefusesAKeyOfAnEmitterItDoesNotSeed(t *testing.T) {
	pool, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), pool, migrationsBelow(t, 56)); err != nil {
		t.Fatal(err)
	}
	// SYNTHETIC: stands for a migration that added an identity to the function's list and registered its key.
	for _, q := range []string{
		`CREATE OR REPLACE FUNCTION noema_sig.signing_identity(p_identity text) RETURNS boolean LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$ SELECT p_identity = 'core-added' $$`,
		`SELECT key_register('core-added', 1, decode(repeat('ab', 32), 'hex'))`,
	} {
		if _, err := pool.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Migrate(ctx(t), pool, migrations.FS); err == nil || !strings.Contains(err.Error(), "emitter registry: core-added holds a signing key") {
		t.Fatalf("got %v, want the refusal naming core-added", err)
	}
	var kept bool
	if err := pool.QueryRow(ctx(t), `SELECT to_regclass('public.emitter_registry') IS NOT NULL`).Scan(&kept); err != nil || kept {
		t.Fatalf("the table was kept (%v, %v)", kept, err)
	}
}

// An upgraded database keeps its keys and bindings.
func TestAnUpgradedDatabaseKeepsItsKeysAndBindings(t *testing.T) {
	pool, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), pool, migrationsBelow(t, 56)); err != nil {
		t.Fatal(err)
	}
	signers := recordsig.All(t, pool, "db", nil)
	if _, err := pool.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_c', 'C')`); err != nil {
		t.Fatal(err)
	}
	edge := testpg.EmitterLogin(t, pool, dsn, "ten_c", "core-edge")
	if _, err := db.Migrate(ctx(t), pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := &tenantWorld{admin: pool, dsn: dsn, signers: signers}
	if err := w.signedAppend(t, edge, "ten_c", "core-edge"); err != nil {
		t.Fatalf("the login bound before the upgrade could not append after it: %v", err)
	}
}

// A928: no mock is an emitter. Each of the seven names is refused for a login and for a key, with the refusals of any unknown name, and the registry holds none.
func TestNoMockIsAnEmitter(t *testing.T) {
	w := newTenantWorld(t)
	i := 0
	for _, name := range sortedNames() {
		if !droppedMock(name) {
			continue
		}
		i++
		err := canBind(t, w, i, name)
		wantRefusal(t, err, "P0001", "is not a runtime emitter", "a login bound to "+name)
		_, err = w.admin.Exec(ctx(t), `SELECT key_register($1, 1, $2)`, name, synthPublicKey(i))
		wantRefusal(t, err, "23000", "is not an identity that holds a signing key", "a key for "+name)
	}
	if i != 7 {
		t.Fatalf("%d mock names checked, want 7", i)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM emitter_registry WHERE emitter LIKE 'mock%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the registry holds %d mock rows (%v)", n, err)
	}
}
