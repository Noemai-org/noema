package tripwire_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestMain(m *testing.M) { testpg.Main(m) }

// EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; A835, A866, A1002; SYNTHETIC tenants): the tripwire engages through the execution login of its own tenant and the engage-only function of migration 0074 (first numbered 0057, then 0075; A1983).
// It has no way to clear, and a tenant-wide scope is not engaged here: the whole tenant is the Record verifier's (A828.5), and the execution login has no path to it.

func scopeWorld(t *testing.T) (execA tripwire.Querier, adminRead func(kind, key string) (engaged bool, by string, err error)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	exec := testpg.TenantLogin(t, admin, dsn, "execution_rw", "ten_a")
	return exec, func(kind, key string) (bool, string, error) {
		var engaged bool
		var by string
		err := admin.QueryRow(ctx, `SELECT engaged, changed_by FROM kill_switch_scope WHERE tenant_id = 'ten_a' AND scope_kind = $1 AND scope_key = $2`, kind, key).Scan(&engaged, &by)
		return engaged, by, err
	}
}

func TestThePGEngagerEngagesACapabilityScopeAndLearnsThePreviousState(t *testing.T) { // REQ-EXE-008
	q, read := scopeWorld(t)
	e := &tripwire.PGEngager{Q: q, Timeout: 5 * time.Second}
	sc := brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}
	if prev, err := e.Engage(context.Background(), "ten_a", sc); err != nil || prev {
		t.Fatalf("first engage: previous %v, %v; want false", prev, err)
	}
	if prev, err := e.Engage(context.Background(), "ten_a", sc); err != nil || !prev {
		t.Fatalf("second engage: previous %v, %v; want true", prev, err)
	}
	engaged, by, err := read("CAPABILITY", "x.cap.alpha")
	if err != nil || !engaged || !strings.HasPrefix(by, "execution_rw__ten_a_") {
		t.Fatalf("row: engaged %v, by %q, %v", engaged, by, err)
	}
}

func TestThePGEngagerRefusesTheWholeTenantAndABadScopeBeforeTheDatabase(t *testing.T) { // A828.5, INV-03
	e := &tripwire.PGEngager{Q: nil, Timeout: time.Second}
	if _, err := e.Engage(context.Background(), "ten_a", brake.Scope{Kind: brake.Tenant}); !errors.Is(err, tripwire.ErrTenantScope) {
		t.Fatalf("tenant scope: %v", err)
	}
	if _, err := e.Engage(context.Background(), "ten_a", brake.Scope{Kind: brake.Capability, Key: "Not A Key"}); !errors.Is(err, brake.ErrScope) {
		t.Fatalf("bad scope: %v", err)
	}
}

func TestThePGEngagerNeedsItsQuerierAndATimeout(t *testing.T) { // AGENTS section 7: a deadline on every call
	sc := brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}
	if _, err := (&tripwire.PGEngager{Timeout: time.Second}).Engage(context.Background(), "ten_a", sc); !errors.Is(err, tripwire.ErrEngagerConfig) {
		t.Fatalf("no querier: %v", err)
	}
	q, _ := scopeWorld(t)
	if _, err := (&tripwire.PGEngager{Q: q}).Engage(context.Background(), "ten_a", sc); !errors.Is(err, tripwire.ErrEngagerConfig) {
		t.Fatalf("no timeout: %v", err)
	}
}

func TestAnEngageThroughTheEngagerLeavesTheOtherTenantAlone(t *testing.T) { // REQ-SEC-004
	q, read := scopeWorld(t)
	e := &tripwire.PGEngager{Q: q, Timeout: 5 * time.Second}
	if _, err := e.Engage(context.Background(), "ten_a", brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := read("CAPABILITY", "x.cap.beta"); err == nil {
		t.Fatal("a scope that was not engaged has a row")
	}
}

// REQ-SEC-004, INV-11: the login says whose scope is engaged, and the call says whose firing it is. When they are not one tenant (an engager composed over another tenant's login), or no tenant is
// named, nothing is engaged.
func TestAnEngageThroughAnotherTenantsLoginIsRefusedAndEngagesNothing(t *testing.T) {
	q, read := scopeWorld(t) // the login of ten_a
	e := &tripwire.PGEngager{Q: q, Timeout: 5 * time.Second}
	sc := brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}
	for _, tenant := range []string{"ten_b", ""} {
		if _, err := e.Engage(context.Background(), tenant, sc); !errors.Is(err, tripwire.ErrTenant) {
			t.Errorf("an engage for %q over the login of ten_a: %v; want ErrTenant", tenant, err)
		}
	}
	if engaged, _, err := read("CAPABILITY", "x.cap.alpha"); err == nil {
		t.Fatalf("the login's own tenant has a row (engaged %v)", engaged)
	}
}
