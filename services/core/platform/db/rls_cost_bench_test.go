package db_test

// PLT-11 (REQ-SEC-004; PERD §47 is the budget and is NOT changed here): the cost of one row-security policy evaluation per statement, on the two statements Execution makes in
// every spend: the kill-switch read of the tenant row (E6 and again in the spend transaction) and an insert into a policy-guarded table (outbox_event). Row security is on, or switched
// OFF for every tenant table in this throwaway database only (triggers and constraints stay). No threshold is asserted. Run:
//
//	cd services/core && go test -run '^$' -bench BenchmarkStatementRowSecurity -benchtime 3000x -count 5 ./platform/db
//
// The end-to-end figure (a whole grant execution) is execution/ledger BenchmarkExecuteGrantRowSecurity. All data is SYNTHETIC.

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func BenchmarkStatementRowSecurity(b *testing.B) {
	for _, rls := range []bool{true, false} {
		mode := "Off"
		if rls {
			mode = "On"
		}
		b.Run(mode, func(b *testing.B) {
			admin, dsn := testpg.NewMigratedDatabase(b, "all-migrations", func(c context.Context, pool *pgxpool.Pool) error {
				_, err := db.Migrate(c, pool, migrations.FS)
				return err
			})
			c := context.Background()
			if _, err := admin.Exec(c, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_bench', 'B')`); err != nil {
				b.Fatal(err)
			}
			if !rls {
				if _, err := admin.Exec(c, `DO $$ DECLARE t text; BEGIN
					FOR t IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity
					LOOP EXECUTE format('ALTER TABLE public.%I NO FORCE ROW LEVEL SECURITY', t); EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', t); END LOOP; END $$`); err != nil {
					b.Fatal(err)
				}
			}
			exec := testpg.TenantLogin(b, admin, dsn, "execution_rw", "ten_bench")
			b.Run("KillSwitchRead", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					var on bool
					if err := exec.QueryRow(c, `SELECT kill_switch FROM tenant WHERE tenant_id = $1`, "ten_bench").Scan(&on); err != nil {
						b.Fatal(err)
					}
				}
			})
			seq := 0
			b.Run("PolicyGuardedInsert", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					seq++
					if _, err := exec.Exec(c, `INSERT INTO outbox_event (outbox_id, tenant_id, topic, payload, created_at) VALUES ($1, 'ten_bench', 'bench.topic', '{}'::jsonb, now())`, fmt.Sprintf("obx_%s_%d", mode, seq)); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
