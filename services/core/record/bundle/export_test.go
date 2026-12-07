package bundle_test

// REC-12 (N8, A830): the exporter reads one tenant's Record under the verification login, refuses a chain that does not verify, and writes the bundle
// and the public key set that Verify takes. Real PostgreSQL; the tampering is done by the administrator with the immutability trigger off. SYNTHETIC
// data only (AGENT-25).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

type world struct {
	admin *pgxpool.Pool
	ver   *pgxpool.Pool
	pools map[string]*pgxpool.Pool
	app   *chain.Appender
}

func newWorld(t *testing.T, tenants ...string) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	pools := map[string]*pgxpool.Pool{}
	for _, id := range tenants {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, $1)`, id); err != nil {
			t.Fatal(err)
		}
		pools[id] = testpg.TenantLogin(t, admin, dsn, "execution_rw", id)
	}
	clk := clock.NewManual(time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC))
	return &world{admin: admin, pools: pools, ver: testpg.VerifierLogin(t, admin, dsn),
		app: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "bundle", nil)}}
}

func (w *world) appendN(t *testing.T, tenant string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		tx, err := w.pools[tenant].Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		_, err = w.app.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution",
			EventType: "GRANT_SPENT", ObjectRef: fmt.Sprintf("grt_%04d", i), Payload: map[string]any{"n": i}})
		if err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatalf("append: %v", err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
}

func (w *world) tamper(t *testing.T, sql string) {
	t.Helper()
	conn, err := w.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx(t), sql); err != nil {
		t.Fatalf("tamper: %v", err)
	}
}

// REQ-AUD-007: what the Record exports verifies offline, from the bundle and the key set alone, and covers the tenant's whole chain.
func TestAnExportedBundleVerifiesOffline(t *testing.T) {
	w := newWorld(t, "ten_aa", "ten_bb")
	w.appendN(t, "ten_aa", 4)
	w.appendN(t, "ten_bb", 2)
	b, k, err := bundle.Export(ctx(t), w.ver, "ten_aa")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	res, err := bundle.Verify(b, k)
	if err != nil || res.TenantID != "ten_aa" || res.Events != 4 {
		t.Fatalf("Verify = %+v, %v; want ten_aa with 4 events", res, err)
	}
	if bytes.Contains(b, []byte("ten_bb")) || bytes.Contains(k, []byte("ten_bb")) {
		t.Fatal("the bundle of ten_aa names another tenant")
	}
}

// INV-21: the export is a pure function of the Record; two exports are the same bytes.
func TestTwoExportsAreTheSameBytes(t *testing.T) {
	w := newWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 3)
	b1, k1, err1 := bundle.Export(ctx(t), w.ver, "ten_aa")
	b2, k2, err2 := bundle.Export(ctx(t), w.ver, "ten_aa")
	if err1 != nil || err2 != nil || !bytes.Equal(b1, b2) || !bytes.Equal(k1, k2) {
		t.Fatalf("exports differ or failed: %v %v", err1, err2)
	}
}

// INV-11: a chain that does not verify is not exported, whatever the break.
func TestAChainThatDoesNotVerifyIsNotExported(t *testing.T) {
	cases := map[string]string{
		"an edited hash":        `UPDATE record_event SET hash = 'sha256:` + fmt.Sprintf("%064d", 0) + `' WHERE tenant_id = 'ten_aa' AND seq = 2`,
		"a changed signature":   `UPDATE record_event SET sig_value = repeat('0', 128) WHERE tenant_id = 'ten_aa' AND seq = 2`,
		"newest events dropped": `DELETE FROM record_event WHERE tenant_id = 'ten_aa' AND seq = 4`,
		"the head row removed":  `DELETE FROM record_chain_head WHERE tenant_id = 'ten_aa'`,
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			w.appendN(t, "ten_aa", 4)
			w.tamper(t, sql)
			b, k, err := bundle.Export(ctx(t), w.ver, "ten_aa")
			if !errors.Is(err, bundle.ErrIntegrity) {
				t.Fatalf("Export error = %v, want ErrIntegrity", err)
			}
			if b != nil || k != nil {
				t.Fatal("something was exported from a broken chain")
			}
		})
	}
}

// D5: the key set carries the state of each key, so a retired key still verifies and a revoked key's later events are reported offline too.
func TestTheKeySetCarriesTheKeyState(t *testing.T) {
	w := newWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 3)
	if _, err := w.admin.Exec(ctx(t), `SELECT key_retire('core-execution.ed25519.1')`); err != nil {
		t.Fatal(err)
	}
	b, k, err := bundle.Export(ctx(t), w.ver, "ten_aa")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	var ks bundle.KeySet
	if err := json.Unmarshal(k, &ks); err != nil || len(ks.Keys) != 1 || ks.Keys[0].Status != "RETIRED" || ks.Keys[0].KeyID != "core-execution.ed25519.1" {
		t.Fatalf("key set = %+v, %v; want the retired core-execution key", ks, err)
	}
	if _, err := bundle.Verify(b, k); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// A bundle altered after the export fails offline.
func TestAnExportAlteredAfterwardsFails(t *testing.T) {
	w := newWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 3)
	b, k, err := bundle.Export(ctx(t), w.ver, "ten_aa")
	if err != nil {
		t.Fatal(err)
	}
	altered := bytes.Replace(b, []byte("grt_0002"), []byte("grt_0009"), -1)
	if bytes.Equal(altered, b) {
		t.Fatal("the export does not contain the object reference to alter")
	}
	if _, err := bundle.Verify(altered, k); err == nil {
		t.Fatal("an altered bundle verified")
	}
}

// A tenant of the wrong shape is refused before any read.
func TestExportRefusesATenantOfTheWrongShape(t *testing.T) {
	w := newWorld(t, "ten_aa")
	if _, _, err := bundle.Export(ctx(t), w.ver, "x'; DROP TABLE tenant; --"); err == nil {
		t.Fatal("a malformed tenant id was accepted")
	}
}
