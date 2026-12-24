package replay

// NEU-10, DEBT-72 slice B; INV-21, INV-16: one decision over one evidence set replays to the same result whether its snapshot was sealed as context-snapshot.v1 or as context-snapshot.v2, and a
// snapshot of a version the core does not know is never SAME. The facts answer only from the sealed document the query names. SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// sealedFacts answers for a query from the stored document of the snapshot it names, over the evidence it holds.
type sealedFacts struct {
	docs     map[string]string
	evidence map[string]string // evidence id to payload hash
	read     map[string]snapshot.Sealed
}

func (s sealedFacts) PolicyFacts(ctx context.Context, q intake.PolicyQuery, need intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	doc, err := snapshot.ParseSealed([]byte(s.docs[q.SnapshotID]))
	if err != nil {
		return intakeadapters.FactSet{}, err
	}
	var pairs []snapshot.Pair
	for _, id := range doc.EvidenceIDs {
		pairs = append(pairs, snapshot.Pair{EvidenceID: id, PayloadHash: s.evidence[id]})
	}
	if h, err := snapshot.SetHash(pairs); err != nil || h != doc.EvidenceSetHash {
		return intakeadapters.FactSet{}, errors.New("the evidence is not the sealed set")
	}
	s.read[q.SnapshotID] = doc
	return facts{}.PolicyFacts(ctx, q, need)
}

func TestADecisionReplaysTheSameOverAVersionOneAndAVersionTwoSnapshot(t *testing.T) {
	hash := func(n int) string { return fmt.Sprintf("sha256:%064x", n) }
	set, err := snapshot.SetHash([]snapshot.Pair{{EvidenceID: "evr_aa1", PayloadHash: hash(1)}, {EvidenceID: "evr_aa2", PayloadHash: hash(2)}})
	if err != nil {
		t.Fatal(err)
	}
	doc := func(id, version, class string) string {
		return `{"schema_version":"` + version + `","tenant_id":"ten_aa","correlation_id":"corr_synthetic","snapshot_id":"` + id + `","evidence_ids":["evr_aa1","evr_aa2"],"reconciliation":{"reconciliation_id":"rec_synthetic","classification":"` +
			class + `"},"evidence_set_hash":"` + set + `","sealed_at":"2026-11-05T09:01:00.000Z"}`
	}
	f := sealedFacts{read: map[string]snapshot.Sealed{}, evidence: map[string]string{"evr_aa1": hash(1), "evr_aa2": hash(2)}, docs: map[string]string{
		"evs_one": doc("evs_one", "1.0", string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING)), "evs_two": doc("evs_two", "2.0", "FINALITY_PENDING"), "evs_three": doc("evs_three", "3.0", "FINALITY_PENDING")}}
	policies, _ := pinnedPolicies(t, f)
	replayOf := func(snapshotID string) Result {
		d := recorded("dec_1", "ALLOW", nil, lookup)
		d.PolicyVersion, d.SnapshotID, d.Queries[0].SnapshotID = composite(t, publicationOf(t, realPack(t), t1).Version), snapshotID, snapshotID
		got, err := Replayer{Source: newSource(d), Policies: policies}.Replay(ctx(t), tenant, "dec_1")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	one, two := replayOf("evs_one"), replayOf("evs_two")
	if one.Verdict != VerdictSame || !reflect.DeepEqual(one, two) {
		t.Errorf("version 1 %+v, version 2 %+v; want SAME twice", one, two)
	}
	if f.read["evs_one"].EvidenceSetHash != set || f.read["evs_two"].EvidenceSetHash != set {
		t.Errorf("the replays read %+v", f.read)
	}
	if got := replayOf("evs_three"); got.Verdict != VerdictUnknown {
		t.Errorf("an unknown version replayed as %s", got.Verdict)
	}
}
