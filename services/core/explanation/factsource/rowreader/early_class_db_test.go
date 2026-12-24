package rowreader_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// early plants a decision that Trust recorded with a null basis (A663), as T10 records every handoff on an unclear state.
func (w *dbWorld) early(t *testing.T, id, outcome, business string, issued time.Time) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(testpg.DecisionDocJSON(id, tenantA, testpg.FixtureIntentHash, testpg.FixturePolicyVersion, corr)), &doc); err != nil {
		t.Fatal(err)
	}
	doc["evidence_snapshot_id"], doc["policy_version"], doc["outcome"] = nil, nil, outcome
	doc["authority"] = map[string]any{"technical": "PASS", "policy": "NOT_EVALUATED", "business": business}
	doc["issued_at"], doc["expires_at"] = issued.UTC().Format("2006-01-02T15:04:05.000Z"), issued.Add(time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value, turn_id, principal_id)
		VALUES ($1, $2, $3::jsonb, $4, $5, '[]'::jsonb, 'k1', 'aa', '00000000-0000-4000-8000-00000000' || right($1, 4), $6)`, id, tenantA, string(raw), outcome, testpg.FixtureIntentHash, principal)
}

// A1974, A663 (REQ-RES-003): the handoff Trust decides at T10 names no snapshot, and its state is the one the evidence of that same turn was sealed in. The person is told what is known.
func TestDBAHandoffDecidedOnTheReconciliationIsExplainedByTheSnapshotOfItsTurn(t *testing.T) {
	w := newDBWorld(t)
	c := cfg()
	c.NoWriteOutcome, c.ExplainsHandoffs = noWriteOut, map[string]bool{"EXECUTION_OUTCOME_UNKNOWN": true}
	s, err := rowreader.NewSource(c, w.reader, &movementsFake{}, &localesFake{loc: "en-NG"}, clock.NewManual(now))
	if err != nil {
		t.Fatal(err)
	}
	sub := explanation.Subject{TenantID: tenantA, PrincipalID: principal}
	// An earlier turn of the investigation sealed another state over the same evidence.
	if _, err := w.trust[tenantA].Exec(ctx(t), `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		SELECT 'evs_earlier01', tenant_id, correlation_id, evidence_ids, reconciliation_id, 'SUCCESS_CONFIRMED', evidence_set_hash, sealed_at - interval '1 minute' FROM context_snapshot WHERE correlation_id = $1`, corr); err != nil {
		t.Fatal(err)
	}
	w.early(t, "dec_early0001", "ESCALATE", "PASS", sealedAt.Add(time.Second))
	if yes, err := s.ExplainsHandoff(ctx(t), sub, "dec_early0001"); err != nil || !yes {
		t.Fatalf("a handoff at T10: %v %v, want it explained", yes, err)
	}
	if f, err := s.Facts(ctx(t), sub, "dec_early0001"); err != nil || f.Classification != "EXECUTION_OUTCOME_UNKNOWN" || string(f.OutcomeId) != noWriteOut {
		t.Fatalf("facts %+v, %v; want the state of the sealed evidence", f, err)
	}
	// A handoff before the reconciliation says nothing of a state, though an earlier turn sealed one: the evidence was of another question.
	w.early(t, "dec_early0002", "ESCALATE", "NOT_EVALUATED", sealedAt.Add(time.Minute))
	if yes, err := s.ExplainsHandoff(ctx(t), sub, "dec_early0002"); err != nil || yes {
		t.Errorf("a handoff before T10: %v %v, want none and no error", yes, err)
	}
	if _, err := s.Facts(ctx(t), sub, "dec_early0002"); !errors.Is(err, rowreader.ErrNoClassification) {
		t.Errorf("its facts: %v, want ErrNoClassification", err)
	}
	// Evidence sealed after the decision is not what the decision rested on.
	w.early(t, "dec_early0003", "ESCALATE", "PASS", sealedAt.Add(-time.Hour))
	if yes, err := s.ExplainsHandoff(ctx(t), sub, "dec_early0003"); err == nil || yes {
		t.Errorf("a decision older than every snapshot: %v %v, want ErrNoClassification", yes, err)
	}
}
