package db_test

// ING-01 release 2 (design v4.3 §5.3 "Replay: each nonce works once per key, and is remembered for longer than the signature can live"; A2068, A2248; REQ-SEC-004; INV-12):
// the Postgres nonce memory behind edge/proposalsig's Verifier. agent_request_nonce_claim_t(key, nonce, until) claims one (tenant, key, nonce) once. The tenant comes from the
// login, never from an argument; only the edge's own emitter login may claim; no role reads or changes the table directly. Every value is SYNTHETIC.

import (
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const (
	nonceKey = "agk_01JSYNTHETICKEY000000000"
	nonceA   = "c3ludGhldGljLW5vbmNlLTAwMDAwMQ" // SYNTHETIC, 30 base64url characters
)

func nonceUntil() time.Time { return time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC) } // SYNTHETIC

func edgeLogin(t *testing.T, w *tenantWorld, tenant string) string {
	t.Helper()
	login := "emit_edge_" + tenant + "_" + w.suffix
	createEmitterRole(t, w, login, "record_emitter")
	if _, err := w.admin.Exec(ctx(t), `SELECT provision_emitter_login($1, $2, 'core-edge')`, login, tenant); err != nil {
		t.Fatal(err)
	}
	return login
}

func claimAs(t *testing.T, w *tenantWorld, login string, key, nonce, until any) (bool, error) {
	t.Helper()
	var ok bool
	err := w.login(t, login).QueryRow(ctx(t), `SELECT agent_request_nonce_claim_t($1, $2, $3)`, key, nonce, until).Scan(&ok)
	return ok, err
}

func TestTheEdgeClaimsEachNonceOncePerKeyInItsTenant(t *testing.T) {
	w := newTenantWorld(t)
	a, b := edgeLogin(t, w, "ten_a"), edgeLogin(t, w, "ten_b")
	if ok, err := claimAs(t, w, a, nonceKey, nonceA, nonceUntil()); err != nil || !ok {
		t.Fatalf("the first claim = %v, %v; want true", ok, err)
	}
	if ok, err := claimAs(t, w, a, nonceKey, nonceA, nonceUntil()); err != nil || ok {
		t.Fatalf("the second claim of the same key and nonce = %v, %v; want false (a replay)", ok, err)
	}
	if ok, err := claimAs(t, w, a, nonceKey, nonceA, nonceUntil().Add(time.Hour)); err != nil || ok {
		t.Fatalf("a claim with a later hold of a pair already held = %v, %v; want false", ok, err)
	}
	if ok, err := claimAs(t, w, a, nonceKey+"X", nonceA, nonceUntil()); err != nil || !ok {
		t.Fatalf("the same nonce under another key = %v, %v; want true (once per key)", ok, err)
	}
	if ok, err := claimAs(t, w, b, nonceKey, nonceA, nonceUntil()); err != nil || !ok {
		t.Fatalf("another tenant's claim = %v, %v; want true (the tenant comes from the login)", ok, err)
	}
	var rows int
	var tenants string
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*), string_agg(DISTINCT tenant_id, ',' ORDER BY tenant_id) FROM agent_request_nonce`).Scan(&rows, &tenants); err != nil ||
		rows != 3 || tenants != "ten_a,ten_b" {
		t.Fatalf("the table holds %d rows of %q (%v); want 3 rows of ten_a and ten_b", rows, tenants, err)
	}
	var held time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT held_until FROM agent_request_nonce WHERE tenant_id = 'ten_a' AND key_id = $1 AND nonce = $2`, nonceKey, nonceA).Scan(&held); err != nil ||
		!held.Equal(nonceUntil()) {
		t.Fatalf("held_until = %v (%v); want the first claim's %v, never moved by a later claim", held, err, nonceUntil())
	}
}

func TestOnlyTheEdgeEmitterLoginMayClaim(t *testing.T) {
	w := newTenantWorld(t)
	other := "emit_rec_" + w.suffix
	createEmitterRole(t, w, other, "record_emitter")
	if _, err := w.admin.Exec(ctx(t), `SELECT provision_emitter_login($1, 'ten_a', 'core-record')`, other); err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{other, w.name("execution_rw", "ten_a"), w.name("record_read", "ten_a"), w.name("execution_rw", "unmapped")} {
		_, err := claimAs(t, w, login, nonceKey, nonceA, nonceUntil())
		wantCode(t, err, denied, login+" claiming a nonce")
	}
}

func TestAClaimWithoutAKeyANonceOrAHoldIsRefused(t *testing.T) {
	w := newTenantWorld(t)
	a := edgeLogin(t, w, "ten_a")
	for name, args := range map[string][3]any{
		"no key":   {"", nonceA, nonceUntil()},
		"no nonce": {nonceKey, "", nonceUntil()},
		"null key": {nil, nonceA, nonceUntil()},
		"no hold":  {nonceKey, nonceA, nil},
	} {
		_, err := claimAs(t, w, a, args[0], args[1], args[2])
		wantCode(t, err, "22004", name)
	}
}

func TestNoRoleReachesTheNonceTableDirectly(t *testing.T) {
	w := newTenantWorld(t)
	a := edgeLogin(t, w, "ten_a")
	if _, err := claimAs(t, w, a, nonceKey, nonceA, nonceUntil()); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SELECT count(*) FROM agent_request_nonce`, `DELETE FROM agent_request_nonce`, `UPDATE agent_request_nonce SET held_until = now()`,
		`INSERT INTO agent_request_nonce (tenant_id, key_id, nonce, held_until) VALUES ('ten_a', 'k', 'n', now())`} {
		_, err := w.login(t, a).Exec(ctx(t), q)
		wantCode(t, err, denied, "the edge login running "+q)
	}
}

// SR2 on #1902 (REQ-SEC-004, A920): Compose migrates as noema_migrator, not a superuser, so that login owns the table and the claim function, and the forced row security
// applies inside the function. INSERT ... ON CONFLICT reads the conflicting row, so the row must pass a SELECT policy as well as the INSERT one. On a database the
// non-superuser login migrated, the edge's first claim is true and its second is false. Every value is SYNTHETIC.
func TestTheEdgeClaimsOnADatabaseTheNonSuperuserMigrationLoginMigrated(t *testing.T) {
	admin, _, dsn := nonSuperMigrated(t)
	qualTenants(t, admin, "ten_a", "ten_b")
	a, b := testpg.EmitterLogin(t, admin, dsn, "ten_a", "core-edge"), testpg.EmitterLogin(t, admin, dsn, "ten_b", "core-edge")
	claim := func(p *pgxpool.Pool) (bool, error) {
		var ok bool
		err := p.QueryRow(ctx(t), `SELECT agent_request_nonce_claim_t($1, $2, $3)`, nonceKey, nonceA, nonceUntil()).Scan(&ok)
		return ok, err
	}
	if ok, err := claim(a); err != nil || !ok {
		t.Fatalf("the first claim = %v, %v; want true", ok, err)
	}
	if ok, err := claim(a); err != nil || ok {
		t.Fatalf("the second claim of the same key and nonce = %v, %v; want false (a replay)", ok, err)
	}
	if ok, err := claim(b); err != nil || !ok {
		t.Fatalf("another tenant's claim of the same pair = %v, %v; want true: the read policy admits only the login's own tenant", ok, err)
	}
	if ok, err := claim(b); err != nil || ok {
		t.Fatalf("that tenant's second claim = %v, %v; want false", ok, err)
	}
}

// Codex on #1902: claims of one pair made at the same moment, by the same tenant's edge on separate connections, end with exactly one first claim and every other
// a replay; the primary key decides, not the order the calls arrive in. Another tenant's identical claims, at the same moment, are their own pair. REQ-SEC-004.
func TestConcurrentClaimsOfOnePairMakeExactlyOneFirstClaim(t *testing.T) {
	const copies = 16
	w := newTenantWorld(t)
	logins := map[string]*pgxpool.Pool{"ten_a": w.login(t, edgeLogin(t, w, "ten_a")), "ten_b": w.login(t, edgeLogin(t, w, "ten_b"))}
	c := ctx(t)
	type result struct {
		tenant string
		ok     bool
		err    error
	}
	results := make(chan result, 2*copies)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for tenant, pool := range logins {
		for i := 0; i < copies; i++ {
			wg.Add(1)
			go func(tenant string, pool *pgxpool.Pool) {
				defer wg.Done()
				<-start
				var ok bool
				err := pool.QueryRow(c, `SELECT agent_request_nonce_claim_t($1, $2, $3)`, nonceKey, nonceA, nonceUntil()).Scan(&ok)
				results <- result{tenant, ok, err}
			}(tenant, pool)
		}
	}
	close(start)
	wg.Wait()
	close(results)
	first := map[string]int{}
	for r := range results {
		if r.err != nil {
			t.Fatalf("a concurrent claim for %s failed: %v; every claim must answer first or replay", r.tenant, r.err)
		}
		if r.ok {
			first[r.tenant]++
		}
	}
	if first["ten_a"] != 1 || first["ten_b"] != 1 {
		t.Fatalf("first claims per tenant = %v; want exactly one for each of ten_a and ten_b among %d copies each", first, copies)
	}
	var rows int
	if err := w.admin.QueryRow(c, `SELECT count(*) FROM agent_request_nonce WHERE key_id = $1 AND nonce = $2`, nonceKey, nonceA).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("the table holds %d rows of the pair (%v); want 2, one for each tenant", rows, err)
	}
}
