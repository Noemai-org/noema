package db_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12, INV-17; A1959, Founder decision D5; SYNTHETIC), migration 0123: the whole-tenant switch remembers its last engage, as 0073 gave the
// scoped brake. Every path that engages it stamps the database's clock: the Record verifier's own UPDATE, the control plane's function and a superuser. A repeat leaves it, a clear moves it on, no
// statement moves it by hand, and another tenant's row never changes.

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func tenantEpochWorld(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	return admin, dsn
}

type tenantEpoch struct {
	t     *testing.T
	admin *pgxpool.Pool
}

func (e tenantEpoch) of(tenant string) (at time.Time) {
	e.t.Helper()
	if err := e.admin.QueryRow(ctx(e.t), `SELECT kill_switch_engaged_at FROM tenant WHERE tenant_id = $1`, tenant).Scan(&at); err != nil {
		e.t.Fatal(err)
	}
	return at
}

func (e tenantEpoch) now() (at time.Time) {
	e.t.Helper()
	if err := e.admin.QueryRow(ctx(e.t), `SELECT clock_timestamp()`).Scan(&at); err != nil {
		e.t.Fatal(err)
	}
	return at
}

func TestEveryPathThatEngagesTheTenantSwitchStampsItsEpoch(t *testing.T) { // REQ-EXE-008, INV-03
	admin, dsn := tenantEpochWorld(t)
	e := tenantEpoch{t, admin}
	verifier := testpg.VerifierLogin(t, admin, dsn)
	operator := testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	never := time.Unix(0, 0)
	if at := e.of("ten_a"); !at.Equal(never) {
		t.Fatalf("a tenant whose switch was never on has %v; want the epoch", at)
	}
	set := func(on bool) func() error {
		return func() error {
			var prev bool
			return operator.QueryRow(ctx(t), `SELECT kill_switch_apply_t($1)`, on).Scan(&prev)
		}
	}
	last := never
	for _, p := range []struct {
		name   string
		engage func() error
	}{
		{"the Record verifier's halt", func() error {
			_, err := verifier.Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_a'`)
			return err
		}},
		{"the control plane's function", set(true)},
		{"a superuser", func() error {
			_, err := admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_a'`)
			return err
		}},
	} {
		from := e.now()
		if err := p.engage(); err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		at := e.of("ten_a")
		if at.Before(from) || at.After(e.now()) || !at.After(last) {
			t.Fatalf("%s left the epoch at %v; want the database's clock at the engage (after %v)", p.name, at, from)
		}
		if err := p.engage(); err != nil {
			t.Fatalf("%s, again: %v", p.name, err)
		}
		if again := e.of("ten_a"); !again.Equal(at) {
			t.Fatalf("%s, again: the epoch moved from %v to %v", p.name, at, again)
		}
		clearing := e.now()
		if err := set(false)(); err != nil {
			t.Fatalf("the operator's clear: %v", err)
		}
		after := e.of("ten_a")
		if after.Before(clearing) || after.After(e.now()) {
			t.Fatalf("the clear left the epoch at %v; want the database's clock at the clear (after %v): the stop lasted until then", after, clearing)
		}
		if err := set(false)(); err != nil {
			t.Fatalf("the operator's clear, again: %v", err)
		}
		if again := e.of("ten_a"); !again.Equal(after) {
			t.Fatalf("a repeat of the clear moved the epoch from %v to %v", after, again)
		}
		last = after
	}
	if at := e.of("ten_b"); !at.Equal(never) {
		t.Fatalf("another tenant's epoch moved to %v", at)
	}
}

func TestNoStatementMovesTheTenantEpochByHand(t *testing.T) { // INV-11: not a runtime login, and not a superuser's plain UPDATE either
	admin, dsn := tenantEpochWorld(t)
	e := tenantEpoch{t, admin}
	if _, err := admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_a'`); err != nil {
		t.Fatal(err)
	}
	engaged := e.of("ten_a")
	if _, err := admin.Exec(ctx(t), `UPDATE tenant SET kill_switch = false, kill_switch_engaged_at = 'epoch' WHERE tenant_id = 'ten_a'`); err != nil {
		t.Fatal(err)
	}
	at := e.of("ten_a") // the clear moved the mark forward, to the database's clock, whatever the statement gave
	if !at.After(engaged) || at.After(e.now()) {
		t.Fatalf("a clear that gives the mark a value left it at %v; want the clock at the clear, after %v", at, engaged)
	}
	for _, stmt := range []string{
		`UPDATE tenant SET kill_switch_engaged_at = 'epoch' WHERE tenant_id = 'ten_a'`,
		`UPDATE tenant SET kill_switch = false, kill_switch_engaged_at = 'epoch' WHERE tenant_id = 'ten_a'`,
		`UPDATE tenant SET kill_switch_engaged_at = clock_timestamp() + interval '1 day' WHERE tenant_id = 'ten_a'`,
	} {
		if _, err := admin.Exec(ctx(t), stmt); err != nil {
			t.Fatal(err)
		}
		if got := e.of("ten_a"); !got.Equal(at) {
			t.Fatalf("%s moved the epoch from %v to %v", stmt, at, got)
		}
	}
	for _, group := range []string{"trust_rw", "execution_rw", "outcome_rw"} {
		login := testpg.TenantLogin(t, admin, dsn, group, "ten_a")
		if _, err := login.Exec(ctx(t), `UPDATE tenant SET kill_switch_engaged_at = 'epoch' WHERE tenant_id = 'ten_a'`); err == nil {
			t.Errorf("%s may write the epoch", group)
		}
	}
	if _, err := testpg.VerifierLogin(t, admin, dsn).Exec(ctx(t), `UPDATE tenant SET kill_switch_engaged_at = 'epoch'`); err == nil {
		t.Error("the Record verifier may write the epoch")
	}
}

func TestExecutionReadsItsOwnTenantsEpochAndNoOther(t *testing.T) { // INV-12
	admin, dsn := tenantEpochWorld(t)
	exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	var n int
	if err := exec.QueryRow(ctx(t), `SELECT count(kill_switch_engaged_at) FROM tenant`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the execution login reads %d epochs, %v; want its own tenant's", n, err)
	}
}

func TestASwitchThatIsOnWhenTheMigrationRunsTakesAnEpochThen(t *testing.T) { // INV-03: a stop in force at the upgrade is remembered after its clear
	admin, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrationsBelow(t, 76)); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name, kill_switch) VALUES ('ten_a', 'A', true), ('ten_b', 'B', false)`); err != nil {
		t.Fatal(err)
	}
	e := tenantEpoch{t, admin}
	from := e.now()
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if on, off := e.of("ten_a"), e.of("ten_b"); on.Before(from) || !off.Equal(time.Unix(0, 0)) {
		t.Fatalf("the engaged tenant has %v (the upgrade began at %v) and the other %v; want the upgrade's clock and the epoch", on, from, off)
	}
}
