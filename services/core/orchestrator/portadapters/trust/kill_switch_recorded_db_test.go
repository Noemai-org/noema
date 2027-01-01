package trustport

// TRU-14, A2161 (Interim; REQ-OPS-002, REQ-AUD-001, REQ-TRU-007; INV-03, INV-21): a write asked for while the tenant's kill switch is on is one DECISION_MADE that names the switch, however often the turn is
// asked, and the same turn asked after the switch is off has its own decision. The real intake over the real switch, Recorder and PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const ksUser = "usr_01J9X3ABCDEFGHJKMNPQRSTVWX"

type ksIntents struct{ intake.Intents }

func (ksIntents) Get(context.Context, string, string, int) (intake.AdmittedIntent, error) {
	return intake.AdmittedIntent{TenantID: recTenant, IntentID: "int_01J9X3", Version: 2, IntentNode: "syn.node", IntentHash: recHash(10), CorrelationID: "corr_ABC123", PrincipalID: ksUser, View: decide.IntentView{Version: 2}}, nil
}
func (ksIntents) LatestVersion(context.Context, string, string) (int, error) { return 2, nil }
func (ksIntents) Verify(context.Context, intake.AdmittedIntent) error        { return nil }

type ksWrites struct{ *KillSwitch }

func (ksWrites) NeedsWrite(context.Context, intake.AdmittedIntent) (bool, error) { return true, nil }

// ksScope and ksAuthority answer T5 and T6 with yes. With the switch on, the intake asks all three of T4 to T6 before it holds the write (A2381), so none may be left unwired.
type ksScope struct{ intake.Scope }

func (ksScope) InScope(context.Context, string, string) (bool, error) { return true, nil }

type ksAuthority struct{ intake.Authority }

func (ksAuthority) RoleAllowed(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// ksCapabilities prohibits the capability so that the turn is a REJECT at T4: always, or only once the switch is off. A refusal outranks the switch (A2381), so a capability that is prohibited
// with the switch on is refused whatever the switch says; the test of the switch's own decision therefore prohibits it only when the switch is off.
type ksCapabilities struct {
	intake.Capabilities
	ks     *KillSwitch
	always bool
}

func (c ksCapabilities) Requested(ctx context.Context, a intake.AdmittedIntent) (intake.Capability, bool, error) {
	on := c.always
	if !on {
		enabled, err := c.ks.Enabled(ctx, a.TenantID)
		if err != nil {
			return intake.Capability{}, false, err
		}
		on = enabled
	}
	return intake.Capability{ID: "syn.cap.write", Registered: true, Prohibited: on}, true, nil
}

// ksService is the intake of these tests over the real Recorder: the capability is prohibited always, or only while the switch is off.
func ksService(w *recWorld, ks *KillSwitch, always bool) *intake.Service {
	return &intake.Service{Clock: clock.NewManual(recEpoch), PackVersion: "syn@1.0.0", Ports: intake.Ports{Intents: ksIntents{}, Writes: ksWrites{ks}, Capabilities: ksCapabilities{ks: ks, always: always}, Scope: ksScope{},
		Authority: ksAuthority{}, Candidates: struct{ intake.Candidates }{}, Ownership: struct{ intake.Ownership }{}, Evidence: struct{ intake.Evidence }{}, Reconciler: struct{ intake.Reconciler }{},
		Policies: struct{ intake.Policies }{}, Clocks: struct{ intake.Clocks }{}, Confirmations: struct{ intake.Confirmations }{}, Planner: struct{ intake.Planner }{}, Recorder: w.a, Dispatches: struct{ intake.Dispatches }{}}}
}

func TestA2161AWriteUnderTheKillSwitchIsOneDecisionThatNamesItAndTheTurnIsDecidedAgainWhenItIsOff(t *testing.T) {
	w := newRecWorld(t)
	ks, err := NewKillSwitch(PoolsOf(map[string]*pgxpool.Pool{recTenant: w.trust}), "syn@1.0.0", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	svc := ksService(w, ks, false)
	ask := func(on bool) intake.Result {
		t.Helper()
		if _, err := w.admin.Exec(recCtx(t), `UPDATE tenant SET kill_switch = $1 WHERE tenant_id = $2`, on, recTenant); err != nil {
			t.Fatal(err)
		}
		res, err := svc.Evaluate(recCtx(t), intake.Request{Session: intake.Session{TenantID: recTenant, PrincipalID: ksUser, Role: "person"}, CorrelationID: "corr_ABC123", IntentRef: "int_01J9X3@2", EvidenceSnapshotID: "evs_01ABC", TurnID: recTurn})
		if err != nil || res.FailedError != nil {
			t.Fatalf("%v %v", err, res.FailedError)
		}
		return res
	}
	first, again, off, on := ask(true), ask(true), ask(false), ask(true)
	if first.Decision.Outcome() != decide.Unknown || first.DecisionID == "" || again.DecisionID != first.DecisionID || on.DecisionID != first.DecisionID {
		t.Errorf("under the switch: %s %q, %q, %q; want one recorded UNKNOWN", first.Decision.Outcome(), first.DecisionID, again.DecisionID, on.DecisionID)
	}
	if off.Decision.Outcome() != decide.Reject || off.DecisionID == "" || off.DecisionID == first.DecisionID {
		t.Errorf("after the switch: %s %q; want the turn's own decision", off.Decision.Outcome(), off.DecisionID)
	}
	rows, err := chain.ReadChain(recCtx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		var p struct {
			ReasonCodes []string `json:"reason_codes"`
		}
		if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil {
			t.Fatal(err)
		}
		got = append(got, r.EventType+" "+r.ObjectRef+" "+strings.Join(p.ReasonCodes, ","))
	}
	want := []string{"DECISION_MADE " + first.DecisionID + " WRITES_DISABLED", "DECISION_MADE " + off.DecisionID + " PROHIBITED_CAPABILITY", "TRUST_REFUSED " + off.DecisionID + " PROHIBITED_CAPABILITY"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the Record holds %v, want %v", got, want)
	}
	if _, grants, _ := w.rows(t); grants != 0 {
		t.Errorf("%d grants", grants)
	}
}

// A2381 (a refusal outranks a hold): a capability that is prohibited is a REJECT recorded once, with the switch on, and the switch is not named. Same Record, real database.
func TestA2381AProhibitedCapabilityIsRefusedAndRecordedAsARejectUnderTheKillSwitch(t *testing.T) {
	w := newRecWorld(t)
	ks, err := NewKillSwitch(PoolsOf(map[string]*pgxpool.Pool{recTenant: w.trust}), "syn@1.0.0", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	svc := ksService(w, ks, true)
	if _, err := w.admin.Exec(recCtx(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, recTenant); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Evaluate(recCtx(t), intake.Request{Session: intake.Session{TenantID: recTenant, PrincipalID: ksUser, Role: "person"}, CorrelationID: "corr_ABC123", IntentRef: "int_01J9X3@2", EvidenceSnapshotID: "evs_01ABC", TurnID: recTurn})
	if err != nil || res.FailedError != nil {
		t.Fatalf("%v %v", err, res.FailedError)
	}
	if res.Decision.Outcome() != decide.Reject || res.DecisionID == "" || res.Decision.StoppedByKillSwitch() {
		t.Fatalf("a prohibited capability under the switch: %s %q, want a recorded REJECT that does not name the switch", res.Decision.Outcome(), res.DecisionID)
	}
	rows, err := chain.ReadChain(recCtx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		var p struct {
			ReasonCodes []string `json:"reason_codes"`
		}
		if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil {
			t.Fatal(err)
		}
		got = append(got, r.EventType+" "+strings.Join(p.ReasonCodes, ","))
	}
	if want := []string{"DECISION_MADE PROHIBITED_CAPABILITY", "TRUST_REFUSED PROHIBITED_CAPABILITY"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the Record holds %v, want %v", got, want)
	}
	if _, grants, _ := w.rows(t); grants != 0 {
		t.Errorf("%d grants", grants)
	}
}
