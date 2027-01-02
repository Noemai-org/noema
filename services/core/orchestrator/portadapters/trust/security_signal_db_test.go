package trustport

// TRU-14, A2411, A2507 (REQ-TRU-001, REQ-AUD-001; INV-01, INV-03, EC-E16; SYNTHETIC): a security signal through the real Recorder and the real chain. A proven signal is one recorded REJECT (a signed
// decision-record.v5, its DECISION_MADE and its TRUST_REFUSED), under the kill switch too; an unresolved one is one recorded UNKNOWN hold. Neither has a grant, and the chain verifies.

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// openCaps registers the one capability and never prohibits it, so that nothing at T4 to T6 has anything to refuse.
type openCaps struct{ intake.Capabilities }

func (openCaps) Requested(context.Context, intake.AdmittedIntent) (intake.Capability, bool, error) {
	return intake.Capability{ID: "syn.cap.write", Registered: true}, true, nil
}

type sigFake struct{ state intake.SignalState }

func (s sigFake) Signal(context.Context, intake.SignalQuery) (intake.SignalState, error) {
	return s.state, nil
}

func TestA2411ASecuritySignalIsRecordedAsADecisionRecordV5(t *testing.T) {
	for _, c := range []struct {
		name    string
		state   intake.SignalState
		outcome decide.Outcome
		events  []string
	}{
		{"proven", intake.SignalProven, decide.Reject, []string{"DECISION_MADE", "TRUST_REFUSED"}},
		{"unresolved", intake.SignalUnresolved, decide.Unknown, []string{"DECISION_MADE"}},
	} {
		for _, switchOn := range []bool{false, true} {
			w := newRecWorld(t)
			ks, err := NewKillSwitch(PoolsOf(map[string]*pgxpool.Pool{recTenant: w.trust}), "syn@1.0.0", 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			svc := ksService(w, ks, false)
			svc.Ports.Capabilities = openCaps{}
			svc.Signals = sigFake{c.state}
			if _, err := w.admin.Exec(recCtx(t), `UPDATE tenant SET kill_switch = $2 WHERE tenant_id = $1`, recTenant, switchOn); err != nil {
				t.Fatal(err)
			}
			res, err := svc.Evaluate(recCtx(t), intake.Request{Session: intake.Session{TenantID: recTenant, PrincipalID: ksUser, Role: "person"}, CorrelationID: "corr_ABC123", IntentRef: "int_01J9X3@2", EvidenceSnapshotID: "evs_01ABC", TurnID: recTurn})
			if err != nil || res.FailedError != nil {
				t.Fatalf("%s: %v %v", c.name, err, res.FailedError)
			}
			if res.Decision.Outcome() != c.outcome || res.DecisionID == "" || len(res.GrantIDs) != 0 {
				t.Fatalf("%s, switch %v: %s %q grants %v; want a recorded %s and no grant", c.name, switchOn, res.Decision.Outcome(), res.DecisionID, res.GrantIDs, c.outcome)
			}
			var version, reasons string
			if err := w.admin.QueryRow(recCtx(t), `SELECT json ->> 'schema_version', json ->> 'reason_codes' FROM decision_record WHERE decision_id = $1`, res.DecisionID).Scan(&version, &reasons); err != nil {
				t.Fatal(err)
			}
			wantVersion, wantReasons := "5.0", `["SECURITY_SIGNAL"]`
			if c.state == intake.SignalUnresolved && switchOn { // both are holds: the switch's own stop is the one that stands, as it always was
				wantVersion, wantReasons = "2.0", `["WRITES_DISABLED"]`
			}
			if version != wantVersion || reasons != wantReasons {
				t.Errorf("%s, switch %v: the record says %s %s, want %s %s", c.name, switchOn, version, reasons, wantVersion, wantReasons)
			}
			rows, err := chain.ReadChain(recCtx(t), w.reader)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, r := range rows {
				got = append(got, r.EventType)
			}
			if len(got) != len(c.events) {
				t.Fatalf("%s, switch %v: the Record holds %v, want %v", c.name, switchOn, got, c.events)
			}
			for i := range got {
				if got[i] != c.events[i] {
					t.Errorf("%s, switch %v: the Record holds %v, want %v", c.name, switchOn, got, c.events)
				}
			}
			if _, grants, _ := w.rows(t); grants != 0 {
				t.Errorf("%s: %d grants", c.name, grants)
			}
			// The proof is readable: the reconstruction of the correlation is served, and a refusal of major 7 is served with its reason, not dropped (R17).
			res2, err := reconstruct.BuildWith(recCtx(t), w.reader, recTenant, "corr_ABC123", reconstruct.Options{Payloads: true})
			if err != nil {
				t.Errorf("%s, switch %v: the reconstruction of the correlation is not served: %v", c.name, switchOn, err)
			}
			if c.outcome == decide.Reject {
				for _, r := range rows {
					if r.EventType == "TRUST_REFUSED" && r.SchemaVersion != "7.0" {
						t.Errorf("%s, switch %v: TRUST_REFUSED is written at %s, want 7.0 (the reason is a code of enums.v7)", c.name, switchOn, r.SchemaVersion)
					}
				}
				if res2.Omitted != 0 || res2.Dropped != 0 || !strings.Contains(string(res2.Body), `"SECURITY_SIGNAL"`) {
					t.Errorf("%s, switch %v: the reconstruction omitted %d and dropped %d payloads, or does not state the reason", c.name, switchOn, res2.Omitted, res2.Dropped)
				}
			}
		}
	}
}

// O4 (A2431), A2161 (REQ-TRU-001; INV-03, INV-21): the same held request asked again is the same one decision, and the same request asked at the same moment by several callers is also one decision: the
// Record holds one decision for each key, so a duplicate answer is not a second hold and never a second grant. Real PostgreSQL.
func TestA2411TheSameHoldAskedTwiceAndAtOnceIsOneDecision(t *testing.T) {
	for name, ask := range map[string]func(*testing.T, func() (intake.Result, error)) []string{
		"asked twice in turn": func(t *testing.T, one func() (intake.Result, error)) []string {
			var ids []string
			for i := 0; i < 2; i++ {
				res, err := one()
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, res.DecisionID)
			}
			return ids
		},
		"asked at once by eight callers": func(t *testing.T, one func() (intake.Result, error)) []string {
			ids := make([]string, 8)
			errs := make([]error, 8)
			var wg sync.WaitGroup
			for i := range ids {
				wg.Add(1)
				go func() {
					defer wg.Done()
					res, err := one()
					ids[i], errs[i] = res.DecisionID, err
				}()
			}
			wg.Wait()
			for _, err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			return ids
		},
	} {
		w := newRecWorld(t)
		ks, err := NewKillSwitch(PoolsOf(map[string]*pgxpool.Pool{recTenant: w.trust}), "syn@1.0.0", 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		svc := ksService(w, ks, false)
		svc.Ports.Capabilities = openCaps{}
		svc.Signals = sigFake{intake.SignalUnresolved}
		one := func() (intake.Result, error) {
			return svc.Evaluate(recCtx(t), intake.Request{Session: intake.Session{TenantID: recTenant, PrincipalID: ksUser, Role: "person"}, CorrelationID: "corr_ABC123", IntentRef: "int_01J9X3@2", EvidenceSnapshotID: "evs_01ABC", TurnID: recTurn})
		}
		ids := ask(t, one)
		for _, id := range ids {
			if id == "" || id != ids[0] {
				t.Errorf("%s: decision IDs %v, want one and the same", name, ids)
				break
			}
		}
		var n int
		if err := w.admin.QueryRow(recCtx(t), `SELECT count(*) FROM decision_record WHERE outcome = 'UNKNOWN'`).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: %d hold records (%v), want 1", name, n, err)
		}
		if _, grants, _ := w.rows(t); grants != 0 {
			t.Errorf("%s: %d grants", name, grants)
		}
	}
}
