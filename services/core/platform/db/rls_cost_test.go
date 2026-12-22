package db_test

// PLT-11 (REQ-SEC-004; PERD §47 is the budget and is NOT changed here): the cost of one row-security policy evaluation per statement, on the two statements Execution makes in every
// spend: the kill-switch read of the tenant row (E6 and again in the spend transaction) and an insert into a policy-guarded table (outbox_event). Row security is on, as deployed, or
// switched OFF for every tenant table in this throwaway database only (triggers and constraints stay), and each statement is timed through the clock interface. The test always runs a
// small fixed count and asserts only that the toggle took effect and every statement completed; it asserts no duration, so there is no threshold to move (AGENT-16). For a real
// measurement raise the count: NOEMA_RLS_COST_N=3000 go test -count=1 -v -run TestRowSecurityCostPerStatementIsMeasured ./platform/db. Medians are written to the test log.
// The end-to-end figure, a whole grant execution, is in status/PLT-11.md. All data is SYNTHETIC.

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// costN is the number of timed statements per case: 200 by default, NOEMA_RLS_COST_N to raise it.
func costN(t *testing.T) int {
	t.Helper()
	if v := os.Getenv("NOEMA_RLS_COST_N"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000000 {
			t.Fatalf("NOEMA_RLS_COST_N=%q: want an integer from 1 to 1000000", v)
		}
		return n
	}
	return 200
}

func medianNanos(d []time.Duration) int64 {
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2].Nanoseconds()
}

func timeStatement(t *testing.T, clk clock.Clock, n int, run func(i int) error) []time.Duration {
	t.Helper()
	out := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		start := clk.Now()
		if err := run(i); err != nil {
			t.Fatal(err)
		}
		out = append(out, clk.Now().Sub(start))
	}
	return out
}

func disableRowSecurityEverywhere(t *testing.T, admin *pgxpool.Pool) {
	t.Helper()
	if _, err := admin.Exec(ctx(t), `DO $$ DECLARE t text; BEGIN
		FOR t IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity
		LOOP EXECUTE format('ALTER TABLE public.%I NO FORCE ROW LEVEL SECURITY', t); EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', t); END LOOP; END $$`); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d tables still have row security after the toggle (%v)", left, err)
	}
}

// REQ-SEC-004 (PLT-11): the per-statement cost of the policies, measured; no duration is asserted.
func TestRowSecurityCostPerStatementIsMeasured(t *testing.T) {
	n := costN(t)
	clk := clock.System{}
	for _, rls := range []bool{true, false} {
		mode := map[bool]string{true: "on", false: "off"}[rls]
		admin, dsn := migratedDSN(t)
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_cost', 'C')`); err != nil {
			t.Fatal(err)
		}
		if !rls {
			disableRowSecurityEverywhere(t, admin)
		}
		exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_cost")
		reads := timeStatement(t, clk, n, func(int) error {
			var on bool
			return exec.QueryRow(ctx(t), `SELECT kill_switch FROM tenant WHERE tenant_id = $1`, "ten_cost").Scan(&on)
		})
		inserts := timeStatement(t, clk, n, func(i int) error {
			_, err := exec.Exec(ctx(t), `INSERT INTO outbox_event (outbox_id, tenant_id, topic, payload, created_at) VALUES ($1, 'ten_cost', 'cost.topic', '{}'::jsonb, now())`, fmt.Sprintf("obx_%s_%d", mode, i))
			return err
		})
		t.Logf("row security %-3s: kill-switch read median %d ns, policy-guarded insert median %d ns (n=%d each)", mode, medianNanos(reads), medianNanos(inserts), n)
	}
}
