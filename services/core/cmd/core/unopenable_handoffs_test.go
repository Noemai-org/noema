package main

// EXE-18 (REQ-TRU-010, REQ-TRU-017, REQ-AUD-001; INV-04, AGENT-21; A2121; SYNTHETIC): a matter nobody can open, from Trust's decision with the recorder's composed configuration and the tenant's own mode settings to
// the console's number, the metric and the alert.

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestA2121AMatterNobodyCanOpenIsCountedAndRaisedOnALiveTenant(t *testing.T) {
	const other = "case.synthetic_other" // the capability the matter is about: it has no setting, so it is OFF
	for tenant, live := range map[string]bool{"SHADOW": false, "GOVERNED": true} {
		t.Run(tenant, func(t *testing.T) {
			w := newEndWorld(t)
			setHandoff(t, w.adm, w.rec, endTenant, endCorrelation, 0, toConsole)
			if _, err := w.adm.Exec(endCtx(t), `SELECT capability_mode_apply_t($1, '', 0, true, $2, NULL, NULL, 'operator:op_synthetic_1', now())`, bridge.CapCreateEscalationCase, tenant); err != nil {
				t.Fatal(err)
			}
			log, out := injLog()
			u := &unopenableHandoffs{log: log}
			ref := w.escalatedAbout(t, other, u)

			want := list.Unopenable{All: 1}
			if live {
				want.Raised = 1
			}
			if got, err := list.CountUnopenable(endCtx(t), w.adm); err != nil || got != want {
				t.Errorf("the console's number: %+v, %v; want %+v", got, err, want)
			}
			if n, err := list.Waiting(endCtx(t), w.adm); err != nil || n != 0 {
				t.Errorf("%d wait, %v; what nobody can open does not wait", n, err)
			}
			if u.Value(live) != 1 || u.Value(!live) != 0 {
				t.Errorf("the metric counts %d live and %d not; the tenant is live: %v", u.Value(true), u.Value(false), live)
			}
			if alerted := strings.Contains(out.String(), `"level":"ERROR"`) && strings.Contains(out.String(), "nobody can open it"); alerted != live {
				t.Errorf("alerted %v in a tenant that is live %v: %s", alerted, live, out)
			}
			tx, err := w.adm.BeginTx(endCtx(t), pgx.TxOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := (&openstore.Store{Appender: w.rec}).Open(endCtx(t), tx, endTenant, endOperator, ref); err == nil {
				t.Error("it was opened")
			}
			if err := tx.Rollback(endCtx(t)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTheAlertOfAMatterNobodyCanOpenNamesNothingOfTheMatter(t *testing.T) {
	log, out := injLog()
	u := &unopenableHandoffs{log: log}
	u.HandoffUnopenable(endCtx(t), endTenant, "dec_syn0001", trustrecorder.HandoffUnopenable{Mode: modes.Read, Raised: true})
	for _, part := range []string{endTenant, "dec_syn0001", "READ"} {
		if !strings.Contains(out.String(), part) {
			t.Errorf("the alert does not say %q: %s", part, out)
		}
	}
	if MetricHandoffNotOpenable != "noema_handoff_not_openable_total" || LabelTenantLive != "tenant_live" {
		t.Errorf("the metric is %s{%s}", MetricHandoffNotOpenable, LabelTenantLive)
	}
}

func TestTheProcessCountsWhatNobodyCanOpenWithOneCounter(t *testing.T) {
	var calls twCalls
	c, _, closer, err := twBuild(t, twProductionEnv(t), twDeps(&loaded{}), &calls)
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if len(calls.wired) != 1 || c.UnopenableHandoffs == nil || calls.wired[0].Unopenable != c.UnopenableHandoffs {
		t.Errorf("the Trust wiring was not given the process's counter (%d calls)", len(calls.wired))
	}
}
