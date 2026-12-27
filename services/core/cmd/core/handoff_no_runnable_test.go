package main

// EXE-16 (A2309, A531; REQ-TRU-010, REQ-TRU-017, REQ-UI-003; INV-03, INV-04, INV-16; SYNTHETIC): with no case system, a request to escalate is a matter for a person. The shipped pack's own graph, capabilities and handoff
// routes answer Trust's real intake over PostgreSQL: the investigation has no write to run, so the decision is ESCALATE NO_RUNNABLE_CAPABILITY, nothing is granted or sent, and the matter waits in the console for the
// queue the pack routes it to.

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// noConditionFacts holds no fact: the graph of an investigation has no condition to read one for, and a condition that read one would find it absent.
type noConditionFacts struct{}

func (noConditionFacts) PolicyFacts(_ context.Context, _ intake.PolicyQuery, _ intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	return intakeadapters.FactSet{}, nil
}

// shippedCapabilities is the rig's intent with the shipped pack's own answer to what the intent may use.
type shippedCapabilities struct {
	*handoffTrust
	pack trustpack.Capabilities
}

func (s shippedCapabilities) Requested(ctx context.Context, a intake.AdmittedIntent) (intake.Capability, bool, error) {
	return s.pack.Requested(ctx, a)
}

func (s shippedCapabilities) Authorized(ctx context.Context, a intake.AdmittedIntent) ([]string, error) {
	return s.pack.Authorized(ctx, a)
}

func TestAnEscalationRequestEndsAtAPersonWithNoGrantAndNoDispatch(t *testing.T) {
	w, trust, adm := newHandoffWorld(t)
	trust.direct = true // the policy permits: only the lack of a runnable write stops the matter
	trust.intent.RequestedCapability = ""
	pack := tiPack(t)
	caps, err := trustpack.NewCapabilities(pack)
	if err != nil {
		t.Fatal(err)
	}
	runnable, err := nodeRunnable(pack, noConditionFacts{})
	if err != nil {
		t.Fatal(err)
	}
	routes, err := trustpack.NewHandoffs(pack)
	if err != nil {
		t.Fatal(err)
	}
	w.svc.Ports.Capabilities, w.svc.Runnable, w.svc.Handoffs = shippedCapabilities{trust, caps}, runnable, routes

	// The pack routes the reason to one queue, and the bank gave its console desk that queue's name.
	all, err := pack.HandoffRoutes()
	if err != nil || len(all) != 1 || all[0].ReasonCode != "NO_RUNNABLE_CAPABILITY" || all[0].OwnerQueue != "PAYMENTS_OPERATIONS" {
		t.Fatalf("the pack's routes: %+v, %v; want the one of NO_RUNNABLE_CAPABILITY to PAYMENTS_OPERATIONS", all, err)
	}
	desk, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":"","expected_version":1,"label":%q,%s}`, all[0].OwnerQueue, toConsole)))
	if err != nil {
		t.Fatal(err)
	}
	inTx(t, adm, func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: w.app()}).Set(deadline(t), tx, confTenant, endOperator, us18Corr, desk)
		return err
	})

	w.seal("AA1", us18Pack.Before)
	res, err := w.run.RunWrite(deadline(t), us18Session, us18Turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("%+v, %v; want ESCALATING", res, err)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'DECISION_MADE' AND payload ->> 'decision_outcome' = 'ESCALATE' AND payload -> 'reason_codes' = '["NO_RUNNABLE_CAPABILITY"]'::jsonb`); n != 1 || w.events("DECISION_MADE") != 1 {
		t.Errorf("%d ESCALATE decisions with the reason, of %d; want the one", n, w.events("DECISION_MADE"))
	}
	nothing := func(when string) {
		t.Helper()
		if n := w.count(`SELECT count(*) FROM decision_grant`) + w.count(`SELECT count(*) FROM record_event WHERE event_type IN ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT')`); n != 0 || w.executed != 0 {
			t.Errorf("%s: %d grants and write events, %d executions; want none", when, n, w.executed)
		}
	}
	nothing("decided")
	rows := handoffs(t, w, adm)
	if len(rows) != 1 || !rows[0].Waiting || rows[0].Reason != "NO_RUNNABLE_CAPABILITY" || rows[0].Destination != "CONSOLE_ONLY" || rows[0].Label != "PAYMENTS_OPERATIONS" {
		t.Fatalf("the console: %+v; want one matter waiting for PAYMENTS_OPERATIONS", rows)
	}

	if _, first := w.openRef(adm, rows[0].Ref); !first {
		t.Error("the operator's opening was not the first")
	}
	w.arrivals()(1)
	if s := w.stateOf(); s != "ESCALATED" {
		t.Errorf("the investigation is %s; want ESCALATED: a person has it", s)
	}
	nothing("opened")
}
