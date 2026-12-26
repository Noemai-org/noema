package ledger_test

// TRU-08 (A297, D8; REQ-TRU-005, REQ-EXE-001; INV-03, INV-17, INV-26): the version check of E4 and the spend are one decision. The Ledger reads the grant's policy publication inside the
// serialisable spend transaction, so a policy published between E4 and the spend voids the grant instead of letting it run under a superseded version: exactly one of "published first"
// and "spent first" wins. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func spendOf(g controller.Grant) controller.SpendCommand {
	return controller.SpendCommand{Grant: g, IdempotencyKey: "idem-" + g.GrantID, LogicalAction: "ESCALATE_CASE_" + g.GrantID}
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
