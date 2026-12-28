package modestore_test

// TRU-22 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT v1.18 §39; docs/design/operator-role.md section 4 "Once only"): the operator token's once-only id is spent in the same transaction as the change
// and the Record event. A replay is refused, a refused change spends nothing, a failed append spends nothing, and the id is the tenant's own. SYNTHETIC values.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func withToken(o modes.Operator, id string) modes.Operator { o.TokenID = id; return o }

func (w *world) spent(t *testing.T, tenant string) []string {
	t.Helper()
	rs, err := w.admin.Query(ctx(t), `SELECT token_id FROM operator_token_spent WHERE tenant_id = $1 ORDER BY token_id`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var id string
		if err := rs.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func TestAnAcceptedChangeSpendsTheTokenAndAReplayIsRefused(t *testing.T) { // REQ-TRU-017: single-use jti
	w := newWorld(t)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0001"), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	if got := w.spent(t, tenantA); len(got) != 1 || got[0] != "jti_0001" {
		t.Fatalf("spent %v", got)
	}
	events := len(w.events(tenantA, "CONFIG_CHANGED"))
	// the same token for a different change (a lowering needs no step-up, so only the replay can refuse it)
	_, err := w.set(t, withToken(op(tenantA, modes.AssuranceSession, modes.PermissionModeChange), "jti_0001"), req(capID, 1, false, modes.WriteOff))
	if modes.CodeOf(err) != modes.CodeTokenReplayed || !errors.Is(err, modes.ErrRefused) {
		t.Fatalf("replay: %v", err)
	}
	if got := w.rows(tenantA, capID); len(got) != 1 {
		t.Errorf("a replay wrote a version: %+v", got)
	}
	if len(w.events(tenantA, "CONFIG_CHANGED")) != events {
		t.Error("a replay wrote an event")
	}
}

func TestARefusedChangeSpendsNothing(t *testing.T) { // the token stays usable for the change it is for once the cause is gone
	w := newWorld(t)
	w.killSwitch(tenantA, true)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0002"), req(capID, 0, true, modes.WriteAssisted)); modes.CodeOf(err) != modes.CodeKillSwitchOn {
		t.Fatalf("%v", err)
	}
	if got := w.spent(t, tenantA); len(got) != 0 {
		t.Fatalf("a refusal spent %v", got)
	}
	w.killSwitch(tenantA, false)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0002"), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatalf("the unspent token: %v", err)
	}
}

func TestAFailedRecordAppendSpendsNothing(t *testing.T) { // PERD 32.4, EC-E16
	w := newWorld(t)
	w.fail.set(true)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0003"), req(capID, 0, true, modes.WriteAssisted)); err == nil || errors.Is(err, modes.ErrRefused) {
		t.Fatalf("expected a fault, got %v", err)
	}
	if got := w.spent(t, tenantA); len(got) != 0 {
		t.Fatalf("a failed append spent %v", got)
	}
	w.fail.set(false)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0003"), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatalf("the retry with the same token: %v", err)
	}
}

func TestATokenIdIsTheTenantsOwn(t *testing.T) { // REQ-SEC-004: another tenant's token of the same id is another token
	w := newWorld(t)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0004"), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.set(t, withToken(strong(tenantB), "jti_0004"), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatalf("tenant B with the same id: %v", err)
	}
	if a, b := w.spent(t, tenantA), w.spent(t, tenantB); len(a) != 1 || len(b) != 1 {
		t.Errorf("a %v b %v", a, b)
	}
}

// INV-12 (SR's read of noema#1787, 26 Dec 2026): the store itself refuses a change by an operator no token shows, a raise and a lowering alike. It does not lean on its caller to have verified one.
func TestAChangeNeedsAnOperatorToken(t *testing.T) {
	w := newWorld(t)
	if _, err := w.set(t, withToken(strong(tenantA), ""), req(capID, 0, true, modes.WriteShadow)); modes.CodeOf(err) != modes.CodeNotPermitted {
		t.Errorf("a first setting by an operator no token shows: %v, want NOT_PERMITTED", err)
	}
	if _, err := w.set(t, strong(tenantA), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.set(t, withToken(op(tenantA, modes.AssuranceSession, modes.PermissionModeChange), ""), req(capID, 1, true, modes.WriteOff)); modes.CodeOf(err) != modes.CodeNotPermitted {
		t.Errorf("a lowering by an operator no token shows: %v, want NOT_PERMITTED", err)
	}
	if rows, events, spent := w.rows(tenantA, capID), w.events(tenantA, "CONFIG_CHANGED"), w.spent(t, tenantA); len(rows) != 1 || len(events) != 1 || len(spent) != 1 {
		t.Errorf("%d settings, %d events and %d tokens spent; want those of the one change with a token", len(rows), len(events), len(spent))
	}
}

func TestConcurrentUsesOfOneTokenSpendItOnce(t *testing.T) { // REQ-TRU-017 faults: a replayed token raced against itself
	w := newWorld(t)
	done := make(chan error, 6)
	for i := 0; i < 6; i++ {
		go func() {
			_, err := w.store.Set(ctx(t), corr, withToken(strong(tenantA), "jti_0005"), req(capID, 0, true, modes.WriteAssisted))
			done <- err
		}()
	}
	won := 0
	for i := 0; i < 6; i++ {
		err := <-done
		switch {
		case err == nil:
			won++
		case errors.Is(err, modes.ErrRefused):
		default:
			t.Errorf("a fault: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d uses of one token were accepted", won)
	}
	if got := w.rows(tenantA, capID); len(got) != 1 {
		t.Errorf("rows %+v", got)
	}
}

func TestNoLoginCanWriteOrEditTheSpentTokens(t *testing.T) { // REQ-SEC-004: only the control plane's one function writes, and nothing edits
	w := newWorld(t)
	if _, err := w.set(t, withToken(strong(tenantA), "jti_0006"), req(capID, 0, true, modes.WriteAssisted)); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`UPDATE operator_token_spent SET token_id = 'jti_other'`, `DELETE FROM operator_token_spent`, `TRUNCATE operator_token_spent`,
		`INSERT INTO operator_token_spent (tenant_id, token_id, spent_by, spent_at) VALUES ('ten_aa', 'jti_x', 'operator:x', now())`,
	} {
		if !strings.HasPrefix(stmt, "INSERT") { // the test's owner is a superuser, which row security does not bind: only an edit, a delete and a truncate are refused to it, by trigger
			if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
				t.Errorf("%s was accepted as the owner", stmt)
			}
		}
		if _, err := w.trust[tenantA].Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted as trust_rw", stmt)
		}
		if _, err := w.exec[tenantA].Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted as execution_rw", stmt)
		}
		if _, err := w.admins[tenantA].Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted as the admin login directly", stmt)
		}
	}
	if got := w.spent(t, tenantA); len(got) != 1 {
		t.Errorf("spent %v", got)
	}
}

func TestSeedSetsAnInitialSettingAndNeverOverwritesOne(t *testing.T) { // TRU-22 item 3: provisioning seeds, it never overrides an operator
	w := newWorld(t)
	res, err := w.store.Seed(ctx(t), corr, withToken(strong(tenantA), "jti_first_1"), req(capID, 0, true, modes.WriteAssisted))
	if err != nil || res.Config.Version != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if ev := w.events(tenantA, "CONFIG_CHANGED"); len(ev) != 1 || ev[0].Actor != "operator:op_synthetic_1" {
		t.Fatalf("the seed is not on the Record as the named operator: %+v", ev)
	}
	// a second seed, even a lowering, finds a setting and changes nothing
	for _, r := range []modes.Request{req(capID, 0, true, modes.WriteAssisted), req(capID, 0, false, modes.WriteOff), req(capID, 0, true, modes.WriteGoverned)} {
		_, err := w.store.Seed(ctx(t), corr, withToken(strong(tenantA), "jti_first_2"), r)
		if modes.CodeOf(err) != modes.CodeAlreadySet {
			t.Errorf("%+v: %v", r, err)
		}
	}
	if got := w.rows(tenantA, capID); len(got) != 1 || got[0].Write != "ASSISTED" {
		t.Errorf("rows %+v", got)
	}
	if n := len(w.events(tenantA, "CONFIG_CHANGED")); n != 1 {
		t.Errorf("%d events", n)
	}
}

func TestSeedKeepsEveryRuleOfTheOneAction(t *testing.T) { // the same Decide: no evidence for GOVERNED on a real tenant, no raise with the kill switch on, no permission
	w := newWorld(t)
	w.src.synthetic = map[string]bool{}
	if _, err := w.store.Seed(ctx(t), corr, withToken(strong(tenantA), "jti_first_3"), req(capID, 0, true, modes.WriteGoverned)); modes.CodeOf(err) != modes.CodeGovernedEvidence {
		t.Errorf("GOVERNED without evidence: %v", err)
	}
	w.killSwitch(tenantA, true)
	if _, err := w.store.Seed(ctx(t), corr, withToken(strong(tenantA), "jti_first_4"), req(capID, 0, true, modes.WriteAssisted)); modes.CodeOf(err) != modes.CodeKillSwitchOn {
		t.Errorf("kill switch: %v", err)
	}
	w.killSwitch(tenantA, false)
	if _, err := w.store.Seed(ctx(t), corr, withToken(op(tenantA, modes.AssuranceStepUp), "jti_first_5"), req(capID, 0, true, modes.WriteAssisted)); modes.CodeOf(err) != modes.CodeNotPermitted {
		t.Errorf("no permission: %v", err)
	}
	if got := w.rows(tenantA, capID); len(got) != 0 {
		t.Errorf("rows %+v", got)
	}
}

// A2209 (INV-12): a seed is a change as any other, so it is made by an operator whose token was verified, and it spends that token.
func TestASeedNeedsAnOperatorTokenAndSpendsIt(t *testing.T) {
	w := newWorld(t)
	if _, err := w.store.Seed(ctx(t), corr, withToken(strong(tenantA), ""), req(capID, 0, true, modes.WriteShadow)); modes.CodeOf(err) != modes.CodeNotPermitted {
		t.Errorf("a seed by an operator no token shows: %v, want NOT_PERMITTED", err)
	}
	if got := w.rows(tenantA, capID); len(got) != 0 {
		t.Fatalf("it was written: %+v", got)
	}
	if _, err := w.store.Seed(ctx(t), corr, withToken(strong(tenantA), "jti_seed_1"), req(capID, 0, true, modes.WriteShadow)); err != nil {
		t.Fatalf("a seed with a verified token: %v", err)
	}
	if got := w.spent(t, tenantA); len(got) != 1 || got[0] != "jti_seed_1" {
		t.Errorf("spent %v", got)
	}
}
