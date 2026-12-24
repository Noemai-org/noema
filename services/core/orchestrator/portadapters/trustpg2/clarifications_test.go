package trustpg2_test

// A779 (interim, relayed; REQ-AMB-005, REQ-TRU-003; INV-12): the lookup of a clarification by id. The answer route finds the question its id names, for the session's tenant only, from
// the CLARIFY Decision Record's `clarification` object; another tenant's, an unknown id and a record of another outcome are one answer, not found; two records with one id are an error,
// never the first of two. Real PostgreSQL, real tenant logins. All data is SYNTHETIC.

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

const clarJSON = `{"clarification_id":"clr_8Slot1","slot":"when","question_key":"sim.clarify.when","options":[],"expires_at":"2026-10-01T09:57:04Z","round":1,"mode":"SLOT"}`

// insertDecision stores a Decision Record of the given outcome whose document carries the given clarification member (empty: none).
func (w *reqWorld) insertDecision(t *testing.T, tenant, decisionID, intentID, outcome, clarification string) {
	t.Helper()
	extra := ""
	if clarification != "" {
		extra = `, "clarification": ` + clarification
	}
	basis := `"evidence_snapshot_id":null,"policy_version":null,"evidence_freshness":null`
	if outcome == "ALLOW" {
		basis = `"evidence_snapshot_id":"evs_synth01","policy_version":"sim.pol@3.2","evidence_freshness":[]`
	}
	doc := `{"decision_id":"` + decisionID + `","tenant_id":"` + tenant + `","outcome":"` + outcome + `","sig":{"key_id":"k1","value":"aa"},"intent_id":"` + intentID + `","correlation_id":"corr_Synth01",` +
		`"intent_hash":"` + testpg.FixtureIntentHash + `","issued_at":"2026-10-01T09:00:00Z","expires_at":"2026-10-01T10:00:00Z",` + basis + `,` +
		`"authority":{"technical":"PASS","policy":"PASS","business":"PASS"}` + extra + `}`
	if _, err := w.admin.Exec(reqCtx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, $3::jsonb, $4, $5, '[]', 'k1', 'aa')`, decisionID, tenant, doc, outcome, testpg.FixtureIntentHash); err != nil {
		t.Fatal(err)
	}
}

func (w *reqWorld) clar(tenant string) trustpg2.Clarifications {
	if tenant == "ten_bb" {
		return trustpg2.Clarifications{Pool: w.b.Pool}
	}
	return trustpg2.Clarifications{Pool: w.a.Pool}
}

func TestTheClarificationTheIDNamesIsReadWithWhatTheAnswerRouteNeeds(t *testing.T) {
	w := newReqWorld(t)
	w.insertDecision(t, "ten_aa", "dec_Clar0001", "int_Synth01", "CLARIFY", clarJSON)
	got, ok, err := w.clar("ten_aa").ByID(reqCtx(t), "ten_aa", "clr_8Slot1")
	if err != nil || !ok {
		t.Fatalf("ByID: ok=%v err=%v; want the stored question", ok, err)
	}
	want := time.Date(2026, 10, 1, 9, 57, 4, 0, time.UTC)
	if got.ClarificationID != "clr_8Slot1" || got.DecisionID != "dec_Clar0001" || got.CorrelationID != "corr_Synth01" || got.IntentID != "int_Synth01" || got.Slot != "when" ||
		got.Mode != "SLOT" || got.QuestionKey != "sim.clarify.when" || got.Round != 1 || !got.ExpiresAt.Equal(want) {
		t.Errorf("ByID = %+v; want the question of dec_Clar0001 (slot when, mode SLOT, round 1, expiry %v)", got, want)
	}
}

// AMB-03 (REQ-AMB-005): a question about candidates is read with its set, its attribute, its options in the order they were shown and the id of "none of these".
func TestAMB03TheOptionsOfAQuestionAreReadWithTheirSet(t *testing.T) {
	w := newReqWorld(t)
	w.insertDecision(t, "ten_aa", "dec_Clar0002", "int_Synth01", "CLARIFY", `{"clarification_id":"clr_8Opts2","slot":"subject","question_key":"sim.clarify.by_day","options":[{"option_id":"opt_1","label":"on Monday"},{"option_id":"opt_2","label":"on Friday"}],
		"expires_at":"2026-10-01T09:57:04Z","round":1,"mode":"ATTRIBUTE","attribute":"day","candidate_set_id":"cns_set1","candidate_set_version":3,"none_option_id":"opt_none"}`)
	got, ok, err := w.clar("ten_aa").ByID(reqCtx(t), "ten_aa", "clr_8Opts2")
	if err != nil || !ok {
		t.Fatalf("ByID: ok=%v err=%v", ok, err)
	}
	want := []trustpg2.AskedOption{{ID: "opt_1", Label: "on Monday"}, {ID: "opt_2", Label: "on Friday"}}
	if got.CandidateSetID != "cns_set1" || got.CandidateSetVersion != 3 || got.Attribute != "day" || got.NoneOptionID != "opt_none" || !slices.Equal(got.Options, want) {
		t.Errorf("ByID = %+v", got)
	}
}

func TestAnotherTenantsAnUnknownOrANonClarifyRecordIsNotFound(t *testing.T) {
	w := newReqWorld(t)
	w.insertDecision(t, "ten_aa", "dec_Clar0001", "int_Synth01", "CLARIFY", clarJSON)
	w.insertDecision(t, "ten_aa", "dec_Stray001", "int_Synth03", "ALLOW", `{"clarification_id":"clr_8Stray","slot":"when","question_key":"k","options":[],"expires_at":"2026-10-01T09:57:04Z","round":1,"mode":"SLOT"}`)
	for name, c := range map[string]struct {
		store  trustpg2.Clarifications
		tenant string
		id     string
	}{
		"tenant B's login asks tenant A's id":     {w.clar("ten_bb"), "ten_bb", "clr_8Slot1"},
		"tenant B's name on tenant A's login":     {w.clar("ten_aa"), "ten_bb", "clr_8Slot1"},
		"tenant A's name on tenant B's login":     {w.clar("ten_bb"), "ten_aa", "clr_8Slot1"},
		"an unknown id":                           {w.clar("ten_aa"), "ten_aa", "clr_NoSuchOne"},
		"a member on a record that is no CLARIFY": {w.clar("ten_aa"), "ten_aa", "clr_8Stray"},
	} {
		got, ok, err := c.store.ByID(reqCtx(t), c.tenant, c.id)
		if ok || err != nil || got.ClarificationID != "" {
			t.Errorf("%s: %+v ok=%v err=%v; want not found and no error", name, got, ok, err)
		}
	}
}

func TestTwoRecordsWithOneClarificationIDAreAnErrorNeverTheFirstOfTwo(t *testing.T) {
	w := newReqWorld(t)
	w.insertDecision(t, "ten_aa", "dec_Clar0001", "int_Synth01", "CLARIFY", clarJSON)
	w.insertDecision(t, "ten_aa", "dec_Clar0002", "int_Synth02", "CLARIFY", strings.Replace(clarJSON, `"round":1`, `"round":2`, 1)) // another round: migration 0085 stores one question per round
	if got, ok, err := w.clar("ten_aa").ByID(reqCtx(t), "ten_aa", "clr_8Slot1"); !errors.Is(err, trustpg2.ErrClarificationAmbiguous) || ok || got.ClarificationID != "" {
		t.Errorf("ByID = %+v ok=%v err=%v; want ErrClarificationAmbiguous and no question", got, ok, err)
	}
}

func TestAMalformedTenantOrIDAndAContextWithNoDeadlineAreErrRequestForm(t *testing.T) {
	w := newReqWorld(t)
	for name, c := range map[string]struct{ tenant, id string }{"a bad tenant": {"ten aa'", "clr_8Slot1"}, "a bad id": {"ten_aa", "clr_8 Slot'"}, "an empty id": {"ten_aa", ""}} {
		if _, ok, err := w.clar("ten_aa").ByID(reqCtx(t), c.tenant, c.id); ok || !errors.Is(err, trustpg2.ErrRequestForm) {
			t.Errorf("%s: ok=%v err=%v; want ErrRequestForm", name, ok, err)
		}
	}
	if _, ok, err := w.clar("ten_aa").ByID(t.Context(), "ten_aa", "clr_8Slot1"); ok || !errors.Is(err, trustpg2.ErrRequestForm) {
		t.Errorf("no deadline: ok=%v err=%v; want ErrRequestForm", ok, err)
	}
	if _, ok, err := (trustpg2.Clarifications{}).ByID(reqCtx(t), "ten_aa", "clr_8Slot1"); ok || !errors.Is(err, trustpg2.ErrRequestForm) {
		t.Errorf("no pool: ok=%v err=%v; want ErrRequestForm", ok, err)
	}
}
