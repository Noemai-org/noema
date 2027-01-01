package trustport

// TRU-14, A2161, A2507 (REQ-TRU-001, REQ-EXE-008, REQ-OPS-002; INV-03, INV-17, INV-21; SYNTHETIC): stops that arrive at the same moment. Eight callers ask the same write while the tenant's
// kill switch is on (real PostgreSQL, the real Recorder): the Record holds one UNKNOWN decision, each caller gets that decision, and no grant exists. The switch turned on while callers are in flight
// never lets a grant through after it is on.

import (
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestA2161SimultaneousStopsAreOneDecisionAndNoGrant(t *testing.T) {
	w := newRecWorld(t)
	ks, err := NewKillSwitch(PoolsOf(map[string]*pgxpool.Pool{recTenant: w.trust}), "syn@1.0.0", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	svc := &intake.Service{Clock: clock.NewManual(recEpoch), PackVersion: "syn@1.0.0", Ports: intake.Ports{Intents: ksIntents{}, Writes: ksWrites{ks}, Capabilities: ksCapabilities{}, Scope: struct{ intake.Scope }{},
		Authority: struct{ intake.Authority }{}, Candidates: struct{ intake.Candidates }{}, Ownership: struct{ intake.Ownership }{}, Evidence: struct{ intake.Evidence }{}, Reconciler: struct{ intake.Reconciler }{},
		Policies: struct{ intake.Policies }{}, Clocks: struct{ intake.Clocks }{}, Confirmations: struct{ intake.Confirmations }{}, Planner: struct{ intake.Planner }{}, Recorder: w.a, Dispatches: struct{ intake.Dispatches }{}}}
	if _, err := w.admin.Exec(recCtx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, recTenant); err != nil {
		t.Fatal(err)
	}
	const callers = 8
	ids := make([]string, callers)
	outs := make([]decide.Outcome, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := svc.Evaluate(recCtx(t), intake.Request{Session: intake.Session{TenantID: recTenant, PrincipalID: ksUser, Role: "person"}, CorrelationID: "corr_ABC123", IntentRef: "int_01J9X3@2", EvidenceSnapshotID: "evs_01ABC", TurnID: recTurn})
			ids[i], outs[i], errs[i] = res.DecisionID, res.Decision.Outcome(), err
			if err == nil {
				errs[i] = res.FailedError
			}
		}()
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if outs[i] != decide.Unknown || ids[i] == "" || ids[i] != ids[0] {
			t.Errorf("caller %d: %s %q; want the one recorded UNKNOWN %q", i, outs[i], ids[i], ids[0])
		}
	}
	var n int
	if err := w.admin.QueryRow(recCtx(t), `SELECT count(*) FROM decision_record`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d decision records (%v), want 1", n, err)
	}
	if _, grants, _ := w.rows(t); grants != 0 {
		t.Errorf("%d grants under the switch, want 0", grants)
	}
}
