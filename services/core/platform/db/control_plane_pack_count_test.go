package db_test

// TRU-25 (A1836; REQ-TRU-017, REQ-SEC-004; INV-12): a direct test of migration 0107, the control plane's one read of how many packs its own tenant is bound to, capability_mode_pack_count_t(). It runs in
// the deployment's shape (migrated by the non-superuser migration login, A920), so the function that reads tenant_pack_set works as its owner and not as a superuser. All data is SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const packCountSig = "public.capability_mode_pack_count_t()"

type packCountWorld struct {
	*cfWorld
	mig     *pgxpool.Pool
	adminA  *pgxpool.Pool // the control plane's admin emitter login of ten_a
	adminB  *pgxpool.Pool
	dsn     string
	ownerNm string
}

func newPackCountWorld(t *testing.T) *packCountWorld {
	t.Helper()
	admin, mig, dsn := nonSuperMigrated(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	w := &packCountWorld{cfWorld: &cfWorld{admin: admin}, mig: mig, dsn: dsn}
	w.adminA = testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin")
	w.adminB = testpg.EmitterLogin(t, admin, dsn, "ten_b", "admin")
	if err := mig.QueryRow(ctx(t), `SELECT session_user::text`).Scan(&w.ownerNm); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *packCountWorld) bind(t *testing.T, tenant, ref, hash string) {
	t.Helper()
	if _, err := w.mig.Exec(ctx(t), `SELECT bind_tenant_pack($1, $2, $3, 'en-NG')`, tenant, ref, hash); err != nil {
		t.Fatalf("bind %s %s: %v", tenant, ref, err)
	}
}

func (w *packCountWorld) count(t *testing.T, p *pgxpool.Pool) (int, error) {
	t.Helper()
	var n int
	err := p.QueryRow(ctx(t), `SELECT capability_mode_pack_count_t()`).Scan(&n)
	return n, err
}

// REQ-TRU-017: the count is 0 for a tenant with no pack, 1 after one, 2 after two (A1174: a tenant may be bound to several), and counts bound packs only.
func TestThePackCountIsZeroOneAndTwo(t *testing.T) {
	w := newPackCountWorld(t)
	for i, step := range []struct{ ref, hash string }{{"", ""}, {"va@1", tpHashA}, {"vb@2", tpHashB}} {
		if step.ref != "" {
			w.bind(t, "ten_a", step.ref, step.hash)
		}
		if n, err := w.count(t, w.adminA); err != nil || n != i {
			t.Errorf("after %d packs the count is %d (%v)", i, n, err)
		}
	}
}

// REQ-SEC-004, INV-12: the answer is the login's own tenant's, never another's.
func TestThePackCountIsTheLoginsOwnTenants(t *testing.T) {
	w := newPackCountWorld(t)
	w.bind(t, "ten_a", "va@1", tpHashA)
	w.bind(t, "ten_a", "vb@2", tpHashB)
	if n, err := w.count(t, w.adminB); err != nil || n != 0 {
		t.Errorf("tenant B's login reads %d (%v) while tenant A holds two packs, want 0", n, err)
	}
	w.bind(t, "ten_b", "va@1", tpHashA)
	if n, err := w.count(t, w.adminB); err != nil || n != 1 {
		t.Errorf("tenant B's login reads %d (%v), want its own 1", n, err)
	}
	if n, err := w.count(t, w.adminA); err != nil || n != 2 {
		t.Errorf("tenant A's login reads %d (%v), want its own 2", n, err)
	}
}

// REQ-SEC-004: a login that is not a tenant's control-plane admin login is refused with 42501, whatever it is: Trust, Execution, another emitter of the same tenant, the migration login.
func TestThePackCountRefusesEveryOtherLogin(t *testing.T) {
	w := newPackCountWorld(t)
	w.bind(t, "ten_a", "va@1", tpHashA)
	others := map[string]*pgxpool.Pool{
		"trust":     testpg.TenantLogin(t, w.admin, w.dsn, "trust_rw", "ten_a"),
		"execution": testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", "ten_a"),
		"edge":      testpg.EmitterLogin(t, w.admin, w.dsn, "ten_a", "core-edge"),
	}
	for name, p := range others {
		_, err := w.count(t, p)
		if err == nil || !strings.Contains(err.Error(), "SQLSTATE 42501") {
			t.Errorf("%s login: %v, want 42501", name, err)
		}
	}
}

// REQ-SEC-004: the function is exactly what 0107 says: no argument, one integer, SECURITY DEFINER, STABLE, a pinned search path, owned by the migrating role (never record_append, so the writer role's
// reach is unchanged); EXECUTE for record_emitter only, PUBLIC holds nothing; and no runtime role, record_append included, holds any privilege on tenant_pack_set.
func TestThePackCountsPrivilegesAreExact(t *testing.T) {
	w := newPackCountWorld(t)
	var args int
	var ret, owner, vol string
	var definer bool
	var cfg []string
	if err := w.admin.QueryRow(ctx(t), `SELECT p.pronargs, p.prorettype::regtype::text, p.proowner::regrole::text, p.provolatile::text, p.prosecdef, coalesce(p.proconfig, '{}')
		FROM pg_proc p WHERE p.oid = $1::regprocedure`, packCountSig).Scan(&args, &ret, &owner, &vol, &definer, &cfg); err != nil {
		t.Fatal(err)
	}
	if args != 0 || ret != "integer" || owner != w.ownerNm || vol != "s" || !definer || len(cfg) != 1 || cfg[0] != "search_path=pg_catalog, pg_temp" {
		t.Errorf("function shape: args %d ret %s owner %s (migration login %s) volatility %s definer %v config %v", args, ret, owner, w.ownerNm, vol, definer, cfg)
	}
	assertFunctionACL(t, w.cfWorld, packCountSig, "record_emitter")
	assertTableACL(t, w.cfWorld, "tenant_pack_set", nil)
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM information_schema.role_table_grants WHERE table_name = 'tenant_pack_set' AND grantee <> $1`, w.ownerNm).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d other grantees hold a privilege on tenant_pack_set (%v)", n, err)
	}
}
