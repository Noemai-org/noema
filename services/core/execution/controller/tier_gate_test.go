package controller_test

// EXE-15 (REQ-EXE-010, REQ-OPS-006; INV-33, INV-34, INV-03, AGENT-08, AGENT-16; A884, A1024, A1046; SYNTHETIC): at bind (E5) and again at E7 a governed write checks that the connector's current,
// signed qualification places the command at the tier the decision needs: tier A for an autonomous write, tier B only after a recorded approval (the grant carries the confirmation that was
// spent), tier C never. A shortfall is a refusal with a CONFIRM or a hand-off in the Outcome and never a write. The tier comes from the Qualifier port (the verified record), never from the
// request, the grant or a parameter.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func tierWorld(t *testing.T, q *connector.Qualification) (*World, *controller.Controller) {
	t.Helper()
	w, c := governedWorld(t)
	w.Qual = q
	return w, c
}

func qual(tier connector.Tier, w *World, d time.Duration) *connector.Qualification {
	return &connector.Qualification{Tier: tier, ExpiresAt: w.Clock.Now().Add(d)}
}

func (w *World) setQual(q *connector.Qualification) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Qual = q
}

func autonomousGrant(w *World) controller.SignedGrant {
	now := w.Clock.Now()
	g := w.IssueSlotGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX1", 1)
	w.Store(g)
	return g
}

// approvedGrant is a grant that follows a confirmation Trust spent: the recorded approval of tier B (decision-grant confirmation_event_id).
func approvedGrant(w *World) controller.SignedGrant {
	now := w.Clock.Now()
	g := w.IssueSlotGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX1", 1)
	cfe := contracts.CommonV1ConfirmationEventId("cfe_01SYNTH")
	g.Grant.ConfirmationEventID = &cfe
	g = w.SignWithMessage(g, crypto.GrantV2SigningMessage)
	w.Store(g)
	return g
}

func nothingWritten(t *testing.T, w *World, why string) {
	t.Helper()
	if s := w.Snapshot(); len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Effects) != 0 || len(w.SpendCmds) != 0 {
		t.Fatalf("%s: nothing is spent or dispatched: %+v spends %d", why, s, len(w.SpendCmds))
	}
}

func recordTypes(w *World) []string {
	var out []string
	for _, e := range w.Snapshot().Record {
		out = append(out, e.Type+":"+e.Detail)
	}
	return out
}

func TestATierAQualificationLetsAnAutonomousGovernedWriteDispatchAndIsReadAtBindAndAtE7(t *testing.T) { // REQ-EXE-010
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	g := autonomousGrant(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("%+v %v", out, err)
	}
	want := QualRead{Tenant: TenantID, Connector: "sim-conn", Command: "sim.cmd.create_case"}
	if len(w.QualReads) != 2 || w.QualReads[0] != want || w.QualReads[1] != want {
		t.Fatalf("reads %+v: the qualification is read at bind and again at E7, for the grant's tenant and the plan step's connector and command", w.QualReads)
	}
}

func TestAGovernedWriteThroughAConnectorQualifiedLowerForTheCommandIsNeverDispatched(t *testing.T) { // REQ-EXE-010: a tier-A write does not dispatch through a lower tier
	for _, tc := range []struct {
		name string
		min  string // the capability's minimum tier; "" is A
		qual func(w *World) *connector.Qualification
		want connector.Verdict
	}{
		{"tier B for an autonomous write, under a minimum of B: a CONFIRM", "B", func(w *World) *connector.Qualification { return qual(connector.TierB, w, time.Hour) },
			connector.Verdict{Action: connector.ActionConfirm, Reason: connector.ReasonTierBelow}},
		{"tier B under a minimum of A: refused at bind, a CONFIRM could never be satisfied", "A", func(w *World) *connector.Qualification { return qual(connector.TierB, w, time.Hour) },
			connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierBelow}},
		{"tier C: a hand-off", "", func(w *World) *connector.Qualification { return qual(connector.TierC, w, time.Hour) },
			connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierC}},
		{"no qualification: a hand-off", "", func(*World) *connector.Qualification { return nil },
			connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonMissing}},
		{"an expired qualification: a hand-off", "", func(w *World) *connector.Qualification { return qual(connector.TierA, w, -time.Second) },
			connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonExpired}},
		{"a qualification that ends this instant: a hand-off", "", func(w *World) *connector.Qualification { return qual(connector.TierA, w, 0) },
			connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonExpired}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, c := tierWorld(t, nil)
			w.Qual = tc.qual(w)
			w.MinTier = tc.min
			g := autonomousGrant(w)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Connector != tc.want || out.Receipt != nil {
				t.Fatalf("%+v %v; want a void as a binding mismatch with %+v", out, err, tc.want)
			}
			nothingWritten(t, w, tc.name)
			if got := recordTypes(w); len(got) != 1 || got[0] != "GRANT_VOIDED:BINDING_MISMATCH" {
				t.Errorf("Record %v: the refusal is one GRANT_VOIDED, which sends a RecoveryRequest to Trust", got)
			}
			if len(w.Recovery) != 1 {
				t.Errorf("recovery requests %v, want one for the grant", w.Recovery)
			}
		})
	}
}

func TestTierBDispatchesOnlyAfterARecordedApproval(t *testing.T) { // INV-34: tier B needs a human approval for each write
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierB, w, time.Hour)
	w.MinTier = "B"
	g := approvedGrant(w)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("a tier B connector with a recorded approval and a minimum of B: %+v %v", out, err)
	}
	w2, c2 := tierWorld(t, nil)
	w2.Qual = qual(connector.TierB, w2, time.Hour)
	w2.MinTier = "B"
	g2 := autonomousGrant(w2)
	out, err := c2.Execute(ctx(t), TenantID, g2.Grant.GrantID)
	if err != nil || out.Receipt != nil || out.Connector.Action != connector.ActionConfirm {
		t.Fatalf("without a recorded approval a tier B write is a CONFIRM, never a write: %+v %v", out, err)
	}
	nothingWritten(t, w2, "tier B without an approval")
}

func TestAnApprovalNeverLiftsATierThatIsBelowTheCapabilitysMinimum(t *testing.T) { // REQ-EXE-010: a connector below the capability's minimum tier is refused at bind
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierB, w, time.Hour)
	w.MinTier = "A"
	g := approvedGrant(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	want := connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierBelow}
	if err != nil || out.Void != controller.VoidBindingMismatch || out.Connector != want {
		t.Fatalf("%+v %v; want a refusal at bind with %+v: an approval does not make a tier B connector tier A", out, err, want)
	}
	nothingWritten(t, w, "a minimum tier of A over a tier B connector")
}

func TestAMinimumOfCLetsATierCWriteReachTheGateAndTheGateHandsItOff(t *testing.T) { // tier C never dispatches, whatever the capability's minimum
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierC, w, time.Hour)
	w.MinTier = "C"
	g := approvedGrant(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Connector.Action != connector.ActionWorkOrder || out.Connector.Reason != connector.ReasonTierC {
		t.Fatalf("%+v %v", out, err)
	}
	nothingWritten(t, w, "tier C")
}

func TestAQualificationThatLapsesBetweenBindAndE7IsARefusalAtE7(t *testing.T) { // REQ-EXE-010: "at bind and at E7"
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	c.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE6 {
			w.setQual(qual(connector.TierC, w, time.Hour)) // re-qualified lower after E5 read tier A
		}
		return nil
	}
	g := autonomousGrant(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidStateChanged || out.Connector.Reason != connector.ReasonTierC || out.Receipt != nil {
		t.Fatalf("%+v %v; want a void as a changed state with the hand-off", out, err)
	}
	nothingWritten(t, w, "a qualification lowered after bind")
	if len(w.QualReads) != 2 {
		t.Errorf("reads %d, want one at bind and one at E7", len(w.QualReads))
	}
	got := recordTypes(w)
	if len(got) != 2 || got[0] != "REVALIDATION_FAILED:" || got[1] != "GRANT_VOIDED:STATE_CHANGED" { // A1154: the shortfall is the event's reason member, not free text in Detail
		t.Errorf("Record %v: REVALIDATION_FAILED names the shortfall, then the grant is voided", got)
	}
}

func TestAQualificationThatCannotBeReadIsNeverADispatch(t *testing.T) { // INV-03: fail closed
	t.Run("at bind: the protocol cannot complete and nothing is spent", func(t *testing.T) {
		w, c := tierWorld(t, nil)
		w.QualErr = errors.New("synthetic read failure")
		g := autonomousGrant(w)
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err == nil || out.Receipt != nil || out.Void != "" {
			t.Fatalf("%+v %v; want an error and no void", out, err)
		}
		nothingWritten(t, w, "an unreadable qualification at bind")
		if st := w.Snapshot().Status[g.Grant.GrantID]; st != "" && st != "ISSUED" {
			t.Errorf("the grant is %s, want it left ISSUED", st)
		}
	})
	t.Run("at E7: the read that cannot be made voids the grant", func(t *testing.T) {
		w, c := tierWorld(t, nil)
		w.Qual = qual(connector.TierA, w, time.Hour)
		c.Boundary = func(p controller.Point) error {
			if p == controller.PointAfterE6 {
				w.mu.Lock()
				w.QualErr = errors.New("synthetic read failure")
				w.mu.Unlock()
			}
			return nil
		}
		g := autonomousGrant(w)
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Void != controller.VoidRevalidationFailed || out.Receipt != nil {
			t.Fatalf("%+v %v", out, err)
		}
		nothingWritten(t, w, "an unreadable qualification at E7")
	})
}

func TestAGovernedWriteThatTheRuntimeCannotBindToAConnectorIsRefusedAtBind(t *testing.T) { // INV-03, INV-14: no connector, no command or no minimum tier means no write
	for name, mut := range map[string]func(*World, *controller.Controller){
		"no Qualifier on the Controller": func(_ *World, c *controller.Controller) { c.Quals = nil },
	} {
		t.Run(name, func(t *testing.T) {
			w, c := tierWorld(t, nil)
			w.Qual = qual(connector.TierA, w, time.Hour)
			mut(w, c)
			g := autonomousGrant(w)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
				t.Fatalf("%+v %v", out, err)
			}
			nothingWritten(t, w, name)
		})
	}
	for name, minTier := range map[string]string{"an unknown minimum tier": "D", "a lower-case minimum tier": "a"} {
		t.Run(name, func(t *testing.T) {
			w, c := tierWorld(t, nil)
			w.Qual = qual(connector.TierA, w, time.Hour)
			w.MinTier = minTier
			g := autonomousGrant(w)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
				t.Fatalf("%+v %v", out, err)
			}
			nothingWritten(t, w, name)
		})
	}
}

// stepWithout is a Binder that returns the world's step with a part of the connector binding removed.
type stepWithout struct {
	*World
	drop func(*controller.PlanStep)
}

func (s stepWithout) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	p, err := s.World.Plan(ctx, g)
	s.drop(&p)
	return p, err
}

func TestAGovernedStepWithNoConnectorOrNoCommandIsRefusedAtBind(t *testing.T) { // INV-03
	for name, drop := range map[string]func(*controller.PlanStep){
		"no connector": func(p *controller.PlanStep) { p.ConnectorRef = "" },
		"no command":   func(p *controller.PlanStep) { p.ConnectorCommand = "" },
		"no minimum":   func(p *controller.PlanStep) { p.MinConnectorTier = "" },
	} {
		t.Run(name, func(t *testing.T) {
			w, c := tierWorld(t, nil)
			w.Qual = qual(connector.TierA, w, time.Hour)
			c.Bind = stepWithout{World: w, drop: drop}
			g := autonomousGrant(w)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil || len(w.QualReads) != 0 {
				t.Fatalf("%+v %v reads %d: a step with no connector binding is refused before any read", out, err, len(w.QualReads))
			}
			nothingWritten(t, w, name)
		})
	}
}

// EXE-16, A2312 (REQ-EXE-010, REQ-EXE-011; INV-03, AGENT-16; OD-P-341): the check is general. A write whose descriptor declares no governed write is qualified like any other: at bind, at E7 and in the
// spend. A step with no connector, no command or no minimum tier has nothing to be qualified against and is refused; a missing minimum is never read as "no check".
func TestEveryWriteIsQualifiedWhateverItsDescriptorDeclares(t *testing.T) {
	for name, tc := range map[string]struct {
		tier connector.Tier // "" is no record
		drop func(*controller.PlanStep)
		want bool // dispatched
	}{
		"tier A":          {connector.TierA, nil, true},
		"tier B":          {connector.TierB, nil, false},
		"tier C":          {connector.TierC, nil, false},
		"no record":       {"", nil, false},
		"no connector":    {connector.TierA, func(p *controller.PlanStep) { p.ConnectorRef = "" }, false},
		"no command":      {connector.TierA, func(p *controller.PlanStep) { p.ConnectorCommand = "" }, false},
		"no minimum tier": {connector.TierA, func(p *controller.PlanStep) { p.MinConnectorTier = "" }, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := setup(t)
			c.Quals, c.Bind = w, ungoverned{World: w, drop: tc.drop}
			w.setQual(nil)
			if tc.tier != "" {
				w.setQual(qual(tc.tier, w, time.Hour))
			}
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.want {
				if out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
					t.Fatalf("%+v; want the grant void at bind", out)
				}
				nothingWritten(t, w, name)
				return
			}
			if out.Receipt == nil || len(w.QualReads) != 2 || len(w.SpendCmds) != 1 || w.SpendCmds[0].Tier.Min != connector.TierA {
				t.Fatalf("%+v reads %d spends %+v; want one write, qualified at bind and at E7, and the check handed to the spend", out, len(w.QualReads), w.SpendCmds)
			}
			if w.SpendCmds[0].GovernedWrite || w.SpendCmds[0].Facts != nil {
				t.Fatalf("spend %+v: a step that is no governed write reserves no slot and records no slot facts", w.SpendCmds[0])
			}
		})
	}
}

// ungoverned is the world's plan with a connector and no declared governed write.
type ungoverned struct {
	*World
	drop func(*controller.PlanStep)
}

func (u ungoverned) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	p, err := u.World.Plan(ctx, g)
	p.GovernedWrite, p.ConnectorRef, p.ConnectorCommand, p.MinConnectorTier = false, "sim-conn", "sim.cmd.create_case", "A"
	if u.drop != nil {
		u.drop(&p)
	}
	return p, err
}

func TestAVoidedGrantIsNeverRevivedByALaterQualification(t *testing.T) { // AGENT-08: a refused grant is not retried; a new write needs a new grant
	w, c := tierWorld(t, nil)
	w.Qual = nil
	g := autonomousGrant(w)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Void != controller.VoidBindingMismatch {
		t.Fatalf("%+v %v", out, err)
	}
	w.setQual(qual(connector.TierA, w, time.Hour)) // qualified a moment later
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt != nil {
		t.Fatalf("%+v %v: a voided grant is never revived by a later qualification", out, err)
	}
	if s := w.Snapshot(); !out.Replayed || len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Effects) != 0 {
		t.Fatalf("%+v: the spend store answers a replay for a void grant, and nothing is spent or dispatched: %+v", out, s)
	}
	if !strings.Contains(strings.Join(recordTypes(w), "|"), "GRANT_VOIDED:BINDING_MISMATCH") {
		t.Errorf("Record %v", recordTypes(w))
	}
}

func refusalEvents(w *World) []RecordEntry {
	var out []RecordEntry
	for _, e := range w.Snapshot().Record {
		if e.Reason != "" {
			out = append(out, e)
		}
	}
	return out
}

// A1154, A1182 (REQ-EXE-010; record-event.v4 minor 4.5): a connector that is steadily tier C refuses the write at bind, and the refusal is one Record event, the void, whose reason is the contract's
// CONNECTOR_TIER_INSUFFICIENT (the gate's own CONNECTOR_TIER_C maps to it; no new code) and whose capability is the refused step's.
func TestASteadilyTierCConnectorsWriteIsRefusedAtBindWithOneEventThatNamesItsReasonAndCapability(t *testing.T) {
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierC, w, time.Hour)
	g := autonomousGrant(w)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidBindingMismatch || out.Connector.Reason != connector.ReasonTierC {
		t.Fatalf("%+v %v", out, err)
	}
	nothingWritten(t, w, "tier C at bind")
	got := refusalEvents(w)
	if len(got) != 1 || got[0].Type != "GRANT_VOIDED" || got[0].Reason != "CONNECTOR_TIER_INSUFFICIENT" || got[0].CapabilityID != g.Grant.CapabilityID {
		t.Fatalf("events with a reason: %+v, want one GRANT_VOIDED with CONNECTOR_TIER_INSUFFICIENT and the capability %s", got, g.Grant.CapabilityID)
	}
}

// A1154: the same connector re-qualified to tier C after bind is refused at E7: one REVALIDATION_FAILED carries the reason and the capability; the void that follows carries none, so the Record
// holds the refusal once.
func TestAConnectorThatBecomesTierCAfterBindIsRefusedAtE7WithOneEventThatNamesItsReasonAndCapability(t *testing.T) {
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	c.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE6 {
			w.setQual(qual(connector.TierC, w, time.Hour))
		}
		return nil
	}
	g := autonomousGrant(w)
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	got := refusalEvents(w)
	if len(got) != 1 || got[0].Type != "REVALIDATION_FAILED" || got[0].Reason != "CONNECTOR_TIER_INSUFFICIENT" || got[0].CapabilityID != g.Grant.CapabilityID {
		t.Fatalf("events with a reason: %+v, want one REVALIDATION_FAILED with CONNECTOR_TIER_INSUFFICIENT and the capability %s", got, g.Grant.CapabilityID)
	}
}

// A1154: a fact that changed at E7 is the other cause of REVALIDATION_FAILED; its reason is the contract's EVIDENCE_STALE, and the capability is the step's.
func TestARevalidationThatFindsAChangedFactWritesEvidenceStaleAndTheCapability(t *testing.T) {
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	w.Mutate(func(w *World) { w.RevalChanged = []string{"ownership"} })
	g := autonomousGrant(w)
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	got := refusalEvents(w)
	if len(got) != 1 || got[0].Type != "REVALIDATION_FAILED" || got[0].Reason != "EVIDENCE_STALE" || got[0].CapabilityID != g.Grant.CapabilityID {
		t.Fatalf("events with a reason: %+v, want one REVALIDATION_FAILED with EVIDENCE_STALE and the capability %s", got, g.Grant.CapabilityID)
	}
}

// A1193(c), A1202 (record-event.v4 minor 4.5): the REVALIDATION_FAILED of a changed fact names the fact kind that changed, and only its name (AGENT-13); the tier refusal names none.
func TestARevalidationThatFindsAChangedFactNamesTheFactKindAndATierRefusalNamesNone(t *testing.T) {
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	w.Mutate(func(w *World) { w.RevalChanged = []string{"ownership", "case_version"} })
	g := autonomousGrant(w)
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	got := refusalEvents(w)
	if len(got) != 1 || got[0].ChangedFact != "ownership" {
		t.Fatalf("events with a reason: %+v, want one REVALIDATION_FAILED naming the first changed fact, ownership", got)
	}
}

// A1207 (5): the member names the first changed fact in the order the pack declares the capability's revalidation reads, not the order the revalidator happened to find them. A changed fact the pack
// does not declare comes after the declared ones, in the revalidator's order; with no declared reads the revalidator's order stands.
func TestTheChangedFactNamedIsTheFirstInThePacksDeclaredOrder(t *testing.T) {
	for _, c := range []struct {
		name           string
		reads, changed []string
		want           string
	}{
		{"declared order wins over found order", []string{"case_version", "ownership"}, []string{"ownership", "case_version"}, "case_version"},
		{"an undeclared fact comes after the declared ones", []string{"case_version"}, []string{"ownership", "case_version"}, "case_version"},
		{"none declared among the changed: the revalidator's order", []string{"elsewhere"}, []string{"ownership", "case_version"}, "ownership"},
		{"no declared reads: the revalidator's order", nil, []string{"ownership", "case_version"}, "ownership"},
	} {
		w, ctl := tierWorld(t, nil)
		w.Qual = qual(connector.TierA, w, time.Hour)
		w.Mutate(func(w *World) { w.RevalChanged, w.PlanReads = c.changed, c.reads })
		g := autonomousGrant(w)
		if _, err := ctl.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
			t.Fatal(err)
		}
		got := refusalEvents(w)
		if len(got) != 1 || got[0].ChangedFact != c.want {
			t.Errorf("%s: events %+v, want changed_fact %q", c.name, got, c.want)
		}
	}
}

// A minimum the contract does not name is never a default (AGENT-16, INV-03): a check that holds one answers a work order, whatever the qualification it is given.
func TestACheckWithNoNamedMinimumTierIsAWorkOrderWhateverTheQualification(t *testing.T) { // REQ-EXE-010
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	q := &connector.Qualification{Tier: connector.TierA, ExpiresAt: now.Add(time.Hour)}
	for _, min := range []connector.Tier{"", "D", "a"} {
		v, _ := controller.TierCheck{ConnectorRef: "syn-connector", Command: "apply", Min: min, Need: connector.NeedAutonomous}.Judge(q, now)
		if v.Action != connector.ActionWorkOrder || v.Reason != connector.ReasonUnknownTier {
			t.Errorf("minimum %q: %+v; want a work order for an unknown tier", min, v)
		}
	}
}
