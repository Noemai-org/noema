package handoffbind_test

// EXE-18, TRU-25 (REQ-TRU-010; INV-12; A1867): the setting a handoff is bound to is the tenant's own, the capability's before the default, and the newest. A real PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/handoffbind"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const capA = "tst.cap.example_write"

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestTheBinderNamesTheSettingInForce(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	store := &settings.Store{Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "handoffbind", nil)}}
	adm, trust := map[string]*pgxpool.Pool{}, map[string]*pgxpool.Pool{}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		adm[id], trust[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin"), testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
	}
	b, err := handoffbind.New(clk)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(tenant, capability string) (recorder.HandoffSetting, bool) {
		t.Helper()
		tx, err := trust[tenant].Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx(t)) //nolint:errcheck // a read
		s, found, err := b.InForce(ctx(t), tx, capability)
		if err != nil {
			t.Fatal(err)
		}
		return s, found
	}
	set := func(capability string, expected int64) {
		t.Helper()
		clk.Advance(time.Second)
		req, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":%q,"expected_version":%d,"destination":"CONSOLE_ONLY","label":"Operator console"}`, capability, expected)))
		if err != nil {
			t.Fatal(err)
		}
		tx, err := adm["ten_aa"].Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx(t)) //nolint:errcheck // a commit makes it a no-op
		if _, err := store.Set(ctx(t), tx, "ten_aa", "operator:op_synthetic_1", "corr_bind0001", req); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
	if s, found := ask("ten_aa", capA); found {
		t.Errorf("a tenant that chose nothing is bound to %+v", s)
	}
	set("", 0)
	set("", 1)
	for _, c := range []string{capA, ""} {
		if s, found := ask("ten_aa", c); !found || s != (recorder.HandoffSetting{Version: 2}) {
			t.Errorf("%q is bound to %+v %v, want version 2 of the default", c, s, found)
		}
	}
	set(capA, 0)
	if s, found := ask("ten_aa", capA); !found || s != (recorder.HandoffSetting{CapabilityID: capA, Version: 1}) {
		t.Errorf("the capability is bound to %+v %v, want its own version 1", s, found)
	}
	if s, found := ask("ten_bb", capA); found {
		t.Errorf("another tenant is bound to %+v", s)
	}
	// a setting that cannot be read is an error, never "none"
	tx, err := adm["ten_aa"].Begin(ctx(t)) // the admin emitter login holds no SELECT on the table
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx(t)) //nolint:errcheck // a refused read
	if _, found, err := b.InForce(ctx(t), tx, capA); err == nil || found {
		t.Errorf("an unreadable setting: %v %v, want an error", found, err)
	}
}

func TestABinderNeedsAClock(t *testing.T) {
	if _, err := handoffbind.New(nil); !errors.Is(err, handoffbind.ErrConfig) {
		t.Errorf("no clock: %v", err)
	}
}
