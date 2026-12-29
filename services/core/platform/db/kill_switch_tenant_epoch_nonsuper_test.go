package db_test

// EXE-12 (REQ-EXE-008; INV-03, INV-17; A1959; SYNTHETIC), migration 0221, run by the login the deployment uses (SR on noema#1830, C1): the migration login is not a superuser, and the tenant table
// forces row security (0030), so a plain UPDATE of the tenant table by that login matches no row and says nothing. A tenant that is stopped when the migration runs must still take the clock
// then, or the grants open at that stop come back at its clear. TestASwitchThatIsOnWhenTheMigrationRunsTakesAnEpochThen runs as a superuser, which bypasses row security, and so cannot see it.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestASwitchThatIsOnWhenTheNonSuperuserMigrationLoginRunsTakesAnEpochThen(t *testing.T) { // INV-03
	admin, mig, _ := nonSuperLogin(t)
	if _, err := db.Migrate(ctx(t), mig, migrationsBelow(t, 76)); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name, kill_switch) VALUES ('ten_a', 'A', true), ('ten_b', 'B', false)`); err != nil {
		t.Fatal(err)
	}
	e := tenantEpoch{t, admin}
	from := e.now()
	if _, err := db.Migrate(ctx(t), mig, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if on, off := e.of("ten_a"), e.of("ten_b"); on.Before(from) || !off.Equal(time.Unix(0, 0)) {
		t.Fatalf("the engaged tenant has %v (the upgrade began at %v) and the other %v; want the upgrade's clock and the epoch", on, from, off)
	}
}
