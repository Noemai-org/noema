package main

// EXE-18 (REQ-EXE-001, REQ-EXE-010, REQ-TRU-010, REQ-SEC-004; INV-03, INV-12, INV-14; A1853, A1867, A1883, A1884, A1890, A1900; SYNTHETIC): the plan step of a handoff's delivery takes its connector
// from the tenant's setting the handoff was bound to, its key from the handoff, and carries the mark the tier gate reads. What binds it is read from the Record on the tenant's own Execution login.

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const plhRef, plhInvestigation, plhReason = "hof_synthetic0", "inv_synthetic0", "TARGET_FROZEN"

type plhPins struct {
	p   handoffPins
	err error
	got [2]string
}

func (f *plhPins) HandoffStep(_ context.Context, tenantID, decisionID string) (handoffPins, error) {
	f.got = [2]string{tenantID, decisionID}
	return f.p, f.err
}

// plhWorld is a source whose pack delivers handoffs with the grant's capability.
func plhWorld(t *testing.T, hasStatus bool) (*plsWorld, *plhPins) {
	t.Helper()
	w := plsWorldOf(t)
	w.inputs.in.Facts = map[string]string{intake.HandoffRefFact: plhRef, intake.HandoffReasonFact: plhReason}
	w.inputs.in.SubjectRef = "x.subscriber:cu_998822" // no transaction: a handoff may be about anything
	w.facts.f.ConnectorRef, w.facts.f.ConnectorCommand = "the_packs_own", connector.HandoffCommand
	pins := &plhPins{p: handoffPins{HandoffRef: plhRef, ConnectorID: "tenants_desk", InvestigationID: plhInvestigation}}
	d := &packdoc.Handoff{DestinationHasStatus: hasStatus, Steps: []packdoc.HandoffStep{{CapabilityID: w.capID, Archetype: contracts.PackV3ArchetypeBindingsItemArchetypeDELIVERHANDOFF}}}
	w.src.Handoffs = handoffPlans{Declared: d, Pins: pins}
	return w, pins
}

func TestADeliverysStepNamesTheTenantsConnectorAndTheHandoffsKey(t *testing.T) {
	for _, tc := range []struct {
		name      string
		hasStatus bool
		epoch     string
	}{{"a destination with a status", true, "1"}, {"a destination with none", false, plhInvestigation}} {
		w, pins := plhWorld(t, tc.hasStatus)
		w.inputs.in.LogicalResolutionEpoch = plsEpoch(1)
		step, err := w.src.Plan(plsDeadline(t), w.grant)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if step.ConnectorRef != "tenants_desk" || step.ConnectorCommand != connector.HandoffCommand || !step.Handoff || step.GovernedWrite {
			t.Errorf("%s: step %+v; want the tenant's connector, the handoff command and the handoff mark", tc.name, step)
		}
		want := controller.KeyFields{SubjectRef: "cu_998822", LogicalAction: w.capID, ReasonCode: plhReason, PolicyScope: plsPolicyID, LogicalResolutionEpoch: tc.epoch}
		if step.KeyFields != want {
			t.Errorf("%s: key fields %+v, want %+v", tc.name, step.KeyFields, want)
		}
		if pins.got != [2]string{plsTenant, plsDecision} {
			t.Errorf("%s: the pins were read for %v", tc.name, pins.got)
		}
	}
}

func TestAStepThatIsNoDeliveryIsNotTouched(t *testing.T) { // A1884: the other steps of a handoff and every other write keep the pack's connector and the old key
	w, pins := plhWorld(t, true)
	w.inputs.in.SubjectRef, w.inputs.in.LogicalResolutionEpoch = plsSubjectRef, plsEpoch(1)
	w.src.Handoffs.Declared.Steps[0].Archetype = contracts.PackV3ArchetypeBindingsItemArchetypeAPPENDEVIDENCE
	step, err := w.src.Plan(plsDeadline(t), w.grant)
	if err != nil {
		t.Fatal(err)
	}
	if step.Handoff || step.ConnectorRef != "the_packs_own" || step.KeyFields.ReasonCode != packReasons[0] || pins.got != [2]string{} {
		t.Errorf("step %+v, pins read %v; want the pack's own binding, the case reason and no read", step, pins.got)
	}
}

func TestADeliveryThatIsNotHeldWholeIsRefused(t *testing.T) {
	lost := errors.New("synthetic: the read failed")
	for name, tc := range map[string]struct {
		change  func(*plsWorld, *plhPins)
		refused bool // false: a read that failed, which is no refusal
	}{
		"no step of a handoff to a connector": {func(_ *plsWorld, p *plhPins) { p.err = errNoHandoffStep }, true},
		"a read that failed":                  {func(_ *plsWorld, p *plhPins) { p.err = lost }, false},
		"another handoff":                     {func(_ *plsWorld, p *plhPins) { p.p.HandoffRef = "hof_other00" }, true},
		"no handoff on either side":           {func(w *plsWorld, p *plhPins) { p.p.HandoffRef = ""; delete(w.inputs.in.Facts, intake.HandoffRefFact) }, true},
		"no connector":                        {func(_ *plsWorld, p *plhPins) { p.p.ConnectorID = "" }, true},
		"no investigation":                    {func(_ *plsWorld, p *plhPins) { p.p.InvestigationID = "" }, true},
		"no reason":                           {func(w *plsWorld, _ *plhPins) { delete(w.inputs.in.Facts, intake.HandoffReasonFact) }, true},
		"no subject":                          {func(w *plsWorld, _ *plhPins) { w.inputs.in.SubjectRef = "" }, true},
		"no policy":                           {func(w *plsWorld, _ *plhPins) { w.inputs.in.PolicyID = "" }, true},
		"another command":                     {func(w *plsWorld, _ *plhPins) { w.facts.f.ConnectorCommand = "create_reversal" }, true},
		"a governed write": {func(w *plsWorld, _ *plhPins) {
			w.facts.f.GovernedWrite = true
			w.facts.f.Governed = &contracts.CapabilityDescriptorV3GovernedWrite{}
		}, true},
		"no reader": {func(w *plsWorld, _ *plhPins) { w.src.Handoffs.Pins = nil }, true},
	} {
		w, pins := plhWorld(t, false)
		w.inputs.in.LogicalResolutionEpoch = plsEpoch(1)
		tc.change(w, pins)
		step, err := w.src.Plan(plsDeadline(t), w.grant)
		if err == nil || errors.Is(err, errPlanRefused) != tc.refused || step.CapabilityID != "" {
			t.Errorf("%s: step %+v, err %v; want no step", name, step, err)
		}
	}
}

// The pins on a real, migrated PostgreSQL, as the tenant's own Execution login.
func TestTheHandoffsPinsAreReadFromTheTenantsOwnRecord(t *testing.T) {
	w := newEndWorld(t)
	exec := testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", endTenant)
	pins := storePlanInputs{pools: map[string]rowQuerier{endTenant: exec}}
	// allow is Trust's ALLOW of one delivery of the handoff.
	allow := func(corr, suffix, of string, extra map[string]any) string {
		p := map[string]any{"decision_outcome": "ALLOW", "disposition_decision_id": of}
		for k, v := range extra {
			p[k] = v
		}
		appendHandoffDecision(t, w.tr, w.rec, endTenant, corr, suffix, 0, p)
		return "dec_" + suffix
	}
	read := func(decision string) (handoffPins, error) { return pins.HandoffStep(endCtx(t), endTenant, decision) }
	none := func(what, decision string) {
		t.Helper()
		if p, err := read(decision); !errors.Is(err, errNoHandoffStep) || p != (handoffPins{}) {
			t.Errorf("%s: pins %+v, err %v; want none", what, p, err)
		}
	}
	w.seed(t, "inv_pin0001", endCorrelation, "ESCALATING")
	if _, err := w.admin.Exec(endCtx(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_other', 'Synthetic')`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(endCtx(t), `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref)
		SELECT 'ten_other', 'inv_pin0099', input_received_ref, correlation_id, 'RECEIVED', 0, principal_ref, principal_role, authn_ref FROM investigation WHERE investigation_id = 'inv_pin0001'`); err != nil {
		t.Fatal(err) // another tenant's investigation with the same correlation
	}
	ref := w.decide(t, endCorrelation, "pin0001", toChannel, map[string]any{"mode": "GOVERNED"})
	step := allow(endCorrelation, "pin0002", "dec_pin0001", nil)
	want := handoffPins{HandoffRef: ref, ConnectorID: "synthetic_channel", InvestigationID: "inv_pin0001"}
	if p, err := read(step); err != nil || p != want {
		t.Fatalf("pins %+v, err %v; want %+v", p, err, want)
	}
	none("the disposition itself", "dec_pin0001")
	none("a decision that is not there", "dec_pin0009")
	none("a step that was not allowed", allow(endCorrelation, "pin0003", "dec_pin0001", map[string]any{"decision_outcome": "ESCALATE"}))
	none("an ALLOW that follows no handoff", allow(endCorrelation, "pin0004", "dec_pin0002", nil))
	inTx(t, w.adm, func(tx pgx.Tx) error { // another identity writes what only Trust may decide
		_, err := w.rec.Append(endCtx(t), tx, chain.Event{TenantID: endTenant, CorrelationID: endCorrelation, WrittenBy: "admin", Actor: "admin", EventType: "DECISION_MADE", ObjectRef: "dec_pin0012",
			SchemaVersion: "3.0", Payload: map[string]any{"decision_id": "dec_pin0012", "decision_outcome": "ALLOW", "disposition_decision_id": "dec_pin0001"}})
		return err
	})
	none("an ALLOW that Trust did not write", "dec_pin0012")
	none("a step of another correlation", allow("corr_esc0002", "pin0005", "dec_pin0001", nil))
	if _, err := (storePlanInputs{pools: map[string]rowQuerier{"ten_other": exec}}).HandoffStep(endCtx(t), "ten_other", step); !errors.Is(err, errNoHandoffStep) {
		t.Errorf("the login of one tenant asked for another: %v; want none", err)
	}
	if _, err := pins.HandoffStep(endCtx(t), "ten_unknown", step); !errors.Is(err, ErrPlanInputs) {
		t.Errorf("a tenant with no login: %v", err)
	}
	if _, err := pins.HandoffStep(context.Background(), endTenant, step); !errors.Is(err, ErrPlanInputs) {
		t.Errorf("no deadline: %v", err)
	}

	w.decide(t, "corr_esc0003", "pin0006", toChannel, map[string]any{"mode": "SHADOW"}) // makes the next version of the setting
	none("the setting changed since the handoff was decided", step)
	none("a handoff made in SHADOW", allow("corr_esc0003", "pin0007", "dec_pin0006", nil))
	w.decide(t, "corr_esc0004", "pin0008", toConsole, nil)
	none("a handoff for the console only", allow("corr_esc0004", "pin0009", "dec_pin0008", nil))

	w.decide(t, "corr_esc0005", "pin0010", toChannel, nil)
	alone := allow("corr_esc0005", "pin0011", "dec_pin0010", nil)
	if p, err := read(alone); err != nil || p.InvestigationID != "" {
		t.Errorf("no investigation: %+v, %v; want the pins without one", p, err)
	}
	w.seed(t, "inv_pin0005", "corr_esc0005", "ESCALATING")
	w.seed(t, "inv_pin0006", "corr_esc0005", "ESCALATING")
	if p, err := read(alone); err != nil || p.InvestigationID != "" {
		t.Errorf("two investigations: %+v, %v; want neither", p, err)
	}
	var direct int
	if err := exec.QueryRow(endCtx(t), `SELECT count(*) FROM investigation`).Scan(&direct); err == nil {
		t.Error("the Execution login reads the investigations themselves")
	}
}

func plhPack(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/pack.v3/synthetic_handoff.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOnlyTheDeliveryStepOfAPacksHandoffDelivers(t *testing.T) {
	h, err := packdoc.HandoffOf(plhPack(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Deliveries(); len(got) != 1 || got[0] != "syn.act.deliver" {
		t.Errorf("deliveries %v; want the DELIVER_HANDOFF step alone", got)
	}
	if got := (*packdoc.Handoff)(nil).Deliveries(); got != nil {
		t.Errorf("no handoff delivers with %v", got)
	}
}
