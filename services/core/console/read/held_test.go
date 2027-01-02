package read_test

// UI-08 (REQ-UI-003, REQ-SEC-004; INV-07, INV-12; O9 of docs#485): what the console reads of one action's hold, through its one function and the read-only login. SYNTHETIC data (AGENT-25).

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/held/heldstore"
)

func (w *world) holdOf(tenant, ref, inv, dec string, state held.State) string {
	w.t.Helper()
	p := testpg.TenantLogin(w.t, w.admin, w.dsn, "trust_rw", tenant)
	h := held.Hold{Ref: ref, InvestigationID: inv, CorrelationID: "corr_held01", DecisionID: dec, IntentHash: "sha256:" + strings.Repeat("ab", 32), RequestedBy: "usr_requester", State: state,
		ReasonCode: "identity_unreachable", Reason: "The identity source could not be reached.", ReleaseCondition: "The identity source answers again.", ActionText: "Change the delivery address",
		TargetMasked: "Account ending ****", Evidence: []held.Fact{{Label: "Source", Value: "identity"}}, PolicyVersion: "synth_policy@1.0", CreatedAt: w.clk.Now(), NotAfter: w.clk.Now().Add(24 * time.Hour)}
	if state == held.SentResultUnknown {
		h.Advice = held.AdviceDoNotResend
	}
	var v string
	w.tx(p, func(tx pgx.Tx) (err error) { v, err = (&heldstore.Store{}).Open(ctx(w.t), tx, tenant, h); return err })
	return v
}

func TestTheConsoleReadsOneActionsHoldOfItsOwnTenant(t *testing.T) {
	w := newWorld(t)
	v := w.holdOf(tenantA, "hld_one", "inv_one", "dec_one", held.NotSent)
	got, found, err := w.console[tenantA].HoldOf(ctx(t), "inv_one")
	if err != nil || !found {
		t.Fatalf("read: %v %v", found, err)
	}
	if got.Ref != "hld_one" || got.Version != v || got.State != "NOT_SENT" || got.ActionText != "Change the delivery address" || got.Target != "Account ending ****" ||
		got.HoldReason != "The identity source could not be reached." || len(got.Evidence) != 1 || got.Evidence[0].Label != "Source" || got.OverrideDisabledReason != "" || got.Terminal != "" ||
		!got.NotAfter.Equal(w.clk.Now().Add(24*time.Hour)) {
		t.Errorf("read %+v", got)
	}
}

func TestAnotherTenantsActionAndAnUnknownOneReadAsNoHold(t *testing.T) { // INV-12: not found is not found
	w := newWorld(t)
	w.holdOf(tenantA, "hld_one", "inv_one", "dec_one", held.NotSent)
	for name, who := range map[string]string{"another tenant's console": tenantB} {
		if _, found, err := w.console[who].HoldOf(ctx(t), "inv_one"); err != nil || found {
			t.Errorf("%s: found %v, err %v", name, found, err)
		}
	}
	if _, found, err := w.console[tenantA].HoldOf(ctx(t), "inv_none"); err != nil || found {
		t.Errorf("an action with no hold: found %v, err %v", found, err)
	}
	if _, _, err := w.console[tenantA].HoldOf(ctx(t), "not a reference"); err == nil {
		t.Error("a bad reference was read")
	}
}

func TestAnUnknownResultReadsAsSuch(t *testing.T) { // O1: HOLD with the advice DO_NOT_RESEND
	w := newWorld(t)
	w.holdOf(tenantA, "hld_one", "inv_one", "dec_one", held.SentResultUnknown)
	got, found, err := w.console[tenantA].HoldOf(ctx(t), "inv_one")
	if err != nil || !found || got.State != "SENT_RESULT_UNKNOWN" || got.Advice != held.AdviceDoNotResend {
		t.Errorf("read %+v %v %v", got, found, err)
	}
}
