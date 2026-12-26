package standing_test

// TRU-25 (A1836; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12, INV-17): principal_suspend_t takes who suspended and when from the database (session_user and now()), as the kill switch's control-plane
// function takes its tenant from the login. A caller can no longer say who suspended a principal or when. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// The row says which login suspended (the admin emitter login, a fact of the connection) and the database's time; the operator named by the verified token is in the Record event (By). There is no Go clock in the Suspender.
func TestTheRowTakesTheLoginAndTheDatabaseTimeNotTheCallers(t *testing.T) {
	w := newWorld(t)
	rec := &recorder{}
	s, err := standing.NewSuspender(w.admins, rec, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	before := dbNow(t, w)
	res, err := s.Suspend(ctx(t), corr, operatorOf(tenantA, standing.PermissionPrincipalSuspend), "prn_apr")
	if err != nil || !res.Newly {
		t.Fatalf("%+v %v", res, err)
	}
	after := dbNow(t, w)
	var by string
	var at time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT suspended_by, suspended_at FROM principal_suspension WHERE tenant_id = $1 AND principal_id = 'prn_apr'`, tenantA).Scan(&by, &at); err != nil {
		t.Fatal(err)
	}
	var login string
	if err := w.admins[tenantA].QueryRow(ctx(t), `SELECT session_user::text`).Scan(&login); err != nil {
		t.Fatal(err)
	}
	if by != login {
		t.Errorf("suspended_by %q, want the admin login %q", by, login)
	}
	if at.Before(before) || at.After(after) {
		t.Errorf("suspended_at %v is not the database's time between %v and %v", at, before, after)
	}
	if !res.At.Equal(at) || len(rec.events) != 1 || !rec.events[0].At.Equal(at) {
		t.Errorf("the result's time %v and the event's %v are not the row's %v", res.At, rec.events, at)
	}
	if rec.events[0].By != "operator:op_synthetic_1" {
		t.Errorf("the Record event names %q, want the verified operator", rec.events[0].By)
	}
}

func dbNow(t *testing.T, w *world) time.Time {
	t.Helper()
	var n time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT clock_timestamp()`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A caller of the function cannot name the operator or the time: the only signature takes the principal. The old three-argument form does not exist, and a forged call fails to resolve.
func TestTheSuspendFunctionTakesOnlyThePrincipal(t *testing.T) {
	w := newWorld(t)
	var sigs []string
	rows, err := w.admin.Query(ctx(t), `SELECT p.oid::regprocedure::text FROM pg_proc p WHERE p.proname = 'principal_suspend_t' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		sigs = append(sigs, s)
	}
	rows.Close()
	if len(sigs) != 1 || sigs[0] != "principal_suspend_t(text)" {
		t.Fatalf("signatures %v, want exactly principal_suspend_t(text)", sigs)
	}
	if _, err := w.admins[tenantA].Exec(ctx(t), `SELECT principal_suspend_t('prn_x', 'operator:forged', '2020-01-01T00:00:00Z'::timestamptz)`); err == nil {
		t.Error("a call that names the operator and the time was accepted")
	}
}

// Only a tenant's admin emitter login may call it (42501); another emitter, Trust and Execution may not; and the exact privileges.
func TestOnlyTheTenantsAdminLoginMaySuspend(t *testing.T) {
	w := newWorld(t)
	edge := testpg.EmitterLogin(t, w.admin, w.dsn, tenantA, "core-edge")
	for name, p := range map[string]*pgxpool.Pool{
		"trust":     w.trust[tenantA],
		"edge":      edge,
		"execution": testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", tenantA),
	} {
		if _, err := p.Exec(ctx(t), `SELECT principal_suspend_t('prn_x')`); err == nil || !strings.Contains(err.Error(), "SQLSTATE 42501") {
			t.Errorf("%s login: %v, want 42501", name, err)
		}
	}
	for role, want := range map[string]bool{"record_emitter": true, "trust_rw": false, "execution_rw": false, "outcome_rw": false, "evidence_rw": false, "orchestrator_rw": false, "record_read": false, "public": false} {
		var got bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege($1, 'public.principal_suspend_t(text)'::regprocedure, 'EXECUTE')`, role).Scan(&got); err != nil || got != want {
			t.Errorf("EXECUTE for %s is %v (%v), want %v", role, got, err, want)
		}
	}
	// the other emitter holds EXECUTE (it is a record_emitter), so the function's own refusal, not a row-security failure further on, is what stops it
	if _, err := edge.Exec(ctx(t), `SELECT principal_suspend_t('prn_x')`); err == nil || !strings.Contains(err.Error(), "not a tenant's control-plane admin login") {
		t.Errorf("another emitter: %v, want the function's own refusal", err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM principal_suspension`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows after the refused calls (%v)", n, err)
	}
	// the admin login of tenant A suspends in tenant A only
	var newly bool
	var at time.Time
	if err := w.admins[tenantA].QueryRow(ctx(t), `SELECT o_newly, o_at FROM principal_suspend_t('prn_x')`).Scan(&newly, &at); err != nil || !newly {
		t.Fatalf("the admin login: %v %v", newly, err)
	}
	if got, err := w.pg().Suspended(ctx(t), tenantB, "prn_x"); err != nil || got {
		t.Errorf("tenant B sees tenant A's suspension: %v %v", got, err)
	}
	// a replay is not new and returns the first time
	var again bool
	var at2 time.Time
	if err := w.admins[tenantA].QueryRow(ctx(t), `SELECT o_newly, o_at FROM principal_suspend_t('prn_x')`).Scan(&again, &at2); err != nil || again || !at2.Equal(at) {
		t.Errorf("a replay: new %v at %v (first %v) %v", again, at2, at, err)
	}
}

// The row carries a suspending login: an empty one is refused by the table itself, whoever inserts.
func TestARowWithNoSuspendingLoginIsRefused(t *testing.T) {
	w := newWorld(t)
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO principal_suspension (tenant_id, principal_id, suspended_by, suspended_at) VALUES ('ten_aa', 'prn_x', '', now())`); err == nil {
		t.Error("a row with no suspending login was stored")
	}
}

// TRU-RELEASE-2 (the one principal id format, platform/principalid; A761, A1836, A2003): the Record carries a principal only as <kind>:<id>, so an id with a colon is NOT a principal id anywhere (the approval
// tables of 0032 through 0103, 0100 and 0101 all refuse it). TRU-25 (A1836) had a colon id suspended as itself; that was a way for one id to be a valid suspension and an invalid approval, and it is now refused
// with an error the caller sees, never accepted or dropped: nothing is stored and no event is appended. A suspension is still keyed by two columns (tenant, principal): "grp" is its own principal, the same id in
// another tenant is another principal, and the real and the synthetic source show a suspended principal revoked and an unsuspended one in force.
func TestAPrincipalWithAColonIsRefusedByTheOneFormatAndNothingIsStored(t *testing.T) {
	w := newWorld(t)
	rec := &recorder{}
	s := w.suspender(rec)
	op := operatorOf(tenantA, standing.PermissionPrincipalSuspend)
	for _, id := range []string{"grp:prn_apr", "grp:", ":grp", "a@b.example"} {
		res, err := s.Suspend(ctx(t), corr, op, id)
		var refusal *modes.Refusal
		if err == nil || res.Newly || len(rec.events) != 0 || !errors.As(err, &refusal) || refusal.Code != modes.CodeInvalid {
			t.Fatalf("%q: %+v %v with %+v, want the INVALID_CONFIG refusal before the database and no event", id, res, err, rec.events)
		}
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM principal_suspension`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows for refused principals (%v)", n, err)
	}
	pg := w.pg()
	if res, err := s.Suspend(ctx(t), corr, op, "grp"); err != nil || !res.Newly {
		t.Fatalf("suspending grp: %+v %v", res, err)
	}
	if got, err := pg.Suspended(ctx(t), tenantA, "grp"); err != nil || !got {
		t.Errorf("Suspended(grp) in A = %v (%v)", got, err)
	}
	if got, err := pg.Suspended(ctx(t), tenantB, "grp"); err != nil || got {
		t.Errorf("the same id in another tenant: %v %v", got, err)
	}
	syn, _ := standing.NewSynthetic(pg)
	if st, err := syn.Standing(ctx(t), tenantA, "grp"); err != nil || st != confirm.StandingRevoked {
		t.Errorf("synthetic source: %v %v", st, err)
	}
	if st, err := syn.Standing(ctx(t), tenantA, "prn_other"); err != nil || st != confirm.StandingActive {
		t.Errorf("the normal id, not suspended: %v %v", st, err)
	}
	// an id that is not an identifier is refused with an error the caller sees, never accepted or dropped
	for _, bad := range []string{"a b", "a\n", "a;b", "", "x" + strings.Repeat("y", 200), "x" + strings.Repeat("y", 64)} {
		if _, err := s.Suspend(ctx(t), corr, op, bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
