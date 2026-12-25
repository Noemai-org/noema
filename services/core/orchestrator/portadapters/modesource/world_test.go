package modesource_test

// TRU-22 (REQ-TRU-017, REQ-SEC-004, REQ-EXE-010; INV-12, INV-34; SoT v1.18 §39 "No silent downgrade"): the production sources of the mode store, against a real PostgreSQL with every migration, a tenant's
// own admin emitter login and the real store. All data is SYNTHETIC (AGENT-25).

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
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA   = "ten_aa"
	tenantB   = "ten_bb"
	corr      = "corr_src00001"
	capGov    = "tst.cap.example_write" // a governed write: it has a connector and a command
	capPlain  = "tst.cap.plain"         // not a governed write
	capBanned = "tst.cap.banned"        // registered and prohibited
	capNone   = "tst.cap.unknown"       // not in the pack
	connector = "synthetic-conn"
	command   = "synthetic.write"
	packRef   = "tst@1.0.0"
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type logins map[string]*pgxpool.Pool

func (l logins) For(tenant string) (modestore.Beginner, error) {
	p, ok := l[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login for this tenant")
	}
	return p, nil
}

// fakePack is the pack's facts the sources need.
type fakePack struct{ handoff *packdoc.Handoff }

func (fakePack) Registered(id string) bool   { return id == capGov || id == capPlain || id == capBanned }
func (fakePack) IsProhibited(id string) bool { return id == capBanned }
func (fakePack) Governed(id string) (string, string, bool) {
	if id == capGov {
		return connector, command, true
	}
	return "", "", false
}
func (fakePack) Ref() string                 { return packRef }
func (p fakePack) Handoff() *packdoc.Handoff { return p.handoff }

// bothWays is a handoff that goes to the console or to a connector.
func bothWays() *packdoc.Handoff {
	return &packdoc.Handoff{Steps: []packdoc.HandoffStep{{CapabilityID: "tst.cap.hand_over", Archetype: "DELIVER_HANDOFF"}}, Console: true, Connector: true}
}

// choose records where the tenant's handoffs go, through the store the operator's route uses.
func (w *world) choose(t *testing.T, tenant, capability, destination string, version int64) {
	t.Helper()
	target := `"destination":"CONSOLE_ONLY"`
	if destination == "CONNECTOR" {
		target = `"destination":"CONNECTOR","connector_id":"synthetic_kind","channel_ref":"desk"`
	}
	r, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":%q,"expected_version":%d,%s,"label":"SYNTHETIC"}`, capability, version, target)))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := w.admins[tenant].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx(t)) //nolint:errcheck // committed below on success
	if _, err := (&settings.Store{Appender: w.appnd}).Set(ctx(t), tx, tenant, "operator:op_synthetic_1", corr, r); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

type world struct {
	t      *testing.T
	admin  *pgxpool.Pool
	clk    *clock.Manual
	admins logins
	appnd  *chain.Appender
	dsn    string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, admins: logins{}, dsn: dsn}
	w.appnd = &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "modesource", nil)}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.admins[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
	}
	return w
}

// classify gives a tenant its class the only way the database allows: the migrating role's function.
func (w *world) classify(tenant, class string) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), `SELECT tenant_class_set($1, $2)`, tenant, class); err != nil {
		w.t.Fatal(err)
	}
}

// qualify stores a connector qualification record as the tenant's admin login, as the ops process does.
func (w *world) qualify(tenant, tier string, validFor time.Duration) {
	w.t.Helper()
	now := w.clk.Now().UTC()
	rec := `{"connector_id":"` + connector + `","command":"` + command + `","tier":"` + tier + `","qualified_at":"` + now.Format("2006-01-02T15:04:05Z") + `","valid_until":"` + now.Add(validFor).Format("2006-01-02T15:04:05Z") + `"}`
	tx, err := w.admins[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx(w.t)) //nolint:errcheck // committed below on success
	if _, err := tx.Exec(ctx(w.t), `SELECT connector_qualification_provision($1::bytea)`, []byte(rec)); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(ctx(w.t)); err != nil {
		w.t.Fatal(err)
	}
}
