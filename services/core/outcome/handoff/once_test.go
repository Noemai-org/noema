package handoff_test

// EXE-18 (REQ-TRU-010, REQ-VER-004; INV-04; A2037, A2048): the ESCALATE decisions of one matter for one reason are one handoff, so a verified step of any of them verifies it, once. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
)

func TestAVerifiedStepOfALaterDecisionVerifiesTheOneHandoff(t *testing.T) {
	w := newWorld(t)
	v := w.setting(tenantA, console, 0)
	said := func(reason string) map[string]any {
		return map[string]any{"mode": "GOVERNED", "reason_codes": []string{reason}}
	}
	first := w.escalatedAs(tenantA, "once1", v, said("zz.reason.a"))
	later := w.escalatedAs(tenantA, "once2", v, said("zz.reason.a"))
	other := w.escalatedAs(tenantA, "once3", v, said("zz.reason.b"))
	w.delivered(tenantA, later, delivers, "ACHIEVED")
	w.delivered(tenantA, first, delivers, "ACHIEVED")
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{StepVerified: 1}) {
		t.Errorf("%+v, want one handoff verified by its step", rep)
	}
	got := w.verified()
	if len(got) != 1 || got[first].basis != "STEP_VERIFIED" {
		t.Errorf("verified %v, want %s alone (%s has another reason)", got, first, other)
	}
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) {
		t.Errorf("a second sweep verified again: %+v", rep)
	}
}

// An opening made while the tenant had chosen no destination proves nothing. The later decision, bound to the console, stands for the matter then, and the old opening does not pass for one of it: not for the sweep, and
// not for the database.
func TestAnOpeningOfADecisionAnotherStandsForProvesNothing(t *testing.T) {
	w := newWorld(t)
	said := map[string]any{"mode": "GOVERNED", "reason_codes": []string{"zz.reason.a"}}
	old := w.escalatedAs(tenantA, "old1", noChoice, said)
	w.opened(tenantA, old)
	later := w.escalatedAs(tenantA, "new1", w.setting(tenantA, console, 0), said)
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) {
		t.Errorf("%+v, want nothing verified", rep)
	}
	var opening string
	if err := w.admin.QueryRow(ctx(t), `SELECT event_id FROM handoff_opened WHERE handoff_ref = $1`, old).Scan(&opening); err != nil {
		t.Fatal(err)
	}
	event := w.append(w.outc[tenantA], tenantA, "core-outcome", "VERDICT", old, map[string]any{"schema_version": "1.0", "handoff_ref": old, "basis": "OPENED",
		"verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []string{opening}, "verified_at": "2026-12-24T09:00:00.000Z"}})
	_, err := w.outc[tenantA].Exec(ctx(t), `INSERT INTO handoff_verified (tenant_id, handoff_ref, correlation_id, basis, verdict_event_id, verified_at) VALUES ($1, $2, $3, 'OPENED', $4, $5)`,
		tenantA, old, corr, event, time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23000" {
		t.Errorf("the old opening in the database: %v; want it refused", err)
	}
	w.opened(tenantA, old) // its reference opens the handoff of the matter
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{Opened: 1}) || w.verified()[later].basis != "OPENED" {
		t.Errorf("%+v, %v; want %s verified", rep, w.verified(), later)
	}
}

// A handoff that arrived stands for its matter for good (G2's read of noema#1787). Its step was verified while the tenant had chosen no destination; a setting is made and the matter is decided once more, bound to it. The
// later decision must not take the place of the handoff that arrived: the one proof is used, so the matter would wait in the console, and its investigation would stay ESCALATING, for ever.
func TestAHandoffThatArrivedIsNotReplacedByALaterDecision(t *testing.T) {
	w := newWorld(t)
	orch := testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), "orchestrator_rw", tenantA)
	said := func(reason string) map[string]any {
		return map[string]any{"mode": "GOVERNED", "reason_codes": []string{reason}}
	}
	stands := func() (ref string) {
		t.Helper()
		if err := orch.QueryRow(ctx(t), `SELECT public.correlation_handoff_t($1)`, corr).Scan(&ref); err != nil {
			t.Fatal(err)
		}
		return ref
	}
	arrived := w.escalatedAs(tenantA, "arr1", noChoice, said("zz.reason.a"))
	w.delivered(tenantA, arrived, delivers, "ACHIEVED")
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{StepVerified: 1}) {
		t.Fatalf("%+v, want the handoff verified by its step", rep)
	}
	v := w.setting(tenantA, console, 0)
	later := w.escalatedAs(tenantA, "arr2", v, said("zz.reason.a"))
	if got := stands(); got != arrived {
		t.Errorf("%s stands for the matter, want %s, which arrived", got, arrived)
	}
	page, err := list.Read(ctx(t), w.adm[tenantA], w.clk, false, 0, 10)
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Ref != arrived || page.Rows[0].Waiting {
		t.Errorf("the console: %+v, %v; want %s alone, waiting for nobody", page.Rows, err, arrived)
	}
	if n, err := list.Waiting(ctx(t), w.adm[tenantA]); err != nil || n != 0 {
		t.Errorf("%d waiting, %v; want none", n, err)
	}
	w.opened(tenantA, later) // the later reference names the handoff that arrived, and opening it verifies nothing twice
	if rep := w.sweep(tenantA, 10); rep != (handoff.Report{}) || len(w.verified()) != 1 {
		t.Errorf("%+v, %v; want nothing more verified", rep, w.verified())
	}

	// A handoff that arrived for one reason says nothing for another.
	other := w.escalatedAs(tenantA, "arr3", v, said("zz.reason.b"))
	if got := stands(); got != other {
		t.Errorf("%s stands for the other reason, want %s", got, other)
	}
}
