package ledger_test

// TRU-08 (A297, D8; REQ-TRU-005, REQ-EXE-001; INV-03, INV-17, INV-26): the version check of E4 and the spend are one decision. The Ledger reads the grant's policy publication inside the
// serialisable spend transaction, so a policy published between E4 and the spend voids the grant instead of letting it run under a superseded version: exactly one of "published first"
// and "spent first" wins. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func spendOf(g controller.Grant) controller.SpendCommand {
	return controller.SpendCommand{Tier: simTier, Grant: g, IdempotencyKey: "idem-" + g.GrantID, LogicalAction: "ESCALATE_CASE_" + g.GrantID}
}

func (w *world) countOf(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestASpendUnderASupersededPolicyWritesNothingAndSaysSo(t *testing.T) {
	w := newWorld(t)
	w.publish(t, "1.0")
	g := grantAt(w, t, 1, "1.0")
	w.publish(t, "2.0") // published after E4 would have passed and before the spend
	res, err := w.led.Spend(ctx(t), spendOf(g))
	if err != nil || res.Spent || !res.PolicySuperseded {
		t.Fatalf("result %+v, %v; want PolicySuperseded and nothing spent", res, err)
	}
	if n := w.countOf(t, `SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`, tenant, g.GrantID); n != 0 {
		t.Errorf("grant_spend rows = %d, want 0", n)
	}
	if n := w.countOf(t, `SELECT count(*) FROM idempotency_record WHERE tenant_id = $1`, tenant); n != 0 {
		t.Errorf("idempotency records = %d, want 0", n)
	}
	if n := w.countOf(t, `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status = 'ISSUED'`, tenant, g.GrantID); n != 1 {
		t.Errorf("the grant is no longer ISSUED")
	}
	if n := w.countOf(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type IN ('GRANT_SPENT','DISPATCH_ATTEMPTED')`, tenant); n != 0 {
		t.Errorf("Record events of a spend = %d, want 0", n)
	}
}

func TestASpendUnderTheActivePolicyStillSpends(t *testing.T) {
	w := newWorld(t)
	w.publish(t, "1.0")
	g := grantAt(w, t, 1, "1.0")
	res, err := w.led.Spend(ctx(t), spendOf(g))
	if err != nil || !res.Spent || res.PolicySuperseded {
		t.Fatalf("result %+v, %v; want the grant spent under its own active version", res, err)
	}
}

// Publishing while spending: whichever order the database gives, the answer is one of two and the ledger agrees with it. Spent means a spend row and the grant SPENT; superseded means no row
// and the grant still ISSUED. Never both, never neither.
func TestPublishingDuringASpendLetsExactlyOneWin(t *testing.T) {
	w := newWorld(t)
	w.publish(t, "1.0")
	const rounds = 10
	for i := 1; i <= rounds; i++ {
		// Each round is its own dispatch key (tenant, correlation, capability, target): the key's budget of two never answers in place of the policy.
		g := w.issue(t, i, func(g *controller.Grant) {
			g.PolicyVersion = policy + "@1.0"
			g.DecisionID = "dec_v10"
			g.TargetRef = fmt.Sprintf("TX%d", i)
		})
		var res controller.SpendResult
		var spendErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); res, spendErr = w.led.Spend(ctx(t), spendOf(g)) }()
		go func() { defer wg.Done(); w.publish(t, fmt.Sprintf("%d.0", i+1)) }()
		wg.Wait()
		if spendErr != nil {
			t.Fatalf("round %d: %v", i, spendErr)
		}
		rows := w.countOf(t, `SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`, tenant, g.GrantID)
		switch {
		case res.Spent && !res.PolicySuperseded && rows == 1:
		case res.PolicySuperseded && !res.Spent && rows == 0:
		default:
			t.Fatalf("round %d: result %+v with %d spend rows; want exactly one of spent-first and published-first", i, res, rows)
		}
	}
}

// A798 (interim; the Architect on #1085; REQ-TRU-005, REQ-EXE-001; INV-03, INV-17): a grant that carries no policy version is refused at the spend and nothing is written. Before, only a
// grant with a version could be superseded, and one with none passed the check as "not superseded" (E4 voids it first in the Controller, but the spend is the one decision the database
// makes, and a missing version must never read as an unsuperseded one). A malformed version, with no policy id or no version after the `@`, is the same refusal.
func TestAGrantWithNoPolicyVersionIsRefusedAtTheSpendAndNothingIsWritten(t *testing.T) {
	for name, version := range map[string]string{"empty": "", "no at sign": "no-at-sign", "no policy id": "@1.0", "no version": policy + "@"} {
		w := newWorld(t)
		w.publish(t, "1.0")
		g := grantAt(w, t, 1, "1.0")
		g.PolicyVersion = version
		res, err := w.led.Spend(ctx(t), spendOf(g))
		if err != nil || res.Spent || !res.PolicySuperseded {
			t.Errorf("%s: result %+v, %v; want PolicySuperseded and nothing spent", name, res, err)
			continue
		}
		if n := w.countOf(t, `SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`, tenant, g.GrantID); n != 0 {
			t.Errorf("%s: grant_spend rows = %d, want 0", name, n)
		}
		if n := w.countOf(t, `SELECT count(*) FROM idempotency_record WHERE tenant_id = $1`, tenant); n != 0 {
			t.Errorf("%s: idempotency records = %d, want 0", name, n)
		}
		if n := w.countOf(t, `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status = 'ISSUED'`, tenant, g.GrantID); n != 1 {
			t.Errorf("%s: the grant is no longer ISSUED", name)
		}
		if n := w.countOf(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type IN ('GRANT_SPENT','DISPATCH_ATTEMPTED')`, tenant); n != 0 {
			t.Errorf("%s: Record events of a spend = %d, want 0", name, n)
		}
	}
}

// INP-01 (A1973, A404; REQ-INT-004, REQ-EXE-001; INV-03, INV-07, INV-17): a person's follow-up and the spend of a grant made for what they said before are one order. The latest
// intent of the grant's investigation is read inside the serialisable spend, so a grant is spent before the new version is on the Record, or never. Real: PostgreSQL, the Record chain, the spend; a version is
// stored as the intent store does, its event first and both in one transaction (execution may not import that store). All data is SYNTHETIC.

// spoken is what a version of the investigation's intent is stored as.
type spoken struct {
	version    int
	supersedes any
	hash, doc  string
}

func said(version int) spoken {
	a := spoken{version: version}
	if version > 1 {
		a.supersedes = fmt.Sprintf("int_synthetic1@%d", version-1)
	}
	raw, _ := json.Marshal(map[string]any{"schema_version": "3.0", "intent_id": "int_synthetic1", "version": version, "supersedes": a.supersedes, "tenant_id": tenant, "correlation_id": corr, "status": "VALIDATED",
		"intent_node": "synthetic.node"})
	sum := sha256.Sum256(raw)
	a.hash, a.doc = "sha256:"+hex.EncodeToString(sum[:]), string(raw)
	return a
}

// speaker stores versions through the tenant's own orchestrator login.
func (w *world) speaker(t *testing.T) func(spoken) error {
	t.Helper()
	pool := testpg.TenantLogin(t, w.admin, w.dsn, "orchestrator_rw", tenant)
	app := &chain.Appender{Clock: w.clk, IDs: ids.New(w.clk, nil), Signers: w.led.Rec.Signers}
	return func(a spoken) error {
		return pgx.BeginFunc(ctx(t), pool, func(tx pgx.Tx) error {
			if _, err := app.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-workflows", Actor: "core-workflows", EventType: "INTENT_ADMITTED", ObjectRef: "int_synthetic1",
				Payload: map[string]any{"intent_node": "synthetic.node", "intent_id": "int_synthetic1", "version": a.version, "intent_hash": a.hash}}); err != nil {
				return err
			}
			_, err := tx.Exec(ctx(t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, supersedes, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch)
				VALUES ($1, 'int_synthetic1', $2, $3, 'synthetic.node', $4, $5, $6::jsonb, 1)`, tenant, a.version, a.supersedes, a.hash, corr, a.doc)
			return err
		})
	}
}

func onIntent(n int, a spoken, version string) func(*controller.Grant) {
	return func(g *controller.Grant) {
		g.IntentHash, g.PolicyVersion, g.DecisionID, g.TargetRef = a.hash, policy+"@"+version, fmt.Sprintf("dec_synth%d", n), fmt.Sprintf("TX%d", n)
	}
}

func TestINP01AGrantForAnEarlierVersionIsNotSpent(t *testing.T) {
	w := newWorld(t)
	w.publish(t, "1.0")
	say := w.speaker(t)
	if err := say(said(1)); err != nil {
		t.Fatal(err)
	}
	old, current := w.issue(t, 1, onIntent(1, said(1), "1.0")), w.issue(t, 2, onIntent(2, said(2), "1.0"))
	if err := say(said(2)); err != nil { // the follow-up, after E3 would have passed and before the spend
		t.Fatal(err)
	}
	res, err := w.led.Spend(ctx(t), spendOf(old))
	if err != nil || res.Spent || !res.IntentSuperseded {
		t.Fatalf("result %+v, %v; want IntentSuperseded and nothing spent", res, err)
	}
	if n := w.countOf(t, `SELECT count(*) FROM grant_spend`) + w.countOf(t, `SELECT count(*) FROM idempotency_record`) + w.countOf(t, `SELECT count(*) FROM record_event WHERE event_type IN ('GRANT_SPENT','DISPATCH_ATTEMPTED')`); n != 0 {
		t.Errorf("%d rows of a spend, want none", n)
	}
	if res, err := w.led.Spend(ctx(t), spendOf(current)); err != nil || !res.Spent {
		t.Errorf("the grant of the latest version: %+v, %v; want it spent", res, err)
	}
}

// The Controller voids such a grant with the reason E3 gives, and sends nothing.
func TestINP01TheControllerVoidsAGrantWhoseIntentWasSupersededAfterE3(t *testing.T) {
	w := newWorld(t)
	say := w.speaker(t)
	if err := say(said(1)); err != nil {
		t.Fatal(err)
	}
	g := w.issue(t, 1, func(g *controller.Grant) { g.IntentHash = said(1).hash })
	w.bind.onE6 = func() {
		w.bind.onE6 = nil
		if err := say(said(2)); err != nil {
			t.Error(err)
		}
	}
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err != nil || out.Void != controller.VoidIntentSuperseded || w.target.count() != 0 {
		t.Errorf("outcome %+v, %v, %d writes sent; want the grant void for a superseded intent and nothing sent", out, err, w.target.count())
	}
}

// Two at once: whichever comes first on the Record, a spend is never after the version that replaced its intent.
func TestINP01AFollowUpDuringASpendLetsExactlyOneWin(t *testing.T) {
	w := newWorld(t)
	w.publish(t, "1.0")
	say := w.speaker(t)
	if err := say(said(1)); err != nil {
		t.Fatal(err)
	}
	const rounds = 12
	for i := 1; i <= rounds; i++ {
		g := w.issue(t, i, onIntent(i, said(i), "1.0"))
		before := len(w.events(t))
		var res controller.SpendResult
		var spendErr, saveErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); res, spendErr = w.led.Spend(ctx(t), spendOf(g)) }()
		go func() { defer wg.Done(); saveErr = say(said(i + 1)) }()
		wg.Wait()
		if spendErr != nil || saveErr != nil {
			t.Fatalf("round %d: %v, %v", i, spendErr, saveErr)
		}
		ev := w.events(t)[before:]
		spent, admitted := slices.Index(ev, "GRANT_SPENT"), slices.Index(ev, "INTENT_ADMITTED")
		if res.Spent == res.IntentSuperseded || (res.Spent && (spent < 0 || spent > admitted)) || (!res.Spent && spent >= 0) {
			t.Fatalf("round %d: %+v, events %v; want the spend before the new version, or no spend", i, res, ev)
		}
	}
}

// INV-03, AGENT-08: a grant whose investigation has no stored intent has nothing to be spent for. The spend refuses it on its own, whatever E3 said before, and writes nothing.
func TestINP01AGrantWithNoStoredIntentIsNotSpent(t *testing.T) {
	w := newWorld(t)
	w.publish(t, "1.0")
	g := w.issue(t, 1, onIntent(1, said(1), "1.0"))
	if res, err := w.led.Spend(ctx(t), spendOf(g)); err == nil || res != (controller.SpendResult{}) {
		t.Errorf("result %+v, %v; want an error and nothing spent", res, err)
	}
	if n := w.countOf(t, `SELECT count(*) FROM grant_spend`) + w.countOf(t, `SELECT count(*) FROM idempotency_record`) + w.countOf(t, `SELECT count(*) FROM record_event WHERE event_type IN ('GRANT_SPENT','DISPATCH_ATTEMPTED')`); n != 0 {
		t.Errorf("%d rows of a spend, want none", n)
	}
}

// TRU-21 (REQ-TRU-017, REQ-EXE-001; INV-03, INV-17): the same rule for the capability's setting. The spend reads it in its own transaction, so a change after E6b voids the grant and writes nothing.

// modeAnswers answers the spend's question and notes the transaction it was asked in.
type modeAnswers struct {
	answer    controller.ModeAnswer
	err       error
	asked     []string
	isolation string
}

func (m *modeAnswers) CheckIn(ctx context.Context, tx pgx.Tx, g controller.Grant) (controller.ModeAnswer, error) {
	m.asked = append(m.asked, g.GrantID)
	if err := tx.QueryRow(ctx, `SHOW transaction_isolation`).Scan(&m.isolation); err != nil {
		return "", err
	}
	return m.answer, m.err
}

func (w *world) wantNothingSpent(t *testing.T, g controller.Grant) {
	t.Helper()
	for what, q := range map[string]string{
		"spends":              `SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`,
		"idempotency records": `SELECT count(*) FROM idempotency_record WHERE tenant_id = $1 AND last_grant_id = $2`,
		"Record events":       `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND event_type IN ('GRANT_SPENT', 'DISPATCH_ATTEMPTED')`,
		"grants not ISSUED":   `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status <> 'ISSUED'`,
	} {
		if n := w.countOf(t, q, tenant, g.GrantID); n != 0 {
			t.Errorf("%d %s, want 0", n, what)
		}
	}
}

func TestASpendUnderAModeThatChangedWritesNothingAndSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		answer controller.ModeAnswer
		want   controller.VoidReason
	}{
		"another version":          {controller.ModeChanged, controller.VoidBindingMismatch},
		"no longer in force":       {controller.ModeInactive, controller.VoidWritesDisabled},
		"an answer nobody defined": {controller.ModeAnswer("MAYBE"), controller.VoidWritesDisabled},
		"the empty answer":         {controller.ModeAnswer(""), controller.VoidWritesDisabled},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			m := &modeAnswers{answer: tc.answer}
			w.led.Modes = m
			g := w.issue(t, 1)
			res, err := w.led.Spend(ctx(t), spendOf(g))
			if err != nil || res != (controller.SpendResult{ModeVoid: tc.want}) {
				t.Errorf("%+v, %v; want only ModeVoid %s", res, err, tc.want)
			}
			if len(m.asked) != 1 || m.asked[0] != g.GrantID || m.isolation != "serializable" {
				t.Errorf("asked %v in a %q transaction; want once, about this grant, in the serializable spend", m.asked, m.isolation)
			}
			w.wantNothingSpent(t, g)
		})
	}
}

func TestASpendWhoseModeCannotBeReadWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.led.Modes = &modeAnswers{answer: controller.ModeInForce, err: errors.New("synthetic: the read failed")}
	g := w.issue(t, 1)
	res, err := w.led.Spend(ctx(t), spendOf(g))
	if err == nil || !strings.Contains(err.Error(), "the capability's mode could not be read") || res != (controller.SpendResult{}) {
		t.Errorf("%+v, %v; want an error and no result", res, err)
	}
	w.wantNothingSpent(t, g)
}

func TestASpendUnderTheModeInForceSpends(t *testing.T) {
	w := newWorld(t)
	w.led.Modes = &modeAnswers{answer: controller.ModeInForce}
	if res, err := w.led.Spend(ctx(t), spendOf(w.issue(t, 1))); err != nil || !res.Spent || res.ModeVoid != "" {
		t.Errorf("%+v, %v; want the grant spent", res, err)
	}
}

// The Controller voids the grant for the reason the spend gives, and the target is never called.
func TestTheControllerVoidsAGrantWhoseModeTheSpendRefuses(t *testing.T) {
	w := newWorld(t)
	w.led.Modes = &modeAnswers{answer: controller.ModeInactive}
	g := w.issue(t, 1)
	out, err := w.ctl.Execute(ctx(t), tenant, g.GrantID)
	if err != nil || out.Void != controller.VoidWritesDisabled || out.Receipt != nil || w.target.count() != 0 {
		t.Errorf("%+v, %v, %d calls; want WRITES_DISABLED and no call", out, err, w.target.count())
	}
	if n := w.countOf(t, `SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status = 'VOID'`, tenant, g.GrantID); n != 1 {
		t.Error("the grant is not VOID")
	}
}

// EXE-16 (REQ-EXE-010, REQ-EXE-001; INV-03, INV-34, AGENT-16; Codex's review of noema#1905): the same rule for the connector's qualification. The spend asks the tier gate again in its own transaction, of
// the connector and command it is given. Any answer but a dispatch, a read that fails and a missing reader leave nothing spent.

// qualAnswers answers the spend's read and notes what was asked and in which transaction.
type qualAnswers struct {
	q         *connector.Qualification
	err       error
	asked     []string
	isolation string
}

// qualified answers every read, the Controller's and the spend's, with a current tier A record that outlives the test.
type qualified struct{ until time.Time }

func (q qualified) Qualification(context.Context, string, string, string) (*connector.Qualification, error) {
	return &connector.Qualification{Tier: connector.TierA, ExpiresAt: q.until}, nil
}

func (q qualified) QualificationIn(ctx context.Context, _ pgx.Tx, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	return q.Qualification(ctx, tenantID, connectorRef, command)
}

func (a *qualAnswers) QualificationIn(ctx context.Context, tx pgx.Tx, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	a.asked = append(a.asked, tenantID+" "+connectorRef+" "+command)
	if err := tx.QueryRow(ctx, `SHOW transaction_isolation`).Scan(&a.isolation); err != nil {
		return nil, err
	}
	return a.q, a.err
}

// simTier is the check of the synthetic connector every spend of these tests goes through.
var simTier = tierCheck(connector.NeedAutonomous, connector.TierA)

func tierCheck(need connector.Need, min connector.Tier) controller.TierCheck {
	return controller.TierCheck{ConnectorRef: "sim-conn", Command: "sim.cmd", Min: min, Need: need}
}

func TestASpendWhoseConnectorNoLongerQualifiesWritesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		tier  connector.Tier
		valid time.Duration
		check controller.TierCheck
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
		"there is no reader": {func(w *world) *qualAnswers { w.led.Quals = nil; return nil }},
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
