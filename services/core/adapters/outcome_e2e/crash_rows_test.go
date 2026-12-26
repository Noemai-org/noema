//go:build !windows

package outcomee2e_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// BEN-35: the CRASH_DBFAIL rows of the governed-writes matrix that no earlier test named. Every fault is real: SIGKILL of a child process (crash_test.go's killAt) and a real
// REVOKE on the Record's append role. Nothing is mocked (AGENT-12, REQ-TST-004). SYNTHETIC (AGENT-25). The matrix names these tests (benchmark/matrix/governed_writes.v1.json).

// CRASH_DBFAIL-P2 (INV-03, INV-17, AGENT-08, REQ-TST-008): the core dies by SIGKILL while a grant is issued and unspent. The grant is not spent by anyone, and when the
// core is back after the grant's life has passed, E2 voids it as expired. Nothing is dispatched, nothing is spent, and no GRANT_SPENT or DISPATCH_ATTEMPTED is recorded.
func TestAGrantLeftUnspentByADeadCoreIsVoidedAsExpiredAndNothingIsDispatched(t *testing.T) {
	mc := startMockCase(t)
	st := newStack(t, mc)
	grant, err := st.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	killAt(t, st, mc, grant, killPoints[0]) // the core dies inside the spend transaction: the open transaction is rolled back and the grant stays unspent
	if n := st.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, grant); n != 0 {
		t.Fatalf("%d spends of the grant after the kill, want 0", n)
	}

	st.clk.jump(2 * time.Hour) // the grant's life is one hour (stack_test.go issues it with ExpiresAt = now + 1h)
	out, err := st.ctl.Execute(within(t, 30*time.Second), tenant, grant)
	if err != nil || out.Void != controller.VoidExpired || out.Receipt != nil || out.Replayed {
		t.Fatalf("executing the unspent grant after its life: %+v, %v; want VoidExpired and no receipt", out, err)
	}
	if r, c := st.totalCreates(t); r != 0 || c != 0 {
		t.Fatalf("the target received %d creates and committed %d for an expired grant, want 0 and 0", r, c)
	}
	if n := st.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, grant); n != 0 {
		t.Fatalf("%d spends of an expired grant, want 0", n)
	}
	wantEvents(t, "after the expired execution", st.eventCounts(t), map[string]int{"GRANT_SPENT": 0, "DISPATCH_ATTEMPTED": 0, "RECEIPT": 0})
	st.chainClean(t)
}

// CRASH_DBFAIL-P6 (PERD §32.4, EC-E16, INV-03, REQ-AUD-001): the Record's writer role loses its right to insert while the run is under way: record_append's INSERT on record_event is
// revoked on the real database after the revalidation is recorded. The spend's own GRANT_SPENT append is refused, so the spend does not commit and nothing is dispatched. When the right is
// granted back the same grant runs once and the chain verifies.
func TestTheRecordWritersRoleRevokedDuringTheRunStopsTheWriteBeforeTheSpendAndNothingIsDispatched(t *testing.T) {
	s := newStack(t, startMockCase(t))
	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	revoked := false
	restore := func() {
		if !revoked {
			return
		}
		revoked = false
		if _, err := s.admin.Exec(bg(t), `GRANT INSERT ON record_event TO record_append`); err != nil {
			t.Errorf("grant the Record writer its right back: %v", err)
		}
	}
	t.Cleanup(restore)
	s.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE7 && !revoked {
			if _, err := s.admin.Exec(bg(t), `REVOKE INSERT ON record_event FROM record_append`); err != nil {
				return err
			}
			revoked = true
		}
		return nil
	}
	out, err := s.ctl.Execute(within(t, 20*time.Second), tenant, grant)
	s.ctl.Boundary = nil
	if !revoked {
		t.Fatal("the role was never revoked")
	}
	if err == nil || out.Receipt != nil || out.Replayed {
		t.Fatalf("Execute with the Record writer revoked returned %+v, %v; want an error and no write", out, err)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the target received %d creates while the Record could not be written, want 0 (the Record comes first)", r)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend`); n != 0 {
		t.Fatalf("%d grants spent although GRANT_SPENT could not be recorded", n)
	}
	wantEvents(t, "with the Record writer revoked", s.eventCounts(t), map[string]int{"REVALIDATION_PASSED": 1, "GRANT_SPENT": 0, "DISPATCH_ATTEMPTED": 0, "RECEIPT": 0})

	restore()
	out, err = s.ctl.Execute(within(t, 30*time.Second), tenant, grant)
	if err != nil || out.Receipt == nil || out.Void != "" || out.Replayed {
		t.Fatalf("the same grant with the Record writer back returned %+v, %v; want one write", out, err)
	}
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d after the Record writer came back, want 1 and 1", r, c)
	}
	wantEvents(t, "after the Record writer came back", s.eventCounts(t), map[string]int{"GRANT_SPENT": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1})
	s.chainClean(t)
}
