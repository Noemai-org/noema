package ledger_test

// EXE-16 (REQ-EXE-010, REQ-EXE-001; INV-03, INV-34, AGENT-16; Codex's review of noema#1905): the spend asks the tier gate again in its own transaction, of the connector and command it is given. Any
// answer but a dispatch, a read that fails and a missing reader leave nothing spent. SYNTHETIC data only.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// qualAnswers answers the spend's read and notes what was asked and in which transaction.
type qualAnswers struct {
	q         *connector.Qualification
	err       error
	asked     []string
	isolation string
}

func (a *qualAnswers) QualificationIn(ctx context.Context, tx pgx.Tx, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	a.asked = append(a.asked, tenantID+" "+connectorRef+" "+command)
	if err := tx.QueryRow(ctx, `SHOW transaction_isolation`).Scan(&a.isolation); err != nil {
		return nil, err
	}
	return a.q, a.err
}

func tierCheck(need connector.Need, min connector.Tier) *controller.TierCheck {
	return &controller.TierCheck{ConnectorRef: "sim-conn", Command: "sim.cmd", Min: min, Need: need}
}

func TestASpendWhoseConnectorNoLongerQualifiesWritesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		tier  connector.Tier
		valid time.Duration
		check *controller.TierCheck
		want  connector.Verdict
	}{
		"tier C":                           {connector.TierC, time.Hour, tierCheck(connector.NeedApproved, "B"), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierC}},
		"below the minimum":                {connector.TierB, time.Hour, tierCheck(connector.NeedApproved, "A"), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierBelow}},
		"tier B with no recorded approval": {connector.TierB, time.Hour, tierCheck(connector.NeedAutonomous, "B"), connector.Verdict{Action: connector.ActionConfirm, Reason: connector.ReasonTierBelow}},
		"expired at this very moment":      {connector.TierA, 0, tierCheck(connector.NeedApproved, "B"), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonExpired}},
		"no record":                        {"", 0, tierCheck(connector.NeedApproved, "B"), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonMissing}},
		"no minimum":                       {connector.TierA, time.Hour, tierCheck(connector.NeedApproved, ""), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonUnknownTier}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			a := &qualAnswers{}
			if tc.tier != "" {
				a.q = &connector.Qualification{Tier: tc.tier, ExpiresAt: w.clk.Now().Add(tc.valid)}
			}
			w.led.Quals = a
			g := w.issue(t, 1)
			cmd := spendOf(g)
			cmd.Tier = tc.check
			res, err := w.led.Spend(ctx(t), cmd)
			if err != nil || res != (controller.SpendResult{TierRefusal: tc.want}) {
				t.Errorf("%+v, %v; want only the refusal %+v", res, err, tc.want)
			}
			if len(a.asked) != 1 || a.asked[0] != tenant+" sim-conn sim.cmd" || a.isolation != "serializable" {
				t.Errorf("asked %v in a %q transaction; want once, of the plan's connector and command, in the serializable spend", a.asked, a.isolation)
			}
			w.wantNothingSpent(t, g)
		})
	}
}

func TestASpendThatCannotReadTheQualificationWritesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		quals func(*world) *qualAnswers
	}{
		"the read fails": {func(w *world) *qualAnswers {
			return &qualAnswers{q: &connector.Qualification{Tier: connector.TierA, ExpiresAt: w.clk.Now().Add(time.Hour)}, err: errors.New("synthetic: the read failed")}
		}},
		"there is no reader": {func(*world) *qualAnswers { return nil }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if a := tc.quals(w); a != nil {
				w.led.Quals = a
			}
			g := w.issue(t, 1)
			cmd := spendOf(g)
			cmd.Tier = tierCheck(connector.NeedApproved, "B")
			res, err := w.led.Spend(ctx(t), cmd)
			if err == nil || !strings.Contains(err.Error(), "the connector's qualification could not be read") || res != (controller.SpendResult{}) {
				t.Errorf("%+v, %v; want an error and no result", res, err)
			}
			w.wantNothingSpent(t, g)
		})
	}
}

// What the Record says of the qualification is what the spend's own read found, not what E7 found.
func TestAGovernedSpendRecordsTheTierItReadItself(t *testing.T) {
	w := newWorld(t)
	w.led.Quals = &qualAnswers{q: &connector.Qualification{Tier: connector.TierB, ExpiresAt: w.clk.Now().Add(time.Hour)}}
	g := slotGrant(w, t, 1, "orig:TX1")
	cmd := governedSpend(g, "REVERSE_FAILED_DEBIT")
	cmd.Tier, cmd.Facts = tierCheck(connector.NeedApproved, "B"), &controller.DispatchFacts{Mode: "APPROVED", QualifiedTier: "A", QualificationCurrent: true}
	if res, err := w.led.Spend(ctx(t), cmd); err != nil || !res.Spent {
		t.Fatalf("%+v, %v; want the grant spent", res, err)
	}
	if cmd.Facts.QualifiedTier != "A" {
		t.Errorf("the caller's own facts were changed to %+v", cmd.Facts)
	}
	_, got := w.slotDispatchedEvents(t, g.GrantID)
	if len(got) != 1 || got[0].QualifiedTier == nil || *got[0].QualifiedTier != contracts.RecordEventV4EffectSlotDispatchedPayloadQualifiedTier("B") {
		t.Errorf("EFFECT_SLOT_DISPATCHED %+v; want the tier B the spend read", got)
	}
}
