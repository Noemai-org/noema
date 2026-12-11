package main

// TRU-19, N16 (REQ-TRU-016; INV-12, INV-14): the database reader of the tenant's pack bindings. DB-backed: needs pgsodium, so it runs in CI only. Tenants and digests are SYNTHETIC.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	digestOne = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	digestTwo = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// migratedDatabase is a database with every migration applied, as the core's own login finds it: the tests read through the schema the deployment has (the function of 0054 and the grants of
// the runtime logins), never a table that is not there.
func migratedDatabase(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return admin, dsn
}

func packBindingsWorld(t *testing.T) (pgPackBindings, pgPackBindings) {
	t.Helper()
	admin, dsn := migratedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, id := range []string{"ten_a", "ten_b"} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range [][3]string{{"ten_a", "fintech@2", digestTwo}, {"ten_a", "acct@1", digestOne}, {"ten_b", "fintech@1", digestOne}} {
		if _, err := admin.Exec(ctx, `SELECT bind_tenant_pack($1, $2, $3)`, r[0], r[1], r[2]); err != nil {
			t.Fatal(err)
		}
	}
	return pgPackBindings{db: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")}, pgPackBindings{db: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_b")}
}

func ctxT(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestTheBindingsOfATenantAreReadInRefOrderWithTheirDigests(t *testing.T) { // REQ-TRU-016
	a, _ := packBindingsWorld(t)
	got, err := a.Bindings(ctxT(t), "ten_a")
	want := []packset.Binding{{Ref: "acct@1", ManifestSHA256: digestOne}, {Ref: "fintech@2", ManifestSHA256: digestTwo}}
	if err != nil || len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("bindings %+v, %v; want %+v", got, err, want)
	}
}

func TestATenantWithNoBindingGetsNoneAndNoError(t *testing.T) { // REQ-TRU-016
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(ctxT(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_c', 'ten_c')`); err != nil {
		t.Fatal(err)
	}
	r := pgPackBindings{db: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_c")}
	if got, err := r.Bindings(ctxT(t), "ten_c"); err != nil || len(got) != 0 {
		t.Fatalf("bindings %+v, %v; want none", got, err)
	}
}

// The tenant is the login's, never the argument (A920, SR's P1 on noema#1165): a login asked for another tenant's set gets its own and never the other's.
func TestALoginSeesItsOwnTenantsBindingsAndNeverAnothersEvenWhenAskedForIt(t *testing.T) { // INV-12
	a, b := packBindingsWorld(t)
	got, err := a.Bindings(ctxT(t), "ten_b")
	if err != nil || len(got) != 2 || got[0].Ref != "acct@1" || got[1].Ref != "fintech@2" {
		t.Fatalf("ten_a's login asked for ten_b: %+v, %v; want ten_a's own two bindings, none of ten_b's", got, err)
	}
	if got, err := b.Bindings(ctxT(t), "ten_b"); err != nil || len(got) != 1 || got[0].Ref != "fintech@1" {
		t.Fatalf("ten_b's own: %+v, %v", got, err)
	}
}

func TestAReadFailureIsAFixedTextThatNamesNoSQLOrValue(t *testing.T) { // AGENT-13
	a, _ := packBindingsWorld(t)
	ctx, cancel := context.WithCancel(ctxT(t))
	cancel()
	_, err := a.Bindings(ctx, "ten_a")
	if err == nil || strings.Contains(err.Error(), "tenant_pack_set") || strings.Contains(err.Error(), "SELECT") || strings.Contains(err.Error(), "ten_a") {
		t.Fatalf("err %v; want a failure whose text names no table, statement or tenant", err)
	}
}

// A1174, migration 0065: bind_tenant_pack takes the tenant's locale, the read returns it, and a tenant carries one locale. A binding made with three arguments carries none.
func TestABindingCarriesTheTenantsLocaleAndTheReadReturnsIt(t *testing.T) { // REQ-TRU-016, REQ-CTX
	admin, dsn := migratedDatabase(t)
	for _, id := range []string{"ten_l", "ten_n"} {
		if _, err := admin.Exec(ctxT(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range [][4]string{{"ten_l", "fintech@1", digestOne, "yo"}, {"ten_l", "acct@1", digestTwo, "yo"}} {
		if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack($1, $2, $3, $4)`, r[0], r[1], r[2], r[3]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack('ten_n', 'fintech@1', $1)`, digestOne); err != nil {
		t.Fatal(err)
	}
	l := pgPackBindings{db: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_l")}
	got, err := l.Bindings(ctxT(t), "ten_l")
	want := []packset.Binding{{Ref: "acct@1", ManifestSHA256: digestTwo, Locale: "yo"}, {Ref: "fintech@1", ManifestSHA256: digestOne, Locale: "yo"}}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("bindings %+v, %v; want %+v", got, err, want)
	}
	n := pgPackBindings{db: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_n")}
	if got, err := n.Bindings(ctxT(t), "ten_n"); err != nil || len(got) != 1 || got[0].Locale != "" {
		t.Fatalf("a binding made with no locale: %+v, %v; want none", got, err)
	}
}

// A tenant carries one locale, and a locale is a language code: the function refuses a second locale for a tenant and a malformed one, and writes nothing.
func TestBindTenantPackRefusesASecondLocaleAndAMalformedOne(t *testing.T) { // REQ-TRU-016
	admin, _ := migratedDatabase(t)
	if _, err := admin.Exec(ctxT(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_l', 'ten_l')`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack('ten_l', 'fintech@1', $1, 'yo')`, digestOne); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][3]string{{"acct@1", digestTwo, "ha"}, {"acct@1", digestTwo, "EN"}, {"acct@1", digestTwo, "en_NG"}} {
		if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack('ten_l', $1, $2, $3)`, c[0], c[1], c[2]); err == nil {
			t.Errorf("locale %q: bound; want refused", c[2])
		}
	}
	var n int
	if err := admin.QueryRow(ctxT(t), `SELECT count(*) FROM tenant_pack_set WHERE tenant_id = 'ten_l'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d rows (%v); want the one first binding", n, err)
	}
}

// A1212, migration 0065: the only bind_tenant_pack takes the locale. The three-argument form of 0054 is dropped, and a locale is never NULL or empty, so no binding is made without one.
func TestOnlyTheFourArgumentBindExistsAndItRefusesNoLocale(t *testing.T) { // REQ-TRU-016, REQ-CTX
	admin, _ := migratedDatabase(t)
	if _, err := admin.Exec(ctxT(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_l', 'ten_l')`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack('ten_l', 'fintech@1', $1)`, digestOne); err == nil {
		t.Error("the three-argument bind_tenant_pack still binds a pack with no locale")
	}
	var n int
	if err := admin.QueryRow(ctxT(t), `SELECT count(*) FROM pg_proc WHERE proname = 'bind_tenant_pack'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d bind_tenant_pack functions (%v); want the one of four arguments", n, err)
	}
	for _, locale := range []*string{nil, textPtr("")} {
		if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack('ten_l', 'fintech@1', $1, $2)`, digestOne, locale); err == nil {
			t.Errorf("a binding with locale %v was made", locale)
		}
	}
	if err := admin.QueryRow(ctxT(t), `SELECT count(*) FROM tenant_pack_set WHERE tenant_id = 'ten_l'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows (%v); want none", n, err)
	}
}

func textPtr(s string) *string { return &s }

// A tenant carries one locale: a second locale is refused whichever of the two is bound first, a second pack in the same locale binds, and only the first binding is written on a refusal.
func TestASecondLocaleForATenantIsRefusedInEitherBindOrder(t *testing.T) { // REQ-TRU-016, REQ-CTX
	admin, _ := migratedDatabase(t)
	for _, id := range []string{"ten_x", "ten_y"} {
		if _, err := admin.Exec(ctxT(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	for tenant, order := range map[string][2]string{"ten_x": {"yo", "ha"}, "ten_y": {"ha", "yo"}} {
		if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack($1, 'fintech@1', $2, $3)`, tenant, digestOne, order[0]); err != nil {
			t.Fatalf("%s: the first bind: %v", tenant, err)
		}
		if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack($1, 'acct@1', $2, $3)`, tenant, digestTwo, order[1]); err == nil {
			t.Errorf("%s: a second locale %q after %q was bound", tenant, order[1], order[0])
		}
		if _, err := admin.Exec(ctxT(t), `SELECT bind_tenant_pack($1, 'acct@1', $2, $3)`, tenant, digestTwo, order[0]); err != nil {
			t.Errorf("%s: a second pack in the same locale %q was refused: %v", tenant, order[0], err)
		}
		var got string
		if err := admin.QueryRow(ctxT(t), `SELECT string_agg(DISTINCT locale, ',') || '/' || count(*) FROM tenant_pack_set WHERE tenant_id = $1`, tenant).Scan(&got); err != nil || got != order[0]+"/2" {
			t.Errorf("%s: rows %q (%v); want %q", tenant, got, err, order[0]+"/2")
		}
	}
}
