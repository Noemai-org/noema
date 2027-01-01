package db_test

// PGE-02 (REQ-PGE-003, REQ-SEC-004, REQ-AUD-001; INV-12; design v3.4 8.3C): the person origin's store. Its connections, invitations, key bindings and one-use consents are written only by the
// edge's own emitter login (core-edge), each tenant's own rows only, through functions; no other emitter and no power reaches them. The final step is one call: the invitation's use, the key's
// binding and the connection happen together or not at all. A real PostgreSQL. All data is SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

type personWorld struct {
	admin        *pgxpool.Pool
	edgeA, edgeB *pgxpool.Pool
	adminA       *pgxpool.Pool
	trustA       *pgxpool.Pool
}

func newPersonWorld(t *testing.T) *personWorld {
	t.Helper()
	admin, dsn := migratedDSN(t)
	if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'Tenant A'), ('ten_b', 'Tenant B')`); err != nil {
		t.Fatal(err)
	}
	return &personWorld{admin: admin, edgeA: testpg.EmitterLogin(t, admin, dsn, "ten_a", "core-edge"), edgeB: testpg.EmitterLogin(t, admin, dsn, "ten_b", "core-edge"),
		adminA: testpg.EmitterLogin(t, admin, dsn, "ten_a", "admin"), trustA: testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_a")}
}

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func dig(handle string) string {
	h := sha256.Sum256([]byte(handle))
	return hex.EncodeToString(h[:])
}

func (w *personWorld) invite(t *testing.T, tenant, handle string) {
	t.Helper()
	digest := dig(handle)
	if _, err := w.admin.Exec(ctx(t), `SELECT person_invitation_issue_t($1, $2, 'open', '', $3)`, "inv_"+handle, digest, now.Add(time.Hour)); err == nil {
		t.Fatal("the migrating role issued an invitation: only the edge login may")
	}
	pool := w.edgeA
	if tenant == "ten_b" {
		pool = w.edgeB
	}
	if _, err := pool.Exec(ctx(t), `SELECT person_invitation_issue_t($1, $2, 'open', '', $3)`, "inv_"+handle, digest, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, p *pgxpool.Pool, ref, person, key, digest string) error {
	t.Helper()
	_, err := p.Exec(ctx(t), `SELECT person_connection_commit_t($1, $2, 'active', false, 1, '{"look":["a.look.x"]}'::jsonb, '[]'::jsonb, NULL, $3, $4, $5)`, ref, person, key, digest, now)
	return err
}

// INV-12, REQ-SEC-004: only the edge's login reaches the person functions; another emitter, a power and the migrating role are refused by the database.
func TestOnlyTheEdgeLoginReachesThePersonFunctions(t *testing.T) {
	w := newPersonWorld(t)
	for name, p := range map[string]*pgxpool.Pool{"another emitter": w.adminA, "a power": w.trustA, "the migrating role": w.admin} {
		if _, err := p.Exec(ctx(t), `SELECT person_pending_put_t('d1', 'sub_1', '{}'::jsonb, $1)`, now.Add(time.Minute)); err == nil {
			t.Errorf("%s put a consent", name)
		}
		if _, err := p.Exec(ctx(t), `SELECT * FROM person_connections_of_t('rec_1')`); err == nil {
			t.Errorf("%s listed connections", name)
		}
	}
	if _, err := w.edgeA.Exec(ctx(t), `SELECT person_pending_put_t('d1', 'sub_1', '{}'::jsonb, $1)`, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
}

// 8.3A, E54, E57: a consent is taken once, only inside its lifetime, and only by the tenant that stored it.
func TestAConsentIsTakenOnceInItsLifetimeAndOnlyByItsTenant(t *testing.T) {
	w := newPersonWorld(t)
	if _, err := w.edgeA.Exec(ctx(t), `SELECT person_pending_put_t('d1', 'sub_1', '{"k":1}'::jsonb, $1)`, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	take := func(p *pgxpool.Pool, at time.Time) (bool, string) {
		var ok bool
		var body string
		if err := p.QueryRow(ctx(t), `SELECT o_found, o_consent::text FROM person_pending_take_t('d1', $1)`, at).Scan(&ok, &body); err != nil {
			t.Fatal(err)
		}
		return ok, body
	}
	if ok, _ := take(w.edgeB, now); ok {
		t.Fatal("another tenant took the consent")
	}
	if ok, body := take(w.edgeA, now); !ok || !strings.Contains(body, `"k"`) {
		t.Fatalf("the tenant's own take failed: %v %s", ok, body)
	}
	if ok, _ := take(w.edgeA, now); ok {
		t.Fatal("a consent was taken twice")
	}
	if _, err := w.edgeA.Exec(ctx(t), `SELECT person_pending_put_t('d2', 'sub_1', '{}'::jsonb, $1)`, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var ok bool
	var body string
	if err := w.edgeA.QueryRow(ctx(t), `SELECT o_found, o_consent::text FROM person_pending_take_t('d2', $1)`, now.Add(2*time.Minute)).Scan(&ok, &body); err != nil || ok {
		t.Fatalf("an expired consent was taken: %v %v", ok, err)
	}
}

// 8.3C.3, .5, .6: the final step uses the invitation once, binds the key once across tenants, and leaves nothing behind when any part fails.
func TestTheFinalStepIsAtomicAndSingleUse(t *testing.T) {
	w := newPersonWorld(t)
	w.invite(t, "ten_a", "handle-1")
	if err := commit(t, w.edgeA, "cnx_1", "rec_1", "key_1", dig("handle-1")); err != nil {
		t.Fatal(err)
	}
	if err := commit(t, w.edgeA, "cnx_2", "rec_2", "key_2", dig("handle-1")); err == nil {
		t.Fatal("an invitation was used twice")
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM agent_connection WHERE connection_ref = 'cnx_2'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused final step left a connection behind: %d %v", n, err)
	}
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM agent_key_claim WHERE key_thumbprint = 'key_2'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused final step left a key claim behind: %d %v", n, err)
	}
	if err := commit(t, w.edgeB, "cnx_3", "rec_3", "key_1", ""); err == nil {
		t.Fatal("a key bound in one tenant was bound in another")
	}
	var found bool
	var person string
	if err := w.edgeB.QueryRow(ctx(t), `SELECT o_found, o_person FROM person_key_owner_t('key_1')`).Scan(&found, &person); err != nil || !found || person != "" {
		t.Fatalf("another tenant's key must read as bound with no name: %v %q %v", found, person, err)
	}
	if err := w.edgeA.QueryRow(ctx(t), `SELECT o_found, o_person FROM person_key_owner_t('key_1')`).Scan(&found, &person); err != nil || !found || person != "rec_1" {
		t.Fatalf("the tenant's own key owner: %v %q %v", found, person, err)
	}
}

// E26, 8.6: a connection is listed for its person in its own tenant only, and a change is applied only to the version the page read.
func TestConnectionsAreListedForTheirPersonOnlyAndChangedOnlyAtTheVersionRead(t *testing.T) {
	w := newPersonWorld(t)
	if err := commit(t, w.edgeA, "cnx_1", "rec_1", "key_1", ""); err != nil {
		t.Fatal(err)
	}
	count := func(p *pgxpool.Pool, person string) int {
		rows, err := p.Query(ctx(t), `SELECT * FROM person_connections_of_t($1)`, person)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			n++
		}
		return n
	}
	if count(w.edgeA, "rec_1") != 1 || count(w.edgeA, "rec_2") != 0 || count(w.edgeB, "rec_1") != 0 {
		t.Fatal("a connection is listed for the wrong person or tenant")
	}
	save := func(p *pgxpool.Pool, expected int) bool {
		var ok bool
		if err := p.QueryRow(ctx(t), `SELECT person_connection_save_t('cnx_1', $1, 'paused_by_you', true, '{}'::jsonb, '[]'::jsonb, NULL)`, expected).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if save(w.edgeB, 1) {
		t.Fatal("another tenant changed a connection")
	}
	if !save(w.edgeA, 1) {
		t.Fatal("the tenant's own change failed")
	}
	if save(w.edgeA, 1) {
		t.Fatal("a change was applied to a version that had moved on")
	}
}
