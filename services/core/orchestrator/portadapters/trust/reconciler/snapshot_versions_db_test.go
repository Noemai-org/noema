package reconcilerport_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	reconcilerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/reconciler"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// NEU-10, DEBT-72 slice B (REQ-RES-001, REQ-CTX-004; INV-21, INV-23): over the real table and the real Reconciler, a snapshot stored under the old name and one stored under the neutral name, sealed
// over one evidence set, give Trust the same answer; both rows carry the same evidence_set_hash and neither is changed. SYNTHETIC.
func TestDBTrustReadsATableThatHoldsBothNameSets(t *testing.T) {
	d := newDBWorld(t, agree()...)
	conf := d.baseConf
	conf.RuleSet = ruleSetWithR1As(t, string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING)) // a pack's rule set names a renamed class by its old name (DEBT-77)
	a, err := reconcilerport.New(reconcilerport.Config{Snapshots: d.store(t), Classifiers: reconcilerport.ReconcilerAt(conf), Pack: finPack(), Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for id, name := range map[string]string{"evs_versionone01": string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), "evs_versiontwo01": "FINALITY_PENDING"} {
		if _, err := d.trust[dbTenantA].Exec(ctx(t), `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
			SELECT $1, tenant_id, correlation_id, evidence_ids, reconciliation_id, $2, evidence_set_hash, sealed_at FROM context_snapshot WHERE snapshot_id = $3`, id, name, snapID); err != nil {
			t.Fatal(err)
		}
	}
	one, err1 := a.Reconcile(ctx(t), dbTenantA, "evs_versionone01")
	two, err2 := a.Reconcile(ctx(t), dbTenantA, "evs_versiontwo01")
	if err1 != nil || err2 != nil {
		t.Fatalf("%v, %v", err1, err2)
	}
	if one.Classification != reconcile.FinalityPending || !reflect.DeepEqual(one, two) {
		t.Errorf("version 1 %+v, version 2 %+v", one, two)
	}
	var names, hashes int
	if err := d.admin.QueryRow(ctx(t), `SELECT count(DISTINCT reconciliation_classification), count(DISTINCT evidence_set_hash) FROM context_snapshot WHERE snapshot_id LIKE 'evs_version%'`).Scan(&names, &hashes); err != nil || names != 2 || hashes != 1 {
		t.Errorf("%d stored names and %d hashes, %v; want 2 and 1", names, hashes, err)
	}
}

// ruleSetWithR1As is the shipped rule set with its rule R1 giving another class: a SYNTHETIC change of a test copy; the pack file is not edited.
func ruleSetWithR1As(t *testing.T, class string) *reconcile.RuleSet {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "packs", "fintech", "recon_rules", "rules.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, r := range doc["rules"].([]any) {
		if m := r.(map[string]any); m["id"] == "R1" {
			m["classification"] = class
		}
	}
	if raw, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	rs, err := reconcile.ParseRuleSet(raw)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}
