package trustpg2_test

// OUT-04 (REQ-RES-005; INV-12): the time a conversation's latest WAIT named, for its own tenant. Real PostgreSQL, real tenant logins. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

func (w *reqWorld) insertWait(t *testing.T, decisionID, issued, until string) {
	t.Helper()
	doc := strings.Replace(testpg.DecisionDocJSON(decisionID, "ten_aa", testpg.FixtureIntentHash, "syn.pol@1.0", "corr_Synth01"), `"ALLOW"`, `"WAIT"`, 1)
	doc = strings.Replace(doc, testpg.FixtureIssuedAt, issued, 1)
	if until != "" {
		doc = strings.Replace(doc, `"outcome"`, `"reevaluate_at":"`+until+`","outcome"`, 1)
	}
	if _, err := w.admin.Exec(reqCtx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, 'ten_aa', $2::jsonb, 'WAIT', $3, '[]', 'k1', 'aa')`,
		decisionID, doc, testpg.FixtureIntentHash); err != nil {
		t.Fatal(err)
	}
}

func TestTheLatestWaitNamesTheTime(t *testing.T) {
	w := newReqWorld(t)
	read := func(tenant, corr string) (time.Time, bool, error) {
		return trustpg2.Waits{Pool: w.clar(tenant).Pool}.Until(reqCtx(t), tenant, corr)
	}
	if _, found, err := read("ten_aa", "corr_Synth01"); found || err != nil {
		t.Errorf("no wait: %v, %v", found, err)
	}
	w.insertWait(t, "dec_z1", "2026-10-01T09:00:01Z", "2026-10-01T09:30:00Z")
	w.insertWait(t, "dec_a2", "2026-10-01T09:00:01.500Z", "2026-10-01T09:40:00Z") // later, though it sorts before the other as text
	at, found, err := read("ten_aa", "corr_Synth01")
	if err != nil || !found || !at.Equal(time.Date(2026, 10, 1, 9, 40, 0, 0, time.UTC)) {
		t.Errorf("%v, %v, %v", at, found, err)
	}
	for _, ask := range [][2]string{{"ten_aa", "corr_other"}, {"ten_bb", "corr_Synth01"}} {
		if _, found, err := read(ask[0], ask[1]); found || err != nil {
			t.Errorf("%v: %v, %v", ask, found, err)
		}
	}
	if _, _, err := (trustpg2.Waits{Pool: w.a.Pool}).Until(context.Background(), "ten_aa", "corr_Synth01"); !errors.Is(err, trustpg2.ErrRequestForm) {
		t.Errorf("no deadline: %v", err)
	}
	w.insertWait(t, "dec_3", "2026-10-01T09:00:02Z", "")
	if _, _, err := read("ten_aa", "corr_Synth01"); !errors.Is(err, trustpg2.ErrWaitTime) {
		t.Errorf("a wait with no time: %v; want an error, never the one before", err)
	}
}
