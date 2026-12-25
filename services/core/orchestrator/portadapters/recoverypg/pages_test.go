package recoverypg_test

// STM-05 (REQ-STM-001, REQ-RCV-003): a pass reads the whole list, page by page, in the real SQL on PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
)

// at sets when the row last moved to a time before the database's now(), to the microsecond.
func (w *world) at(t *testing.T, inv, before string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `UPDATE investigation SET updated_at = date_trunc('hour', now()) - $2::interval, state_version = state_version + 1 WHERE investigation_id = $1`, inv, before); err != nil {
		t.Fatal(err)
	}
}

// Every idle row is on one page and on one only: rows that moved at the same instant, and rows a microsecond apart, are neither lost nor given twice where a page ends between them.
func TestReadingOnFromTheLastRowGivesEveryRowOnce(t *testing.T) {
	w := newWorld(t)
	for inv, before := range map[string]string{"inv_A05": "9 hours 0.000002 seconds", "inv_A04": "9 hours 0.000001 seconds", "inv_A01": "9 hours", "inv_A02": "9 hours", "inv_A03": "9 hours", "inv_A06": "8 hours"} {
		w.seed(t, tenantA, inv, "PLANNED", 600)
		w.at(t, inv, before)
	}
	w.seed(t, tenantA, "inv_A07", "PLANNED", 1) // not idle
	w.seed(t, tenantB, "inv_B01", "PLANNED", 40000)
	want := []string{"inv_A05", "inv_A04", "inv_A01", "inv_A02", "inv_A03", "inv_A06"}
	for limit := 1; limit <= 7; limit++ {
		var got []string
		var place recovery.Place
		for range len(want) + 1 {
			page, err := w.reader.Idle(ctx(t), tenantA, 300000, limit, place)
			if err != nil || len(page) > limit {
				t.Fatalf("limit %d: %d rows, %v", limit, len(page), err)
			}
			if len(page) == 0 {
				break
			}
			got = append(got, ids(page)...)
			last := page[len(page)-1]
			place = recovery.Place{MovedAt: last.MovedAt, InvestigationID: last.Investigation.ID}
		}
		if !equal(got, want) {
			t.Errorf("limit %d: read %v; want %v", limit, got, want)
		}
	}
}

// parts are the pass's other ports: a stored session, and a Record that shows no grant as spent.
type parts struct{ resumed []string }

func (*parts) SessionOf(context.Context, orchestrator.Session, string) (investigations.RecordedSession, error) {
	return investigations.RecordedSession{PrincipalID: "usr_01", PrincipalRole: string(session.RoleEndUser), AuthnRef: "ses_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", AssertedBy: "synthetic_idp"}, nil
}
func (*parts) Progress(context.Context, orchestrator.Session, string, string) (orchestrator.Progress, error) {
	return orchestrator.Progress{}, nil
}
func (*parts) Lookup(context.Context, orchestrator.Session, string) (orchestrator.Admission, error) {
	return orchestrator.Admission{RequestID: "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b00"}, nil
}
func (p *parts) RecoverWrite(_ context.Context, _ orchestrator.Session, _ orchestrator.Turn, inv orchestrator.Investigation, _ orchestrator.Decision) (orchestrator.Result, error) {
	if inv.State == "PLANNED" {
		return orchestrator.Result{}, errors.New("synthetic: an unspent grant is a person's")
	}
	p.resumed = append(p.resumed, inv.ID)
	return orchestrator.Result{}, nil
}

// Older than a full page, runs that died before their write was sent rest with a person for good. The one whose write was sent is behind them, and one start finds it.
func TestAPassOverTheRealListFindsTheRunBehindThoseThatRestWithAPerson(t *testing.T) {
	w := newWorld(t)
	for _, inv := range []string{"inv_A01", "inv_A02", "inv_A03", "inv_A04", "inv_A05"} {
		w.seed(t, tenantA, inv, "PLANNED", 9000)
		w.dec.by[tenantA+"|corr_"+inv[4:]] = orchestrator.Decision{ID: "dec_" + inv[4:], Outcome: "ALLOW", GrantIDs: []string{"grt_" + inv[4:]}, IntentRef: "int_AA11"}
	}
	w.seed(t, tenantA, "inv_A09", "AWAITING_VERIFICATION", 600)
	p := &parts{}
	a, err := recovery.New(recovery.Config{IdleMS: 300000, Batch: 2, RunTimeoutMS: 30000}, w.reader, p, p, p, p)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := a.Recover(ctx(t), tenantA)
	if err != nil || !equal(p.resumed, []string{"inv_A09"}) || len(rep.Items) != 6 || rep.Unfinished {
		t.Errorf("resumed %v, %+v, %v", p.resumed, rep, err)
	}
}
