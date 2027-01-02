package heldstore_test

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-11, INV-12; AGENT-16): Trust's own store of holds, on a real PostgreSQL with every migration. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/held/heldstore"
)

func TestMain(m *testing.M) { testpg.Main(m) }

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

var t0 = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func world(t *testing.T) (a, b *pgxpool.Pool) {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
	}
	return testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_aa"), testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_bb")
}

func hold(ref, inv, dec string) held.Hold {
	return held.Hold{Ref: ref, InvestigationID: inv, CorrelationID: "corr_one", DecisionID: dec, IntentHash: "sha256:" + strings.Repeat("ab", 32), RequestedBy: "usr_requester",
		State: held.NotSent, ReasonCode: "identity_unreachable", Reason: "The identity source could not be reached.", ReleaseCondition: "The identity source answers again.",
		ActionText: "Change the delivery address", TargetMasked: "Account ending ****", Evidence: []held.Fact{{Label: "Source", Value: "identity"}}, PolicyVersion: "synth_policy@1.0",
		CreatedAt: t0, NotAfter: t0.Add(24 * time.Hour)}
}

func open(t *testing.T, p *pgxpool.Pool, tenant string, h held.Hold) (string, error) {
	t.Helper()
	var v string
	err := inTx(ctx(t), p, func(tx pgx.Tx) (err error) {
		v, err = (&heldstore.Store{}).Open(ctx(t), tx, tenant, h)
		return err
	})
	return v, err
}

func inTx(c context.Context, p *pgxpool.Pool, f func(pgx.Tx) error) error {
	tx, err := p.Begin(c)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback(c)
		return err
	}
	return tx.Commit(c)
}

func TestAHoldIsStoredAndReadBackWithTheDatabasesVersion(t *testing.T) {
	a, _ := world(t)
	v, err := open(t, a, "ten_aa", hold("hld_one", "inv_one", "dec_one"))
	if err != nil || len(v) != 65 {
		t.Fatalf("open: %q %v", v, err)
	}
	var got heldstore.Row
	var found bool
	if err := inTx(ctx(t), a, func(tx pgx.Tx) (err error) {
		got, found, err = (&heldstore.Store{}).Latest(ctx(t), tx, "ten_aa", "inv_one")
		return err
	}); err != nil || !found {
		t.Fatalf("latest: %v %v", found, err)
	}
	if got.Version != v || got.Hold.Ref != "hld_one" || got.Hold.Evidence[0].Value != "identity" || got.Hold.State != held.NotSent || !got.Hold.NotAfter.Equal(t0.Add(24*time.Hour)) || got.Terminal != "" {
		t.Errorf("read back %+v", got)
	}
}

func TestAnUnsetExpiryNeverReachesTheDatabase(t *testing.T) { // AGENT-16
	a, _ := world(t)
	h := hold("hld_one", "inv_one", "dec_one")
	h.NotAfter = time.Time{}
	if _, err := open(t, a, "ten_aa", h); !errors.Is(err, held.ErrHold) {
		t.Errorf("a hold with no expiry: %v", err)
	}
}

func TestAnotherTenantsLoginNeverWritesOrReadsAHold(t *testing.T) { // INV-12, REQ-SEC-004
	a, b := world(t)
	if _, err := open(t, b, "ten_aa", hold("hld_one", "inv_one", "dec_one")); err == nil {
		t.Error("tenant B's login wrote a hold of tenant A")
	}
	if _, err := open(t, a, "ten_aa", hold("hld_one", "inv_one", "dec_one")); err != nil {
		t.Fatal(err)
	}
	var found bool
	if err := inTx(ctx(t), b, func(tx pgx.Tx) (err error) {
		_, found, err = (&heldstore.Store{}).Latest(ctx(t), tx, "ten_aa", "inv_one")
		return err
	}); err != nil || found {
		t.Errorf("tenant B's login reads tenant A's hold: %v %v", found, err)
	}
}

func TestOneHoldForOneDecision(t *testing.T) { // a decision is held once; a second hold on it is refused, never silently kept
	a, _ := world(t)
	if _, err := open(t, a, "ten_aa", hold("hld_one", "inv_one", "dec_one")); err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, a, "ten_aa", hold("hld_two", "inv_one", "dec_one")); !errors.Is(err, heldstore.ErrExists) {
		t.Errorf("a second hold on one decision: %v", err)
	}
}
