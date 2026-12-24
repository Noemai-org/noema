package controller_test

// EXE-18 (A1880 as corrected by A1889, A1890; REQ-EXE-010; INV-03, INV-14, INV-34, AGENT-08; SYNTHETIC): a handoff step dispatches without the tier rule only when the signed record of its own
// connector and command qualifies it, at bind (E5) and again at E7. A plan step that merely claims to be a handoff gains nothing.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// handoffWorld is a World whose stored step is a handoff through a tier C connector; mut changes the step.
func handoffWorld(t *testing.T, mut func(*controller.PlanStep)) (*World, *controller.Controller, controller.SignedGrant) {
	t.Helper()
	w, c, g := setup(t)
	c.Quals = w
	w.Qual = handoffQual(w)
	c.Bind = stepWithout{World: w, drop: func(p *controller.PlanStep) {
		p.Handoff, p.ConnectorRef, p.ConnectorCommand, p.MinConnectorTier = true, "sim-conn", connector.HandoffCommand, ""
		if mut != nil {
			mut(p)
		}
	}}
	return w, c, g
}

func handoffQual(w *World) *connector.Qualification {
	return &connector.Qualification{Tier: connector.TierC, ExpiresAt: w.Clock.Now().Add(time.Hour), SafetyChecksPassed: true, VerifiedIndependently: true}
}

func TestAQualifiedHandoffDispatchesThroughATierCConnectorAndIsReadTwice(t *testing.T) { // A1889
	w, c, g := handoffWorld(t, nil)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("%+v %v", out, err)
	}
	want := QualRead{Tenant: TenantID, Connector: "sim-conn", Command: connector.HandoffCommand}
	if len(w.QualReads) != 2 || w.QualReads[0] != want || w.QualReads[1] != want {
		t.Fatalf("reads %+v: the record is read at bind and again at E7", w.QualReads)
	}
	if len(w.SpendCmds) != 1 || w.SpendCmds[0].GovernedWrite || w.SpendCmds[0].Facts != nil {
		t.Fatalf("spend %+v: a handoff takes no slot and records no tier facts", w.SpendCmds)
	}
}

func TestAHandoffWithoutItsQualificationIsNeverSent(t *testing.T) { // INV-03, INV-34: no send and no fallback
	for name, tc := range map[string]struct {
		qual func(*World) *connector.Qualification
		want connector.Reason
	}{
		"no record, or one that does not verify": {func(*World) *connector.Qualification { return nil }, connector.ReasonMissing},
		"an expired record": {func(w *World) *connector.Qualification {
			q := handoffQual(w)
			q.ExpiresAt = w.Clock.Now()
			return q
		}, connector.ReasonExpired},
		"a safety check failed": {func(w *World) *connector.Qualification {
			q := handoffQual(w)
			q.SafetyChecksPassed = false
			return q
		}, connector.ReasonHandoffUnqualified},
		"no independent verification": {func(w *World) *connector.Qualification {
			q := handoffQual(w)
			q.VerifiedIndependently = false
			return q
		}, connector.ReasonHandoffUnqualified},
		"tier A with neither statement": {func(w *World) *connector.Qualification { return qual(connector.TierA, w, time.Hour) }, connector.ReasonHandoffUnqualified},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := handoffWorld(t, nil)
			w.Qual = tc.qual(w)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			want := connector.Verdict{Action: connector.ActionWorkOrder, Reason: tc.want}
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Connector != want || out.Receipt != nil {
				t.Fatalf("%+v %v; want a void with %+v", out, err, want)
			}
			nothingWritten(t, w, name)
			if len(w.Recovery) != 1 {
				t.Errorf("recovery requests %v, want one", w.Recovery)
			}
			w.setQual(handoffQual(w)) // AGENT-08: the refused grant is not revived by a later record
			if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt != nil {
				t.Fatalf("the voided grant ran again: %+v %v", out, err)
			}
			if s := w.Snapshot(); len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Effects) != 0 { // the spend transaction itself refuses the void grant
				t.Fatalf("%s, presented again: %+v", name, s)
			}
		})
	}
}

func TestAHandoffQualificationLostBetweenBindAndE7StopsTheSend(t *testing.T) { // REQ-EXE-010: at bind and at E7
	for name, tc := range map[string]struct {
		change func(*World)
		want   controller.VoidReason
	}{
		"a new record says a check failed": {func(w *World) {
			q := handoffQual(w)
			q.SafetyChecksPassed = false
			w.setQual(q)
		}, controller.VoidStateChanged},
		"the record is gone": {func(w *World) { w.setQual(nil) }, controller.VoidStateChanged},
		"the record cannot be read": {func(w *World) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.QualErr = errors.New("synthetic read failure")
		}, controller.VoidRevalidationFailed},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := handoffWorld(t, nil)
			c.Boundary = func(p controller.Point) error {
				if p == controller.PointAfterE6 {
					tc.change(w)
				}
				return nil
			}
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != tc.want || out.Receipt != nil {
				t.Fatalf("%+v %v; want a void as %s", out, err, tc.want)
			}
			nothingWritten(t, w, name)
		})
	}
}

func TestAHandoffWhoseRecordCannotBeReadAtBindIsNotSent(t *testing.T) { // INV-03
	w, c, g := handoffWorld(t, nil)
	w.QualErr = errors.New("synthetic read failure")
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err == nil || out.Receipt != nil {
		t.Fatalf("%+v %v; want an error", out, err)
	}
	nothingWritten(t, w, "an unreadable record")
}

func TestClaimingTheHandoffArchetypeChangesNothing(t *testing.T) { // A1890: the exemption is the record's, never the pack's
	for name, tc := range map[string]struct {
		mut   func(*controller.PlanStep)
		noQ   bool
		reads int
	}{
		"another command labelled a handoff": {mut: func(p *controller.PlanStep) { p.ConnectorCommand = "sim.cmd.create_case" }},
		"no command":                         {mut: func(p *controller.PlanStep) { p.ConnectorCommand = "" }},
		"no connector":                       {mut: func(p *controller.PlanStep) { p.ConnectorRef = "" }},
		"no Qualifier on the Controller":     {mut: func(*controller.PlanStep) {}, noQ: true},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := handoffWorld(t, tc.mut)
			if tc.noQ {
				c.Quals = nil
			}
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil || len(w.QualReads) != 0 {
				t.Fatalf("%+v %v reads %d; want a refusal before any read", out, err, len(w.QualReads))
			}
			nothingWritten(t, w, name)
		})
	}
	t.Run("a governed write labelled a handoff keeps its tier rule", func(t *testing.T) {
		w, c := governedWorld(t)
		w.Qual = handoffQual(w)
		c.Bind = stepWithout{World: w, drop: func(p *controller.PlanStep) { p.Handoff, p.ConnectorCommand = true, connector.HandoffCommand }}
		g := autonomousGrant(w)
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if want := (connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierC}); err != nil || out.Connector != want || out.Receipt != nil {
			t.Fatalf("%+v %v; want the tier rule's %+v", out, err, want)
		}
		nothingWritten(t, w, "a governed write labelled a handoff")
	})
	t.Run("the handoff command without the label is checked all the same", func(t *testing.T) {
		w, c, g := handoffWorld(t, func(p *controller.PlanStep) { p.Handoff = false })
		w.Qual = nil
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Void != controller.VoidBindingMismatch || out.Connector.Reason != connector.ReasonMissing {
			t.Fatalf("%+v %v; want the record asked for", out, err)
		}
		nothingWritten(t, w, "an unlabelled handoff command")
	})
}

// recordsByCommand answers only for the command it holds a record of, as the qualification table does.
type recordsByCommand map[string]*connector.Qualification

func (r recordsByCommand) Qualification(_ context.Context, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	return r[tenantID+"|"+connectorRef+"|"+command], nil
}

func TestTheRecordOfAnotherConnectorCommandOrTenantDoesNotServe(t *testing.T) { // INV-34, REQ-SEC-004
	for _, key := range []string{"ten_other|sim-conn|" + connector.HandoffCommand, TenantID + "|other-conn|" + connector.HandoffCommand, TenantID + "|sim-conn|x.other"} {
		w, c, g := handoffWorld(t, nil)
		c.Quals = recordsByCommand{key: handoffQual(w)}
		if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt != nil || out.Connector.Reason != connector.ReasonMissing {
			t.Fatalf("%s: %+v %v", key, out, err)
		}
		nothingWritten(t, w, key)
	}
}

// sentTo keeps the requests that reach the target.
type sentTo struct {
	next controller.Dispatcher
	got  []controller.DispatchRequest
}

func (s *sentTo) Dispatch(ctx context.Context, r controller.DispatchRequest) controller.TransportResult {
	s.got = append(s.got, r)
	return s.next.Dispatch(ctx, r)
}

func TestTheSendNamesTheConnectorWhoseRecordWasRead(t *testing.T) { // REQ-EXE-010, REQ-SEC-004: never another one
	w, c, g := handoffWorld(t, nil)
	out := &sentTo{next: c.Out}
	c.Out = out
	if _, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil {
		t.Fatal(err)
	}
	if len(out.got) != 1 || len(w.QualReads) == 0 || out.got[0].ConnectorRef != w.QualReads[0].Connector {
		t.Errorf("sent %+v after reading %+v; want one send to the same connector", out.got, w.QualReads)
	}
}
