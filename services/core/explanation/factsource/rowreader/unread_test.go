package rowreader_test

// OUT-04, A2157 (REQ-EXP-003, REQ-AUD-001; INV-11, INV-12, INV-13): "nothing was read for this refusal" is said from the stored rows alone: the Decision Record, the evidence rows and the sealed snapshots
// of the investigation. What cannot be shown is false or an error. SYNTHETIC rows.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func TestOUT04OnlyARejectForWhichNothingWasReadIsAnUnreadRefusal(t *testing.T) {
	sub := explanation.Subject{TenantID: tenantA, PrincipalID: principal}
	for name, c := range map[string]struct {
		outcome string
		nothing bool
		want    bool
	}{
		"a REJECT and nothing read":          {"REJECT", true, true},
		"a REJECT after a read":              {"REJECT", false, false},
		"an ESCALATE and nothing read":       {"ESCALATE", true, false},
		"an ALLOW and nothing read":          {"ALLOW", true, false},
		"a CLARIFY and nothing read":         {"CLARIFY", true, false},
		"an outcome that is not one of them": {"reject", true, false},
	} {
		r := goodRows()
		r.DecisionOutcome, r.NothingRead, r.Executions = c.outcome, c.nothing, nil
		if got, err := newWorld(t, r).s.RefusedUnread(t.Context(), sub, decision); err != nil || got != c.want {
			t.Errorf("%s: %v, %v; want %v", name, got, err, c.want)
		}
	}
	good := goodRows()
	good.DecisionOutcome, good.NothingRead = "REJECT", true
	w := newWorld(t, good)
	w.r.err = errors.New("synthetic: no store")
	if got, err := w.s.RefusedUnread(t.Context(), sub, decision); got || err == nil {
		t.Errorf("a store that fails: %v, %v; want an error", got, err)
	}
	other := good
	other.DecisionID = "dec_other01"
	if got, err := newWorld(t, other).s.RefusedUnread(t.Context(), sub, decision); got || !errors.Is(err, rowreader.ErrMismatch) {
		t.Errorf("the rows of another decision: %v, %v; want ErrMismatch", got, err)
	}
	for name, s := range map[string]explanation.Subject{"no tenant": {PrincipalID: principal}, "no person": {TenantID: tenantA}} {
		if got, err := newWorld(t, good).s.RefusedUnread(t.Context(), s, decision); got || !errors.Is(err, rowreader.ErrBadRequest) {
			t.Errorf("%s: %v, %v; want ErrBadRequest", name, got, err)
		}
	}
	var none *rowreader.Source
	if got, err := none.RefusedUnread(t.Context(), sub, decision); got || err == nil {
		t.Errorf("no source: %v, %v", got, err)
	}
}

const earlyCorr = "corr_early01"

// unreadDecision plants a decision of an investigation of its own that names no snapshot.
func (w *dbWorld) unreadDecision(t *testing.T, id, outcome string) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(testpg.DecisionDocJSON(id, tenantA, testpg.FixtureIntentHash, testpg.FixturePolicyVersion, earlyCorr)), &doc); err != nil {
		t.Fatal(err)
	}
	doc["evidence_snapshot_id"], doc["outcome"], doc["reason_codes"], doc["intent_id"] = nil, outcome, []string{"SYN_REASON"}, "int_early01"
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	intent, err := json.Marshal(map[string]any{"intent_id": "int_early01", "tenant_id": tenantA, "correlation_id": earlyCorr, "version": 1, "status": "VALIDATED", "intent_node": node,
		"source": map[string]any{"locale_detected": []string{"en-NG"}}, "slots": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at) VALUES ($1, 'int_early01', 1, $2, $3, $4, $5::jsonb, $6) ON CONFLICT DO NOTHING`,
		tenantA, node, testpg.FixtureIntentHash, earlyCorr, string(intent), sealedAt)
	w.exec(t, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, $4, $5, '[]'::jsonb, 'k1', 'aa')`,
		id, tenantA, string(raw), outcome, testpg.FixtureIntentHash)
}

// evidenceOf plants one evidence row, as the Evidence Layer stores one for each read.
func (w *dbWorld) evidenceOf(t *testing.T, tenant, correlation, tag string) {
	t.Helper()
	hash := testpg.FixtureIntentHash
	if _, err := w.evidence[tenant].Exec(ctx(t), `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ('pay_' || $1::text, $2, '{"synthetic": true}', $3, 'S2_internal', $4)`,
		tag, tenant, hash, sealedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := w.evidence[tenant].Exec(ctx(t), `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds, authority_class,
		resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
		VALUES ('evr_' || $1::text, $2, $3, 'syn.src.ledger', 'rec-1', 'TRUST', $4, $4, 300, 'NONE', 'res_synthetic', 'prn_synthetic', 'S2_internal', 'KNOWN', $5, 'pay_' || $1::text, $4)`, tag, tenant, correlation, sealedAt, hash); err != nil {
		t.Fatal(err)
	}
}

func TestDBOUT04TheRowsSayWhetherAnythingWasRead(t *testing.T) {
	read := func(w *dbWorld, id string) bool {
		t.Helper()
		got, err := w.reader.Read(ctx(t), tenantA, id)
		if err != nil {
			t.Fatal(err)
		}
		return got.NothingRead
	}
	// Another investigation's evidence and another tenant's are not this one's: the world already holds a sealed snapshot of another correlation.
	w := newDBWorld(t)
	w.unreadDecision(t, "dec_early01", "REJECT")
	w.evidenceOf(t, tenantB, earlyCorr, "foreign")
	if !read(w, "dec_early01") {
		t.Error("nothing was read for the investigation, and the rows do not say so")
	}
	// One evidence row, of any turn of the investigation and with no snapshot sealed over it, is a read.
	w.evidenceOf(t, tenantA, earlyCorr, "early")
	if read(w, "dec_early01") {
		t.Error("an evidence row of the investigation: the rows say nothing was read")
	}
	// A sealed snapshot is a read by itself.
	w = newDBWorld(t)
	w.unreadDecision(t, "dec_early01", "REJECT")
	if _, err := w.trust[tenantA].Exec(ctx(t), `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		SELECT 'evs_early01', tenant_id, $1, evidence_ids, 'rec_early', reconciliation_classification, evidence_set_hash, sealed_at FROM context_snapshot WHERE snapshot_id = $2`, earlyCorr, snapID); err != nil {
		t.Fatal(err)
	}
	if read(w, "dec_early01") {
		t.Error("a sealed snapshot of the investigation: the rows say nothing was read")
	}
	// A decision that names its snapshot rests on what was read, even when it is a REJECT.
	w = newDBWorld(t)
	if read(w, decision) {
		t.Error("a decision on a snapshot: the rows say nothing was read")
	}
}

// The whole read of the face over the stored rows: the REJECT is an unread refusal, an ESCALATE of the same shape is not.
func TestDBOUT04TheFaceReadsTheStoredDecision(t *testing.T) {
	sub := explanation.Subject{TenantID: tenantA, PrincipalID: principal}
	for outcome, want := range map[string]bool{"REJECT": true, "ESCALATE": false} {
		w := newDBWorld(t)
		w.unreadDecision(t, "dec_early01", outcome)
		if got, err := w.source(t).RefusedUnread(ctx(t), sub, "dec_early01"); err != nil || got != want {
			t.Errorf("%s: %v, %v; want %v", outcome, got, err, want)
		}
		if got, err := w.source(t).RefusedUnread(ctx(t), explanation.Subject{TenantID: tenantB, PrincipalID: principal}, "dec_early01"); got || !errors.Is(err, rowreader.ErrNotFound) {
			t.Errorf("another tenant's: %v, %v; want ErrNotFound", got, err)
		}
	}
}
