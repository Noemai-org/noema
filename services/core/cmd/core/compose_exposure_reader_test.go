package main

// The governed gate's meter read (GW1, A1320; REQ-TRU-014, INV-11, INV-12): over a real, migrated PostgreSQL and the tenant's own trust_rw login. SYNTHETIC data.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestTheExposureReaderReadsTheTenantsOwnMeterAndNoOtherAndNeverGuesses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `SELECT provision_exposure_envelope('ten_a', 'ABC', 1000)`); err != nil {
		t.Fatal(err)
	}
	r := poolExposureReader{Pools: map[string]*pgxpool.Pool{
		"ten_a": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a"),
		"ten_b": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b"),
	}, Timeout: 10 * time.Second}
	if used, limit, declared, err := r.Read(ctx, "ten_a", "ABC"); err != nil || !declared || used != 0 || limit != 1000 {
		t.Fatalf("ten_a: %d %d %v %v", used, limit, declared, err)
	}
	if _, _, declared, err := r.Read(ctx, "ten_b", "ABC"); err != nil || declared {
		t.Fatalf("ten_b has no envelope: declared %v %v", declared, err)
	}
	if _, _, declared, err := r.Read(ctx, "ten_a", "XYZ"); err != nil || declared {
		t.Fatalf("another unit has no envelope: declared %v %v", declared, err)
	}
	if _, _, _, err := r.Read(ctx, "ten_c", "ABC"); !errors.Is(err, ErrGovernedGate) {
		t.Fatalf("a tenant with no login must fail closed: %v", err)
	}
}
