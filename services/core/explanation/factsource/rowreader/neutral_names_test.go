package rowreader_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// NEU-10, DEBT-72 slice B (A1544: the explainer reads both names through platform/classname and the pack keys are not renamed; REQ-EXP-001, REQ-RES-003; INV-14, INV-21). SYNTHETIC.

// renamedNames is the four classifications of A1067: the name a version 1 snapshot stores, which the packs' keys use, and the neutral name a version 2 snapshot stores.
var renamedNames = map[string]string{
	string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED): string(contracts.EnumsV3TransactionClassificationORIGINAPPLIEDCOUNTERPARTUNCONFIRMED),
	string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING):            string(contracts.EnumsV3TransactionClassificationFINALITYPENDING),
	string(contracts.EnumsV1TransactionClassificationREVERSALPENDING):              string(contracts.EnumsV3TransactionClassificationCOMPENSATIONPENDING),
	"REVERSED_CONFIRMED": string(contracts.EnumsV3TransactionClassificationCOMPENSATIONCONFIRMED),
}

func document(t *testing.T, f contracts.ExplanationFactsV4) string {
	t.Helper()
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The facts of one decision are byte for byte the same whichever name its snapshot stores: the classification is the packs' key and the advice of that key is in them. So nothing that reads the
// facts, a recorded request included, can tell the two versions apart.
func TestTheFactsAreTheSameUnderTheStoredOldAndNeutralName(t *testing.T) {
	for old, neutral := range renamedNames {
		for _, adviceKey := range []string{old, neutral} { // a pack may key its advice by either name (DEBT-77 renames no key today)
			advice := withAdvice(map[string][]string{adviceKey: {adviceCode}})
			rows := goodRows()
			rows.Classification = old
			before := newWorld(t, rows, advice).facts(t)
			rows.Classification = neutral
			after := newWorld(t, rows, advice).facts(t)
			if before.Classification != old || len(before.Advice) != 1 || before.Advice[0] != adviceCode {
				t.Errorf("%s, advice under %s: classification %q advice %v", old, adviceKey, before.Classification, before.Advice)
			}
			if document(t, after) != document(t, before) {
				t.Errorf("%s, advice under %s: the facts differ:\n%s\n%s", neutral, adviceKey, document(t, before), document(t, after))
			}
		}
	}
}

// One class listed under both of its names is refused: which advice holds would be a guess (AGENT-16).
func TestAdviceUnderBothNamesOfOneClassIsRefused(t *testing.T) {
	for old, neutral := range renamedNames {
		c := cfg()
		c.Advice = map[string][]string{old: {adviceCode}, neutral: {"SYN_OTHER"}}
		if _, err := rowreader.NewSource(c, &readerFake{}, &movementsFake{}, &localesFake{}, clock.NewManual(now)); !errors.Is(err, rowreader.ErrConfig) {
			t.Errorf("%s and %s: %v, want ErrConfig", old, neutral, err)
		}
	}
}

// Only the sealed classification is read under two names (V on noema#1567): the verdict that replaces it, and a stored word outside the twelve, pass as they are; the explainer has no template for
// such a word and blocks.
func TestOnlyASealedClassificationIsReadUnderTwoNames(t *testing.T) {
	rows := goodRows()
	rows.Classification = "FINALITY_PENDING"
	byVerdict := func(c *rowreader.Config) { c.ExplainsByVerdict = map[string]bool{writeOut: true} }
	if f := newWorld(t, rows, byVerdict).facts(t); f.Classification != "ACHIEVED" {
		t.Errorf("the verdict variant is %q", f.Classification)
	}
	rows.Classification = "SYN_NOT_A_CLASS"
	if f := newWorld(t, rows).facts(t); f.Classification != "SYN_NOT_A_CLASS" || len(f.Advice) != 0 {
		t.Errorf("a word outside the twelve: %q %v", f.Classification, f.Advice)
	}
}

// The same over the real table: one tenant's history holds a snapshot of each version, and both decisions give the same facts (INV-21). Neither row is changed by the read.
func TestDBATableHoldingBothNameSetsIsExplained(t *testing.T) {
	w := newDBWorld(t)
	stored := func() (s string) {
		t.Helper()
		if err := w.admin.QueryRow(ctx(t), `SELECT string_agg(to_jsonb(s)::text, ' ' ORDER BY snapshot_id) FROM context_snapshot s`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	const again = `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		SELECT $1, tenant_id, correlation_id, evidence_ids, reconciliation_id, $2, evidence_set_hash, sealed_at FROM context_snapshot WHERE snapshot_id = $3`
	for snapshotID, class := range map[string]string{"evs_versionone01": string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), "evs_versiontwo01": "FINALITY_PENDING"} {
		if _, err := w.trust[tenantA].Exec(ctx(t), again, snapshotID, class, snapID); err != nil {
			t.Fatal(err)
		}
	}
	w.decision(t, tenantA, "dec_versionone01", "evs_versionone01")
	w.decision(t, tenantA, "dec_versiontwo01", "evs_versiontwo01")
	before := stored()
	docs := map[string]string{}
	for _, id := range []string{"dec_versionone01", "dec_versiontwo01"} {
		f, err := w.source(t).Facts(ctx(t), explanation.Subject{TenantID: tenantA, PrincipalID: principal}, id)
		if err != nil || f.Classification != string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING) {
			t.Fatalf("%s: classification %q, %v; want the pack's key", id, f.Classification, err)
		}
		docs[id] = document(t, f)
	}
	if docs["dec_versionone01"] != docs["dec_versiontwo01"] {
		t.Errorf("the facts differ:\n%s\n%s", docs["dec_versionone01"], docs["dec_versiontwo01"])
	}
	if stored() != before {
		t.Error("a stored snapshot changed")
	}
}
