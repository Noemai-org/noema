package recovery_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/recovery"
)

// voids is an Executor whose revalidation voids every grant before it is spent (E7): the Record gets no GRANT_SPENT and nothing is dispatched. lostRecord makes the process die there, before its next move is recorded.
type voids struct {
	*world
	lostRecord bool
}

func (v voids) Execute(_ context.Context, s orchestrator.Session, g string) (orchestrator.Receipt, error) {
	v.note("executor", s)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.nExecute++
	if v.lostRecord {
		v.recordEr = errCrash
	}
	return orchestrator.Receipt{GrantID: g, Class: orchestrator.ReceiptVoided}, nil
}

// STM-05 (REQ-RCV-001, REQ-STM-001; INV-03, INV-17, AGENT-08; A526): the grant was voided and never spent, and the process died with the investigation still PLANNED. Every recovery
// pass ends NEEDS_PERSON: the grant is neither executed nor verified, Trust is not asked, and the row does not move.
func TestRecoverAVoidedNeverSpentGrantAtPlannedNeedsAPerson(t *testing.T) {
	w := newWorld()
	turn := orchestrator.Turn{InvestigationID: invID, CorrelationID: corrID, Text: "please have someone look at this", InputReceivedRef: recevID, RequestID: reqID}
	first := orchestrator.Session{TenantID: tenantA, PrincipalID: principal, Role: w.rows[invID].role}
	if _, err := w.runner(t, voids{world: w, lostRecord: true}).RunWrite(tctx(), first, turn); !errors.Is(err, errCrash) {
		t.Fatalf("the first process should die after the void, got %v", err)
	}
	w.recordEr = nil
	version := w.rows[invID].inv.Version
	if d, e, v := w.counts(); w.state() != "PLANNED" || w.spent[grantID] || d != 1 || e != 1 || v != 0 {
		t.Fatalf("before recovery: state %s, spent %v, decides %d, executes %d, verifies %d; want PLANNED with the grant voided and never spent", w.state(), w.spent[grantID], d, e, v)
	}
	a := w.activity(t, w) // the recovery process holds a real, counting executor on purpose
	for pass := 0; pass < 2; pass++ {
		rep, err := a.Recover(tctx(), tenantA)
		if err != nil {
			t.Fatal(err)
		}
		if got := outcomeOf(rep, invID); got != recovery.NeedsPerson {
			t.Fatalf("pass %d: outcome %q, want %q", pass, got, recovery.NeedsPerson)
		}
	}
	if d, e, v := w.counts(); d != 1 || e != 1 || v != 0 {
		t.Fatalf("after recovery: decides %d, executes %d, verifies %d; want 1, 1, 0: only the first process's own calls", d, e, v)
	}
	if w.state() != "PLANNED" || w.rows[invID].inv.Version != version {
		t.Fatalf("recovery moved the row to %s at version %d, want PLANNED at %d", w.state(), w.rows[invID].inv.Version, version)
	}
}

// The same void with its move recorded: the run stopped in EVALUATING. Whatever Trust answers there (A1434), a new ALLOW is never executed and the run ends NEEDS_PERSON. This pins only what holds
// under both readings of the open conflict (status/STM-05.md): nothing is executed or verified. It says nothing on whether Trust may be asked.
func TestRecoverAfterAVoidInEvaluatingNeverExecutes(t *testing.T) {
	w := newWorld()
	w.rows[invID].inv = orchestrator.Investigation{ID: invID, State: "EVALUATING", Version: 4}
	w.rows[invID].decision = orchestrator.Decision{ID: decisionID, Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{grantID}, IntentRef: intentRef}
	rep, err := w.activity(t, w).Recover(tctx(), tenantA)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(rep, invID); got != recovery.NeedsPerson {
		t.Fatalf("outcome %q, want %q", got, recovery.NeedsPerson)
	}
	if _, e, v := w.counts(); e != 0 || v != 0 {
		t.Fatalf("executes %d, verifies %d; want none", e, v)
	}
	if exits := []orchestrator.State{"PLANNED", "EXECUTING", "COMPLETED"}; slices.Contains(exits, w.state()) {
		t.Fatalf("the row moved to %s", w.state())
	}
}
