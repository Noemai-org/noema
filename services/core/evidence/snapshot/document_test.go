package snapshot_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// NEU-10, DEBT-72 slice B (A1487, A1544; REQ-CTX-004, REQ-STM-002, REQ-AUD-001; INV-14, INV-21, AGENT-15): the sealer writes context-snapshot.v2 with the neutral names, and a stored
// document of either version is read under its own contract. All data is SYNTHETIC.

// oldFinalityName is the name a version 1 snapshot stores for FINALITY_PENDING.
const oldFinalityName = string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING)

// renamed is the four classifications of A1067: the old name (context-snapshot.v1) and the neutral one (context-snapshot.v2).
var renamed = map[string]string{
	string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED): "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED",
	oldFinalityName: "FINALITY_PENDING",
	string(contracts.EnumsV1TransactionClassificationREVERSALPENDING): "COMPENSATION_PENDING",
	"REVERSED_CONFIRMED": "COMPENSATION_CONFIRMED",
}

var unchanged = []string{"SUCCESS_CONFIRMED", "REJECTED_CONFIRMED", "POSSIBLE_DUPLICATE", "PARTIAL", "EXECUTION_OUTCOME_UNKNOWN", "CONTRADICTORY_STATE", "EVENT_ORDER_UNCERTAIN", "INSUFFICIENT_EVIDENCE"}

func (w *world) sealAs(t *testing.T, s *snapshot.Sealer, class string, evidenceIDs ...string) (snapshot.Sealed, error) {
	t.Helper()
	tx, err := w.trust[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := s.Seal(ctx(t), tx, snapshot.Input{TenantID: tenantA, CorrelationID: "corr_synthetic", EvidenceIDs: evidenceIDs, ReconciliationID: "rec_synthetic", Classification: class})
	if err != nil {
		_ = tx.Rollback(ctx(t))
		return snapshot.Sealed{}, err
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return sealed, nil
}

// eventPayload is the stored payload of the CONTEXT_SNAPSHOT_SEALED event of one snapshot.
func (w *world) eventPayload(t *testing.T, snapshotID string) []byte {
	t.Helper()
	var raw []byte
	if err := w.admin.QueryRow(ctx(t), `SELECT payload::text::bytea FROM record_event WHERE event_type = 'CONTEXT_SNAPSHOT_SEALED' AND object_ref = $1`, snapshotID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

// REQ-CTX-004, INV-14: every one of the twelve is sealed under its neutral name, in the event and in the row, as version 2.0.
func TestTheSealerWritesVersionTwoUnderTheNeutralName(t *testing.T) {
	w := newWorld(t)
	a1 := w.item(t, tenantA, 1)
	s := w.sealer()
	classes := append([]string{}, unchanged...)
	for _, now := range renamed {
		classes = append(classes, now)
	}
	for _, class := range classes {
		sealed, err := w.sealAs(t, s, class, a1)
		if err != nil {
			t.Fatalf("%s: %v", class, err)
		}
		var row string
		if err := w.admin.QueryRow(ctx(t), `SELECT reconciliation_classification FROM context_snapshot WHERE snapshot_id = $1`, sealed.SnapshotID).Scan(&row); err != nil {
			t.Fatal(err)
		}
		doc, err := snapshot.ParseSealed(w.eventPayload(t, sealed.SnapshotID))
		if err != nil {
			t.Fatalf("%s: the event's own payload does not read back: %v", class, err)
		}
		if doc.SchemaVersion != "2.0" || doc.Reconciliation.Classification != class || row != class || doc.EvidenceSetHash != honest(t, 1) {
			t.Errorf("%s: event %+v, row %q", class, doc, row)
		}
	}
}

// AGENT-15, INV-14: an old name, or a word outside the twelve, is refused before anything is appended: no event and no row.
func TestTheSealerRefusesAnOldNameAndAWordOutsideTheTwelve(t *testing.T) {
	w := newWorld(t)
	a1 := w.item(t, tenantA, 1)
	bad := []string{"", "CONSISTENT", "OUTCOME_UNKNOWN", "finality_pending", "FINALITY_PENDING "}
	for old := range renamed {
		bad = append(bad, old)
	}
	for _, class := range bad {
		if _, err := w.sealAs(t, w.sealer(), class, a1); !errors.Is(err, snapshot.ErrDocument) {
			t.Errorf("%q: %v, want ErrDocument", class, err)
		}
	}
	if n := count(t, w.admin, `SELECT (SELECT count(*) FROM context_snapshot) + (SELECT count(*) FROM record_event WHERE event_type = 'CONTEXT_SNAPSHOT_SEALED')`); n != 0 {
		t.Errorf("%d rows and events left behind", n)
	}
}

// The committed fixtures of both contracts are read by the version they name, with every member as it was written; the invalid ones are refused.
func TestAStoredDocumentIsReadUnderTheVersionItNames(t *testing.T) {
	const dir = "../../../../contracts/fixtures"
	for _, version := range []string{"context-snapshot", "context-snapshot.v2"} {
		files, err := filepath.Glob(filepath.Join(dir, "valid", version, "*.json"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no fixture (%v)", version, err)
		}
		for _, f := range files {
			raw := readFile(t, f)
			got, err := snapshot.ParseSealed(raw)
			if err != nil {
				t.Errorf("%s: %v", f, err)
				continue
			}
			back, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if canonical(t, back) != canonical(t, raw) {
				t.Errorf("%s: read as %s", f, back)
			}
		}
	}
	for old := range renamed {
		raw := readFile(t, filepath.Join(dir, "invalid", "context-snapshot.v2", "old_name_"+strings.ToLower(old)+".json"))
		if _, err := snapshot.ParseSealed(raw); !errors.Is(err, snapshot.ErrDocument) {
			t.Errorf("a version 2 document that names %s: %v, want ErrDocument", old, err)
		}
	}
}

// INV-16: a version this core does not know, a neutral name under version 1 and a malformed document are refused; no version is guessed.
func TestAnUnknownVersionFailsClosed(t *testing.T) {
	doc := func(version, class string) string {
		return `{"schema_version":` + version + `,"tenant_id":"ten_aa","correlation_id":"corr_synthetic","snapshot_id":"evs_synthetic","evidence_ids":["evr_aa1"],"reconciliation":{"reconciliation_id":"rec_synthetic","classification":"` +
			class + `"},"evidence_set_hash":"` + hashN(1) + `","sealed_at":"2026-11-05T09:01:00.000Z"}`
	}
	for _, good := range []string{doc(`"1.0"`, oldFinalityName), doc(`"2.0"`, "FINALITY_PENDING")} {
		if _, err := snapshot.ParseSealed([]byte(good)); err != nil {
			t.Fatalf("the test's own document is refused: %v", err)
		}
	}
	for name, raw := range map[string]string{
		"version 3": doc(`"3.0"`, "FINALITY_PENDING"), "version 0": doc(`"0.9"`, "SUCCESS_CONFIRMED"), "version 10": doc(`"10.0"`, "SUCCESS_CONFIRMED"), "version 20": doc(`"20.0"`, "SUCCESS_CONFIRMED"),
		"no minor": doc(`"2"`, "FINALITY_PENDING"), "a word after the version": doc(`"2.0-x"`, "FINALITY_PENDING"), "an empty version": doc(`""`, "FINALITY_PENDING"), "a newline": doc(`"2.0\n"`, "FINALITY_PENDING"),
		"a number": doc(`2.0`, "FINALITY_PENDING"), "null": doc(`null`, "FINALITY_PENDING"), "a neutral name under version 1": doc(`"1.0"`, "FINALITY_PENDING"),
		"no version": `{"tenant_id":"ten_aa"}`, "not JSON": `{`, "nothing": ``, "a list": `[]`,
		"two documents":         doc(`"2.0"`, "FINALITY_PENDING") + doc(`"2.0"`, "FINALITY_PENDING"),
		"an unknown member":     strings.Replace(doc(`"2.0"`, "FINALITY_PENDING"), `"tenant_id"`, `"extra":1,"tenant_id"`, 1),
		"the version twice":     strings.Replace(doc(`"2.0"`, "FINALITY_PENDING"), `"tenant_id"`, `"schema_version":"1.0","tenant_id"`, 1),
		"another case of a key": strings.Replace(doc(`"2.0"`, "FINALITY_PENDING"), `"schema_version"`, `"Schema_Version"`, 1),
	} {
		if got, err := snapshot.ParseSealed([]byte(raw)); !errors.Is(err, snapshot.ErrDocument) || got.SnapshotID != "" {
			t.Errorf("%s: %+v, %v; want ErrDocument and no document", name, got, err)
		}
	}
}

// INV-21, REQ-AUD-001: a history that holds version 1 and version 2 snapshots of one evidence set verifies as one chain; both have the same evidence_set_hash; the nightly recompute finds both
// OK; and the older event and row are byte for byte what they were.
func TestAMixedHistoryVerifiesAndTheOldSnapshotIsUntouched(t *testing.T) {
	w := newWorld(t)
	a1, a2 := w.item(t, tenantA, 1), w.item(t, tenantA, 2)
	s := w.sealer()
	old := w.sealV1(t, s, oldFinalityName, a1, a2)
	before, rowBefore := string(w.eventPayload(t, old)), w.row(t, old)
	sealed, err := w.sealAs(t, s, "FINALITY_PENDING", a2, a1)
	if err != nil {
		t.Fatal(err)
	}
	v1, err1 := snapshot.ParseSealed(w.eventPayload(t, old))
	v2, err2 := snapshot.ParseSealed(w.eventPayload(t, sealed.SnapshotID))
	if err1 != nil || err2 != nil {
		t.Fatalf("read the history: %v, %v", err1, err2)
	}
	if v1.SchemaVersion != "1.0" || v1.Reconciliation.Classification != oldFinalityName || v2.SchemaVersion != "2.0" || v2.Reconciliation.Classification != "FINALITY_PENDING" {
		t.Errorf("version 1 %+v, version 2 %+v", v1, v2)
	}
	if v1.EvidenceSetHash != v2.EvidenceSetHash || v1.EvidenceSetHash != honest(t, 1, 2) {
		t.Errorf("one evidence set, two hashes: %s and %s", v1.EvidenceSetHash, v2.EvidenceSetHash)
	}
	if string(w.eventPayload(t, old)) != before || w.row(t, old) != rowBefore {
		t.Error("the stored version 1 snapshot changed")
	}
	if n, err := chain.Verify(ctx(t), w.admin, tenantA); err != nil || n != 2 {
		t.Errorf("the chain: %d events, %v; want 2 verified", n, err)
	}
	res, err := snapshot.Recompute(ctx(t), testpg.EvidenceVerifyLogin(t, w.dsn))
	if err != nil || len(res) != 2 || snapshot.AnyFailure(res) {
		t.Errorf("the recompute: %+v, %v", res, err)
	}
}

// sealV1 writes a snapshot as the core did before NEU-10: a version 1.0 payload and its row, both under the old name.
func (w *world) sealV1(t *testing.T, s *snapshot.Sealer, class string, evidenceIDs ...string) string {
	t.Helper()
	const id = "evs_beforeneu10"
	hash := honest(t, 1, 2)
	tx, err := w.trust[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	doc := snapshot.Sealed{SchemaVersion: "1.0", TenantID: tenantA, CorrelationID: "corr_synthetic", SnapshotID: id, EvidenceIDs: evidenceIDs,
		Reconciliation: snapshot.Reconciliation{ReconciliationID: "rec_synthetic", Classification: class}, EvidenceSetHash: hash, SealedAt: "2026-11-05T09:01:00.000Z"}
	if _, err := s.Rec.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: "corr_synthetic", WrittenBy: "core-trust", Actor: "core-trust", EventType: "CONTEXT_SNAPSHOT_SEALED", ObjectRef: id, Payload: doc}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		VALUES ($1, $2, 'corr_synthetic', $3, 'rec_synthetic', $4, $5, '2026-11-05T09:01:00Z')`, id, tenantA, evidenceIDs, class, hash); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *world) row(t *testing.T, id string) (row string) {
	t.Helper()
	if err := w.admin.QueryRow(ctx(t), `SELECT to_jsonb(s)::text FROM context_snapshot s WHERE snapshot_id = $1`, id).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func canonical(t *testing.T, raw []byte) string {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
