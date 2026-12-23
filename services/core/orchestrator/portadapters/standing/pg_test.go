package standing_test

// TRU-24 (REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12, INV-17; A1787; SYNTHETIC): the database side of the standing sources, against a real PostgreSQL with every migration, each tenant's own Trust
// login (reads) and admin emitter login (the operator's suspension). Wrong tenant, replay, a Record append that fails, and a login that is not the tenant's are each tried.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	corr    = "corr_std00001"
)

type admins map[string]*pgxpool.Pool

func (a admins) For(tenant string) (modestore.Beginner, error) {
	p, ok := a[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login for this tenant")
	}
	return p, nil
}

type world struct {
	t      *testing.T
	admin  *pgxpool.Pool
	clk    *clock.Manual
	trust  map[string]*pgxpool.Pool
	admins admins
	dsn    string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := db.Migrate(c, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, admin: admin, clk: clock.NewManual(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)), trust: map[string]*pgxpool.Pool{}, admins: admins{}, dsn: dsn}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.trust[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
		w.admins[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
	}
	return w
}

func (w *world) pg() *standing.Pg {
	p, err := standing.NewPg(w.trust, 5*time.Second)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// recorder is the Record port of the suspension: a SYNTHETIC double that counts what it is asked and can fail, standing in until the event exists (status/TRU-24.md).
type recorder struct {
	events []standing.SuspendedEvent
	err    error
	inTx   bool
}

func (r *recorder) PrincipalSuspended(_ context.Context, tx pgx.Tx, e standing.SuspendedEvent) error {
	r.inTx = tx != nil
	if r.err != nil {
		return r.err
	}
	r.events = append(r.events, e)
	return nil
}

func operatorOf(tenant string, perms ...string) modes.Operator {
	return modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: perms}
}

func (w *world) suspender(r standing.Recorder) *standing.Suspender {
	s, err := standing.NewSuspender(w.admins, r, w.clk, 5*time.Second)
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

func TestAnOperatorSuspendsAPrincipalAtOnceWithOneRecordEventAndNoSecondApprover(t *testing.T) { // A1787, REQ-AUD-001
	w := newWorld(t)
	rec := &recorder{}
	s := w.suspender(rec)
	res, err := s.Suspend(ctx(t), corr, operatorOf(tenantA, standing.PermissionPrincipalSuspend), "prn_apr")
	if err != nil || !res.Newly || res.TenantID != tenantA || res.PrincipalID != "prn_apr" {
		t.Fatalf("%+v %v", res, err)
	}
	if len(rec.events) != 1 || !rec.inTx || rec.events[0].TenantID != tenantA || rec.events[0].PrincipalID != "prn_apr" || rec.events[0].By != "operator:op_synthetic_1" || rec.events[0].CorrelationID != corr {
		t.Fatalf("the Record event: %+v (in the transaction: %v)", rec.events, rec.inTx)
	}
	// immediately shown not in force by Trust's own login, in this tenant only
	pg := w.pg()
	if got, err := pg.Suspended(ctx(t), tenantA, "prn_apr"); err != nil || !got {
		t.Fatalf("suspended in A: %v %v", got, err)
	}
	if got, err := pg.Suspended(ctx(t), tenantB, "prn_apr"); err != nil || got {
		t.Fatalf("the same principal id in another tenant: %v %v", got, err)
	}
	if got, err := pg.Suspended(ctx(t), tenantA, "prn_other"); err != nil || got {
		t.Fatalf("another principal: %v %v", got, err)
	}
	syn, _ := standing.NewSynthetic(pg)
	if st, err := syn.Standing(ctx(t), tenantA, "prn_apr"); err != nil || st != confirm.StandingRevoked {
		t.Fatalf("standing after the suspension: %v %v", st, err)
	}
}

func TestASecondSuspensionIsAReplayAndWritesNoSecondEvent(t *testing.T) {
	w := newWorld(t)
	rec := &recorder{}
	s := w.suspender(rec)
	op := operatorOf(tenantA, standing.PermissionPrincipalSuspend)
	if _, err := s.Suspend(ctx(t), corr, op, "prn_apr"); err != nil {
		t.Fatal(err)
	}
	res, err := s.Suspend(ctx(t), corr, op, "prn_apr")
	if err != nil || res.Newly || len(rec.events) != 1 {
		t.Fatalf("%+v %v with %d events", res, err, len(rec.events))
	}
}

func TestASuspensionNeedsItsOwnPermissionAndTheOperatorsOwnTenant(t *testing.T) { // INV-12
	w := newWorld(t)
	rec := &recorder{}
	s := w.suspender(rec)
	for name, op := range map[string]modes.Operator{
		"no permission":          operatorOf(tenantA),
		"the mode permission":    operatorOf(tenantA, modes.PermissionModeChange),
		"a look-alike":           operatorOf(tenantA, "principal.suspend.all", "Principal.Suspend"),
		"not an operator":        {PrincipalID: "prn_apr", TenantID: tenantA, Permissions: []string{standing.PermissionPrincipalSuspend}},
		"no tenant":              {PrincipalID: "operator:op_synthetic_1", Permissions: []string{standing.PermissionPrincipalSuspend}},
		"a tenant with no login": operatorOf("ten_zz", standing.PermissionPrincipalSuspend),
	} {
		if _, err := s.Suspend(ctx(t), corr, op, "prn_apr"); err == nil {
			t.Errorf("%s: suspended", name)
		}
	}
	for _, bad := range []string{"", "operator: x", "a b", "prn_apr\n"} {
		if _, err := s.Suspend(ctx(t), corr, operatorOf(tenantA, standing.PermissionPrincipalSuspend), bad); err == nil {
			t.Errorf("%q: suspended", bad)
		}
	}
	if len(rec.events) != 0 {
		t.Fatalf("%d events for refusals", len(rec.events))
	}
	if got, _ := w.pg().Suspended(ctx(t), tenantA, "prn_apr"); got {
		t.Fatal("a refusal suspended the principal")
	}
}

func TestAFailedRecordAppendSuspendsNobody(t *testing.T) { // PERD 32.4: the Record first, EC-E16
	w := newWorld(t)
	s := w.suspender(&recorder{err: errors.New("append failed")})
	if _, err := s.Suspend(ctx(t), corr, operatorOf(tenantA, standing.PermissionPrincipalSuspend), "prn_apr"); err == nil {
		t.Fatal("suspended without a Record event")
	}
	if got, err := w.pg().Suspended(ctx(t), tenantA, "prn_apr"); err != nil || got {
		t.Fatalf("%v %v", got, err)
	}
}

func TestTheSuspenderNeedsItsPartsAndNoDefaults(t *testing.T) { // AGENT-16
	w := newWorld(t)
	for name, f := range map[string]func() (*standing.Suspender, error){
		"no logins": func() (*standing.Suspender, error) {
			return standing.NewSuspender(nil, &recorder{}, w.clk, time.Second)
		},
		"no recorder": func() (*standing.Suspender, error) { return standing.NewSuspender(w.admins, nil, w.clk, time.Second) },
		"no clock": func() (*standing.Suspender, error) {
			return standing.NewSuspender(w.admins, &recorder{}, nil, time.Second)
		},
		"no timeout": func() (*standing.Suspender, error) { return standing.NewSuspender(w.admins, &recorder{}, w.clk, 0) },
	} {
		if _, err := f(); !errors.Is(err, standing.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := standing.NewPg(nil, time.Second); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("no Trust logins: %v", err)
	}
	if _, err := standing.NewPg(w.trust, 0); !errors.Is(err, standing.ErrConfig) {
		t.Errorf("no timeout: %v", err)
	}
}

func TestNoLoginExceptTheTenantsOwnAdminLoginCanSuspend(t *testing.T) { // REQ-SEC-004
	w := newWorld(t)
	if _, err := w.trust[tenantA].Exec(ctx(t), `SELECT principal_suspend_t('prn_apr', 'operator:op_x', now())`); err == nil {
		t.Error("a Trust login suspended a principal")
	}
	if _, err := w.trust[tenantA].Exec(ctx(t), `INSERT INTO principal_suspension (tenant_id, principal_id, suspended_by, suspended_at) VALUES ('ten_aa', 'prn_apr', 'operator:op_x', now())`); err == nil {
		t.Error("a Trust login inserted a suspension")
	}
	if _, err := w.admins[tenantA].Exec(ctx(t), `SELECT principal_suspended_of_login('prn_apr')`); err == nil {
		t.Error("an admin login read through the Trust function")
	}
	if _, err := w.admin.Exec(ctx(t), `SELECT principal_suspend_t('prn_apr', 'operator:op_x', now())`); err == nil {
		t.Error("the migrating login suspended a principal")
	}
	if _, err := w.admins[tenantA].Exec(ctx(t), `SELECT principal_suspend_t('prn_apr', 'operator:op_x', now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE principal_suspension SET principal_id = 'prn_x'`); err == nil {
		t.Error("a suspension was edited")
	}
	if _, err := w.admin.Exec(ctx(t), `DELETE FROM principal_suspension`); err == nil {
		t.Error("a suspension was deleted")
	}
	if _, err := w.admins[tenantB].Exec(ctx(t), `SELECT principal_suspend_t('prn_apr', 'operator:op_x', now())`); err != nil {
		t.Fatalf("the same principal id in another tenant is another principal: %v", err)
	}
	if got, _ := w.pg().Suspended(ctx(t), tenantA, "prn_apr"); !got {
		t.Error("not suspended")
	}
}

func TestPgReadsTheTenantsClassAndItsWriteModes(t *testing.T) { // A1787
	w := newWorld(t)
	pg := w.pg()
	if c, err := pg.ClassOf(ctx(t), tenantA); err != nil || c != standing.ClassReal {
		t.Fatalf("no row is REAL: %v %v", c, err)
	}
	if _, err := w.admin.Exec(ctx(t), `SELECT tenant_class_set($1, 'SYNTHETIC')`, tenantB); err != nil {
		t.Fatal(err)
	}
	if c, err := pg.ClassOf(ctx(t), tenantB); err != nil || c != standing.ClassSynthetic {
		t.Fatalf("%v %v", c, err)
	}
	if _, err := pg.ClassOf(ctx(t), "ten_zz"); err == nil {
		t.Error("a tenant with no login was classed")
	}
	if n, err := pg.WriteModes(ctx(t), tenantA); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	for _, q := range []string{
		`SELECT capability_mode_apply_t('tst.cap.one', '', 0, true, 'ASSISTED', NULL, NULL, 'operator:op_x', now())`,
		`SELECT capability_mode_apply_t('tst.cap.two', '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_x', now())`,
		`SELECT capability_mode_apply_t('tst.cap.three', '', 0, true, 'SHADOW', NULL, NULL, 'operator:op_x', now())`,
		`SELECT capability_mode_apply_t('tst.cap.two', '', 1, true, 'SHADOW', NULL, NULL, 'operator:op_x', now())`, // lowered: no longer counts
	} {
		if _, err := w.admins[tenantA].Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := pg.WriteModes(ctx(t), tenantA); err != nil || n != 1 {
		t.Fatalf("the newest setting counts: %d %v", n, err)
	}
	if n, err := pg.WriteModes(ctx(t), tenantB); err != nil || n != 0 {
		t.Fatalf("another tenant's settings: %d %v", n, err)
	}
}
