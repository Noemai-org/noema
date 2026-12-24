package main

// EXE-18 (REQ-TRU-010, REQ-TRU-012; INV-03, INV-04; A2037; SYNTHETIC): a console handoff never counts against an hourly limit and is never blocked by one. Trust's real intake, recorder and rate adapter run over one
// PostgreSQL, with the pack's own limit of the case write used up, which the plan of the matter may use: the matter is still decided ESCALATE, on the Record, in the console's list as waiting, and opened, and the opening changes no counter.

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// rateTrust authorises the case write beside the write asked for, and its policy hands the matter off.
type rateTrust struct{ *us18Trust }

func (rateTrust) Authorized(context.Context, intake.AdmittedIntent) ([]string, error) {
	return []string{bridge.CapCreateEscalationCase}, nil
}

func (rateTrust) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{Effect: policy.Escalate, ReasonCode: "zz.reason.handed_off", Rules: []decide.PolicyRuleVersion{{RuleID: us18Pack.Policy + ".synthetic_escalate", PolicyID: us18Pack.Policy, Version: "3.1"}},
		Versions: []decide.PolicyVersionRef{{PolicyID: us18Pack.Policy, Version: "3.1"}}}, nil
}

// caseGrants plants n grants of the case write to the user, issued just now.
func (w *us18World) caseGrants(n int) {
	w.t.Helper()
	for i := range n {
		if _, err := w.admin.Exec(deadline(w.t), fmt.Sprintf(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
			VALUES ('dec_RATE%[1]d', '%[2]s', jsonb_build_object('decision_id', 'dec_RATE%[1]d', 'tenant_id', '%[2]s', 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:%064[3]d', '[]', 'k1', 'aa')`,
			i, confTenant, i+1)); err != nil {
			w.t.Fatal(err)
		}
		if _, err := w.admin.Exec(deadline(w.t), fmt.Sprintf(`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
			VALUES ('grt_RATE%[1]d', '%[2]s', 'dec_RATE%[1]d', 'n_RATE%[1]d', jsonb_build_object('decision_id', 'dec_RATE%[1]d', 'tenant_id', '%[2]s', 'principal_id', '%[3]s', 'capability_id', '%[4]s') || `+testpg.GrantBoundSQL+`,
			'pol_1', '1', now() + interval '1 hour', 'k1', 'aa')`, i, confTenant, us18User, bridge.CapCreateEscalationCase)); err != nil {
			w.t.Fatal(err)
		}
	}
}

// rowsOfEveryTable counts the rows of every table: whatever keeps a rate, an exposure or a spend is among them.
func (w *us18World) rowsOfEveryTable() map[string]int {
	w.t.Helper()
	rows, err := w.admin.Query(deadline(w.t), `SELECT tablename FROM pg_tables WHERE schemaname = 'public'`)
	if err != nil {
		w.t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) == 0 {
		w.t.Fatalf("%d tables, %v", len(tables), err)
	}
	out := map[string]int{}
	for _, name := range tables {
		out[name] = w.count(`SELECT count(*) FROM ` + pgx.Identifier{"public", name}.Sanitize())
	}
	return out
}

func TestA2037AHandoffIsNeitherBlockedByAnHourlyLimitNorCountedByOne(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	limit, declared := decPack(t).RatePerPrincipalPerHour(bridge.CapCreateEscalationCase)
	if !declared || limit < 1 {
		t.Fatalf("the pack declares no hourly limit of the case write: %d, %v", limit, declared)
	}
	rates := func(limit int) *trustport.Rates {
		t.Helper()
		r, err := trustport.NewRates(trustport.PoolsOf(map[string]*pgxpool.Pool{confTenant: w.trust}), everyLimit(limit), 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	over := func(limit int) bool {
		t.Helper()
		got, err := rates(limit).Exceeded(deadline(t), intake.RateQuery{TenantID: confTenant, PrincipalID: us18User, CapabilityID: bridge.CapCreateEscalationCase})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	w.caseGrants(limit)
	if !over(limit) || over(limit+1) {
		t.Fatalf("the rate of the case write is not exactly used up at %d", limit)
	}
	w.svc.Rates = rates(limit)
	trust := w.svc.Ports.Intents.(*us18Trust)
	w.svc.Ports.Policies, w.svc.Ports.Capabilities, w.svc.Escalation = rateTrust{trust}, rateTrust{trust}, trustrecorder.NewEscalationSet(bridge.CapCreateEscalationCase)
	adm := testpg.EmitterLogin(t, w.admin, w.admin.Config().ConnString(), confTenant, "admin")
	if _, err := adm.Exec(deadline(t), `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_synthetic_1', now())`, us18Pack.Capability); err != nil {
		t.Fatal(err)
	}

	w.seal("AA1", us18Pack.Before)
	res, err := w.run.RunWrite(deadline(t), us18Session, us18Turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("with the limit used up: %+v, %v; want ESCALATING", res, err)
	}
	p, err := list.Read(deadline(t), adm, w.clk, true, 0, 10)
	if err != nil || len(p.Rows) != 1 || !p.Rows[0].Waiting || p.Rows[0].Mode != "GOVERNED" {
		t.Fatalf("the console's list: %+v, %v; want the one handoff, waiting", p.Rows, err)
	}
	if n, err := list.Waiting(deadline(t), adm); err != nil || n != 1 {
		t.Fatalf("%d waiting, %v; want 1", n, err)
	}

	want := w.rowsOfEveryTable()
	want["handoff_opened"]++
	want["record_event"]++
	store := &openstore.Store{Appender: &chain.Appender{Clock: w.clk, IDs: ids.New(w.clk, nil), Signers: recordsig.Local("us18", nil, "admin")}}
	inTx(t, adm, func(tx pgx.Tx) error {
		_, first, err := store.Open(deadline(t), tx, confTenant, endOperator, p.Rows[0].Ref)
		if err == nil && !first {
			t.Error("it was open already")
		}
		return err
	})
	if got := w.rowsOfEveryTable(); !maps.Equal(got, want) {
		t.Errorf("the opening wrote more than its event and its row:\n%v\nwant\n%v", got, want)
	}
	if !over(limit) || over(limit+1) {
		t.Error("the handoff or its opening moved the count of the hour")
	}
}

// everyLimit gives every capability the one limit.
type everyLimit int

func (l everyLimit) RatePerPrincipalPerHour(string) (int, bool) { return int(l), true }
