package investigations_test

// TRU-RELEASE-2c, A2137 (REQ-STM-001, REQ-AUD-001, EC-E16): the investigation row takes the end SHADOWED, recorded as INVESTIGATION_STATE_CHANGED in the same transaction; nothing leaves it; another tenant's
// login cannot move it. These tests append to the Record, so they need the signing extension. SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
)

func TestAnInvestigationEndsInShadowedAndTheRecordSaysSo(t *testing.T) {
	w := newStoreWorld(t)
	if _, _, err := w.storeA.Start(ctx(t), withRef(sessA, authnA), start("inv_AA11", "recev_AA11")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []orchestrator.Change{
		{ID: "inv_AA11", From: "RECEIVED", To: "INTERPRETING", FromVersion: 0, ToVersion: 1},
		{ID: "inv_AA11", From: "INTERPRETING", To: "EVALUATING", FromVersion: 1, ToVersion: 2},
		{ID: "inv_AA11", From: "EVALUATING", To: "SHADOWED", FromVersion: 2, ToVersion: 3},
	} {
		if err := w.storeA.AppendChange(ctx(t), sessA, c); err != nil {
			t.Fatalf("%s: %v", c.To, err)
		}
	}
	if st, v := w.row(t, tenantA, "inv_AA11"); st != "SHADOWED" || v != 3 {
		t.Fatalf("row %s v%d", st, v)
	}
	ev := w.events(t, tenantA)
	if len(ev) != 3 || !strings.Contains(ev[2], `"to": "SHADOWED"`) || !strings.Contains(ev[2], `"from": "EVALUATING"`) {
		t.Fatalf("events %v", ev)
	}
	// wrong tenant: the other tenant's login does not see the row and cannot move it
	storeB := &investigations.Store{Pool: w.orchB, Appender: w.storeA.Appender, Inputs: w.inputs}
	if err := storeB.AppendChange(ctx(t), orchestrator.Session{TenantID: tenantB, PrincipalID: "usr_01"}, orchestrator.Change{ID: "inv_AA11", From: "SHADOWED", To: "EVALUATING", FromVersion: 3, ToVersion: 4}); err == nil {
		t.Fatal("another tenant's login moved the row")
	}
	if st, v := w.row(t, tenantA, "inv_AA11"); st != "SHADOWED" || v != 3 {
		t.Fatalf("row after the other tenant's attempt: %s v%d", st, v)
	}
}
