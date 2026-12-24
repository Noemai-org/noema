package trustport

// AMB-02 (A803 item 2, A1290; REQ-AMB-004; INV-16, INV-21, EC-E16): the version of a set that the decision being made records is one plus the sets the Record already holds for the intent. The
// Record is a real migrated PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestAMB02TheNextSetVersionIsOnePlusTheSetsTheRecordHoldsForTheIntent(t *testing.T) {
	w, h := historyWorld(t)
	next := func(set string, want int64) {
		t.Helper()
		if got, err := h.NextSetVersion(recCtx(t), recTenant, "corr_ABC123", set); err != nil || got != want {
			t.Errorf("the next version is %d, %v; want %d", got, err, want)
		}
	}
	add := func(corr, set string) {
		t.Helper()
		if err := w.appendEvent(t, "CANDIDATES_RESOLVED", corr, set, candidaterank.AuditPayload{State: "NEEDS_CLARIFICATION", WhyNot: []string{}, Candidates: []candidaterank.AuditCandidate{}}); err != nil {
			t.Fatal(err)
		}
	}
	next("cns_new00001", 1)
	add("corr_OTHER99", "cns_other01")
	next("cns_new00001", 1) // another intent's set is not counted
	add("corr_ABC123", "cns_first01")
	next("cns_new00001", 2)
	add("corr_ABC123", "cns_second02")
	next("cns_new00001", 3)
	if v, err := h.SetVersion(recCtx(t), recTenant, "corr_ABC123", "cns_second02"); err != nil || v != 2 {
		t.Errorf("the recorded set's own version is %d, %v; want 2, the version it was given before it was recorded", v, err)
	}
	for name, set := range map[string]string{"a set the Record already holds": "cns_first01", "no set": ""} {
		if v, err := h.NextSetVersion(recCtx(t), recTenant, "corr_ABC123", set); !errors.Is(err, ErrClarifyHistory) || v != 0 {
			t.Errorf("%s: version %d, %v; want the history's error", name, v, err)
		}
	}
}

func TestAMB02ANextSetVersionWithNoReaderIsAnErrorNeverOne(t *testing.T) { // INV-16
	if _, err := NewClarifyHistory(ClarifyHistoryConfig{}).NextSetVersion(recCtx(t), recTenant, "corr_ABC123", "cns_new00001"); !errors.Is(err, ErrClarifyHistoryConfig) {
		t.Errorf("no Record reader: %v; want ErrClarifyHistoryConfig", err)
	}
	h := NewClarifyHistory(ClarifyHistoryConfig{Reads: func(string) chain.Queryer { return nil }})
	ctx, cancel := context.WithCancel(recCtx(t))
	cancel()
	if v, err := h.NextSetVersion(ctx, recTenant, "corr_ABC123", "cns_new00001"); err == nil || v != 0 {
		t.Errorf("a tenant with no reader: %d, %v; want an error", v, err)
	}
}
