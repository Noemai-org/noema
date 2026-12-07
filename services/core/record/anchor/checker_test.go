package anchor

// REQ-AUD-007: the verifier proves the live chain matches every anchor; an offline rewrite is detected against the anchors; an unreadable
// store is never a pass. INV-11. SYNTHETIC chains built with the real hash function.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func publishAt(t *testing.T, r *rig, rows []chain.Row, kind Kind, runID string) Published {
	t.Helper()
	last := rows[len(rows)-1]
	r.h.heads[testTenant] = Head{Seq: last.Seq, Hash: last.Hash}
	p, err := r.p.Publish(tctx(t), testTenant, kind, runID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func checker(r *rig, t *testing.T) Checker { return Checker{Reader: r.f.reader(t, r.clk)} }

func TestACleanChainMatchesEveryAnchorAndAGrownChainStillDoes(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 12, "")
	publishAt(t, r, rows[:5], KindScheduled, "")
	publishAt(t, r, rows[:9], KindRunBoundary, "run-1")
	publishAt(t, r, rows, KindScheduled, "")
	res, err := checker(r, t).Check(tctx(t), testTenant, rows)
	if err != nil || res.Anchors != 3 || len(res.Findings) != 0 {
		t.Fatalf("err %v %+v", err, res)
	}
	grown := chainRows(t, testTenant, 20, "")
	res, err = checker(r, t).Check(tctx(t), testTenant, grown)
	if err != nil || res.Anchors != 3 || len(res.Findings) != 0 {
		t.Fatalf("a chain that grew after the anchors: %v %+v", err, res)
	}
}

func TestAnOfflineRewriteThatIsConsistentInItselfIsDetected(t *testing.T) {
	r := newRig(t)
	honest := chainRows(t, testTenant, 12, "")
	publishAt(t, r, honest[:5], KindScheduled, "")
	anchored := publishAt(t, r, honest, KindScheduled, "")
	// Someone with the database rewrites event 3 and recomputes every hash after it: the chain verifies, the head row can be made to match.
	rewritten := chainRows(t, testTenant, 12, "rewritten")
	if err := verifyRows(rewritten); err != nil {
		t.Fatalf("the rewritten chain must verify on its own: %v", err)
	}
	res, err := checker(r, t).Check(tctx(t), testTenant, rewritten)
	if err != nil || res.Anchors != 2 || len(res.Findings) != 2 {
		t.Fatalf("err %v %+v", err, res)
	}
	var found bool
	for _, f := range res.Findings {
		if f.Kind != FindingMismatch || f.TenantID != testTenant {
			t.Fatalf("finding %+v", f)
		}
		if f.Seq == 12 && f.Key == anchored.Key && f.VersionID == anchored.VersionID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the newest anchor is not named: %+v", res.Findings)
	}
}

func TestATruncatedChainIsDetected(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 12, "")
	publishAt(t, r, rows, KindScheduled, "")
	res, err := checker(r, t).Check(tctx(t), testTenant, rows[:8])
	if err != nil || len(res.Findings) != 1 || res.Findings[0].Kind != FindingTruncated || res.Findings[0].Seq != 12 {
		t.Fatalf("err %v %+v", err, res)
	}
	res, err = checker(r, t).Check(tctx(t), testTenant, nil)
	if err != nil || len(res.Findings) != 1 || res.Findings[0].Kind != FindingTruncated {
		t.Fatalf("an emptied chain: err %v %+v", err, res)
	}
}

func TestAnAnchorThatIsNotTheDocumentTheKeySaysIsMalformed(t *testing.T) {
	rows := chainRows(t, testTenant, 4, "")
	other := goodDoc()
	other.TenantID, other.Seq, other.HeadHash = "ten_Zzzz9999", 4, rows[3].Hash
	otherCanon := mustCanon(t, other)
	bodies := map[string][]byte{
		"not json":          []byte("not json"),
		"another tenant":    otherCanon,
		"not canonical":     append([]byte(" "), otherCanon...),
		"another seq's doc": mustCanon(t, Document{Version: 1, TenantID: testTenant, Seq: 3, HeadHash: rows[2].Hash, Kind: KindScheduled, AnchoredAt: "2026-12-02T08:00:00Z"}),
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			publishAt(t, r, rows, KindScheduled, "")
			if _, err := r.f.writer(t, r.clk).Put(tctx(t), TenantPrefix(testTenant)+"00000000000000000004-SCHEDULED-copy.json", body); err != nil {
				t.Fatal(err)
			}
			res, err := checker(r, t).Check(tctx(t), testTenant, rows)
			if err != nil || res.Anchors != 2 || len(res.Findings) != 1 || res.Findings[0].Kind != FindingMalformed {
				t.Fatalf("err %v %+v", err, res)
			}
		})
	}
}

func mustCanon(t *testing.T, d Document) []byte {
	t.Helper()
	b, err := d.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestASecondVersionAtTheSameKeyWithOtherContentIsFound(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 6, "")
	p := publishAt(t, r, rows, KindScheduled, "")
	liar := p.Document
	liar.HeadHash = hash(99)
	if _, err := r.f.writer(t, r.clk).Put(tctx(t), p.Key, mustCanon(t, liar)); err != nil {
		t.Fatal(err)
	}
	res, err := checker(r, t).Check(tctx(t), testTenant, rows)
	if err != nil || res.Anchors != 2 || len(res.Findings) != 1 || res.Findings[0].Kind != FindingMismatch || res.Findings[0].VersionID == p.VersionID {
		t.Fatalf("err %v %+v", err, res)
	}
}

func TestOtherTenantsAnchorsAreNotRead(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 6, "")
	publishAt(t, r, rows, KindScheduled, "")
	r.h.heads["ten_Bbbb2222"] = Head{Seq: 2, Hash: hash(2)}
	if _, err := r.p.Publish(tctx(t), "ten_Bbbb2222", KindScheduled, ""); err != nil {
		t.Fatal(err)
	}
	res, err := checker(r, t).Check(tctx(t), testTenant, rows)
	if err != nil || res.Anchors != 1 || len(res.Findings) != 0 {
		t.Fatalf("err %v %+v", err, res)
	}
}

type brokenReader struct {
	list, get error
	versions  []Version
}

func (b brokenReader) List(context.Context, string) ([]Version, error) { return b.versions, b.list }
func (b brokenReader) Get(context.Context, string, string) ([]byte, error) {
	return nil, b.get
}

func TestAnUnreadableStoreIsAnErrorNeverAPass(t *testing.T) {
	rows := chainRows(t, testTenant, 3, "")
	boom := errors.New("store down")
	if res, err := (Checker{Reader: brokenReader{list: boom}}).Check(tctx(t), testTenant, rows); !errors.Is(err, boom) || len(res.Findings) != 0 {
		t.Fatalf("list: err %v %+v", err, res)
	}
	versions := []Version{{Key: TenantPrefix(testTenant) + "00000000000000000003-SCHEDULED.json", VersionID: "v1"}}
	if _, err := (Checker{Reader: brokenReader{get: boom, versions: versions}}).Check(tctx(t), testTenant, rows); !errors.Is(err, boom) {
		t.Fatalf("get: err %v", err)
	}
	if _, err := (Checker{}).Check(tctx(t), testTenant, rows); err == nil {
		t.Fatal("a checker with no reader passed")
	}
	if _, err := (Checker{Reader: brokenReader{}}).Check(context.Background(), testTenant, rows); err == nil {
		t.Fatal("a context with no deadline was accepted")
	}
	if _, err := (Checker{Reader: brokenReader{}}).Check(tctx(t), "../x", rows); err == nil {
		t.Fatal("a bad tenant ID was accepted")
	}
}

func TestATenantWithNoAnchorsReportsZeroAnchors(t *testing.T) {
	r := newRig(t)
	res, err := checker(r, t).Check(tctx(t), testTenant, chainRows(t, testTenant, 3, ""))
	if err != nil || res.Anchors != 0 || len(res.Findings) != 0 {
		t.Fatalf("err %v %+v", err, res)
	}
}

var _ = clock.System{}

// A store that lists another tenant's object under this tenant's prefix is not trusted: the anchor is not this tenant's anchor.
func TestAnAnchorListedUnderTheWrongTenantIsMalformed(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, "ten_Bbbb2222", 3, "")
	r.h.heads["ten_Bbbb2222"] = Head{Seq: 3, Hash: rows[2].Hash}
	p, err := r.p.Publish(tctx(t), "ten_Bbbb2222", KindScheduled, "")
	if err != nil {
		t.Fatal(err)
	}
	reader := foreignReader{Reader: r.f.reader(t, r.clk), v: Version{Key: p.Key, VersionID: p.VersionID}}
	res, err := (Checker{Reader: reader}).Check(tctx(t), testTenant, chainRows(t, testTenant, 3, ""))
	if err != nil || len(res.Findings) != 1 || res.Findings[0].Kind != FindingMalformed {
		t.Fatalf("err %v %+v", err, res)
	}
}

type foreignReader struct {
	Reader
	v Version
}

func (f foreignReader) List(context.Context, string) ([]Version, error) { return []Version{f.v}, nil }
