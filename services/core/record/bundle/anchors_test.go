package bundle_test

// REC-12 (N8, A830) / REQ-AUD-007, REQ-AUD-001; INV-11, INV-21. The anchor check: a bundle is compared with the anchors the Record wrote outside Postgres
// (REC-07). An auditor takes the anchors from the write-once store with the read-only credential and passes them beside the bundle and the key set, the way
// the keys are passed (OD-P-155). All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const zeroHash = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// docFor is the stored anchor of the chain's head at seq, written as the publisher writes it.
func (f *fixture) docFor(t *testing.T, seq int64, mutate func(*anchor.Document)) bundle.StoredAnchor {
	t.Helper()
	d := anchor.Document{Version: anchor.DocumentVersion, TenantID: tenant, Seq: seq, HeadHash: f.b.Events[seq-1].Hash, Kind: anchor.KindScheduled, AnchoredAt: "2026-12-05T07:00:00Z"}
	if mutate != nil {
		mutate(&d)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if canon, err := d.Canonical(); err == nil {
		raw = canon
	}
	return bundle.StoredAnchor{Key: d.Key(), VersionID: "v-" + strings.Repeat("a", 8), Document: string(raw)}
}

func (f *fixture) anchorSet(anchors ...bundle.StoredAnchor) bundle.AnchorSet {
	if anchors == nil {
		anchors = []bundle.StoredAnchor{} // an empty set is [], as ExportAnchors writes it; null is a different (refused) document
	}
	return bundle.AnchorSet{Format: bundle.AnchorsFormat, TenantID: tenant, Anchors: anchors}
}

func (f *fixture) verifyAnchored(t *testing.T, set bundle.AnchorSet) (bundle.Result, error) {
	t.Helper()
	bj, _ := json.Marshal(f.b)
	kj, _ := json.Marshal(f.ks)
	aj, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.VerifyAnchored(bj, kj, aj)
}

// REQ-AUD-007: with the anchors the verifier says it made the anchor check, and how many anchors it read. A chain that grew past an older anchor still matches it.
func TestACleanBundleWithMatchingAnchorsIsAnchorChecked(t *testing.T) {
	f := build(t, 4)
	res, err := f.verifyAnchored(t, f.anchorSet(f.docFor(t, 2, nil), f.docFor(t, 4, nil)))
	if err != nil {
		t.Fatalf("VerifyAnchored: %v", err)
	}
	if res.Anchors != bundle.AnchorsChecked || res.AnchorCount != 2 || res.Events != 4 {
		t.Fatalf("result = %+v; want 4 events, anchors CHECKED, 2 anchors", res)
	}
}

// The test that Verify alone cannot close: a chain cut at the tail with its head rewritten verifies without anchors; with an anchor of the longer chain it is
// ANCHOR_TRUNCATED at the anchored sequence (REQ-AUD-007: "tamper-evident", not tamper-proof).
func TestACutChainWithItsHeadRewrittenFailsTheAnchorCheck(t *testing.T) {
	f := build(t, 4)
	anchored := f.docFor(t, 4, nil)
	f.b.Events = f.b.Events[:2]
	f.b.Head = bundle.Head{Seq: 2, Hash: f.b.Events[1].Hash}
	_, err := f.verifyAnchored(t, f.anchorSet(anchored))
	want(t, err, bundle.KindAnchorTrunc, 4)
}

// A chain whose event at the anchored sequence has another hash is ANCHOR_MISMATCH at that sequence.
func TestAnAnchorOfAnotherHeadIsAMismatch(t *testing.T) {
	f := build(t, 4)
	a := f.docFor(t, 3, func(d *anchor.Document) { d.HeadHash = zeroHash })
	_, err := f.verifyAnchored(t, f.anchorSet(f.docFor(t, 2, nil), a))
	want(t, err, bundle.KindAnchorMismatch, 3)
}

// The anchor check follows the chain check: a tampered bundle is the chain's finding, whatever the anchors say.
func TestAChainFindingComesBeforeAnyAnchorFinding(t *testing.T) {
	f := build(t, 3)
	set := f.anchorSet(f.docFor(t, 3, func(d *anchor.Document) { d.HeadHash = zeroHash }))
	f.b.Events[1].ObjectRef = "grt_9999"
	_, err := f.verifyAnchored(t, set)
	var e *bundle.Error
	if !asError(err, &e) || e.Kind == bundle.KindAnchorMismatch || e.Kind == bundle.KindAnchorTrunc {
		t.Fatalf("err = %v; want the chain's finding, not an anchor finding", err)
	}
}

// A document that is not exactly what the publisher writes is ANCHOR_MALFORMED, never skipped.
func TestAMalformedAnchorDocumentIsAFinding(t *testing.T) {
	f := build(t, 2)
	good := f.docFor(t, 2, nil)
	cases := map[string]func(*bundle.StoredAnchor){
		"white space in the document":      func(a *bundle.StoredAnchor) { a.Document = strings.Replace(a.Document, `{`, "{ ", 1) },
		"a document that is not JSON":      func(a *bundle.StoredAnchor) { a.Document = "nope" },
		"an unknown member":                func(a *bundle.StoredAnchor) { a.Document = strings.Replace(a.Document, `{`, `{"extra":1,`, 1) },
		"a key that is not the document's": func(a *bundle.StoredAnchor) { a.Key = strings.Replace(a.Key, "SCHEDULED", "RUN_BOUNDARY-x", 1) },
		"a key under another tenant":       func(a *bundle.StoredAnchor) { a.Key = strings.Replace(a.Key, tenant, "ten_bb", 1) },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			a := good
			mut(&a)
			_, err := f.verifyAnchored(t, f.anchorSet(a))
			want(t, err, bundle.KindAnchorBad, 0)
		})
	}
	t.Run("a document of another tenant", func(t *testing.T) {
		a := f.docFor(t, 2, func(d *anchor.Document) { d.TenantID = "ten_bb" })
		_, err := f.verifyAnchored(t, f.anchorSet(a))
		want(t, err, bundle.KindAnchorBad, 0)
	})
	t.Run("sequence zero", func(t *testing.T) {
		a := f.docFor(t, 2, func(d *anchor.Document) { d.Seq = 0 })
		_, err := f.verifyAnchored(t, f.anchorSet(a))
		want(t, err, bundle.KindAnchorBad, 0)
	})
}

// No anchor to compare with is not a pass of the anchor check: the result says NONE, so a reader cannot take it for CHECKED.
func TestAnEmptyAnchorSetIsNotAnAnchorCheck(t *testing.T) {
	f := build(t, 2)
	res, err := f.verifyAnchored(t, f.anchorSet())
	if err != nil {
		t.Fatal(err)
	}
	if res.Anchors != bundle.AnchorsNone || res.AnchorCount != 0 {
		t.Fatalf("result = %+v; want anchors NONE and 0", res)
	}
}

// Verify, with no anchors passed, still says plainly that the anchors were not checked.
func TestVerifyAloneStillSaysNotChecked(t *testing.T) {
	res, err := build(t, 2).verify(t)
	if err != nil || res.Anchors != bundle.AnchorsNotChecked || res.AnchorCount != 0 {
		t.Fatalf("Verify = %+v, %v; want anchors NOT_CHECKED", res, err)
	}
}

// The anchor set is a document with a format, one tenant and no other member; a set of another tenant or format is refused whole.
func TestMalformedAnchorSetsAreRefused(t *testing.T) {
	f := build(t, 2)
	bj, _ := json.Marshal(f.b)
	kj, _ := json.Marshal(f.ks)
	good, _ := json.Marshal(f.anchorSet(f.docFor(t, 2, nil)))
	mut := func(from, to string) []byte {
		if !strings.Contains(string(good), from) {
			t.Fatalf("fixture does not contain %q", from)
		}
		return []byte(strings.Replace(string(good), from, to, 1))
	}
	cases := map[string][]byte{
		"not JSON":                    []byte("["),
		"data after the document":     append(append([]byte{}, good...), '{', '}'),
		"another format":              mut(bundle.AnchorsFormat, "noema/record-anchors/v0"),
		"another tenant":              mut(`"tenant_id":"ten_aa"`, `"tenant_id":"ten_bb"`),
		"a tenant of the wrong shape": mut(`"tenant_id":"ten_aa"`, `"tenant_id":"TEN"`),
		"an unknown member":           mut(`"anchors"`, `"extra":1,"anchors"`),
		"a null anchors member":       []byte(`{"format":"` + bundle.AnchorsFormat + `","tenant_id":"ten_aa","anchors":null}`),
	}
	for name, aj := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := bundle.VerifyAnchored(bj, kj, aj)
			want(t, err, bundle.KindAnchors, 0)
		})
	}
}

// INV-21: the same inputs give the same result and the same finding.
func TestVerifyAnchoredIsDeterministic(t *testing.T) {
	f := build(t, 3)
	set := f.anchorSet(f.docFor(t, 1, nil), f.docFor(t, 3, nil))
	r1, e1 := f.verifyAnchored(t, set)
	r2, e2 := f.verifyAnchored(t, set)
	if e1 != nil || e2 != nil || r1 != r2 {
		t.Fatalf("results differ: %+v %v / %+v %v", r1, e1, r2, e2)
	}
}

// AGENT-13: an anchor finding names a sequence and a fixed description; it carries no hash, no key and no document.
func TestAnAnchorFindingCarriesNoHashOrDocument(t *testing.T) {
	f := build(t, 2)
	a := f.docFor(t, 2, func(d *anchor.Document) { d.HeadHash = zeroHash })
	_, err := f.verifyAnchored(t, f.anchorSet(a))
	if err == nil {
		t.Fatal("want a finding")
	}
	for _, leak := range []string{zeroHash, f.b.Events[1].Hash, a.Document, a.VersionID, "sha256:"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("the finding carries %q: %v", leak, err)
		}
	}
}

func asError(err error, target **bundle.Error) bool { return errors.As(err, target) }

// memStore is a read-only view of an anchor store: a listing by prefix and a read by key and version.
type memStore struct {
	versions []anchor.Version
	bodies   map[string]string // key -> body
	listErr  error
	getErr   error
}

func (m *memStore) List(_ context.Context, prefix string) ([]anchor.Version, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	var out []anchor.Version
	for _, v := range m.versions {
		if strings.HasPrefix(v.Key, prefix) {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *memStore) Get(_ context.Context, key, _ string) ([]byte, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	return []byte(m.bodies[key]), nil
}

func (m *memStore) put(a bundle.StoredAnchor) {
	m.versions = append(m.versions, anchor.Version{Key: a.Key, VersionID: a.VersionID})
	if m.bodies == nil {
		m.bodies = map[string]string{}
	}
	m.bodies[a.Key] = a.Document
}

func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// What the auditor's read-only tool writes is what VerifyAnchored reads: the export of the store, verified with the bundle, is CHECKED; another tenant's anchors
// in the same store are not in it.
func TestExportAnchorsRoundTripsAndKeepsToTheTenant(t *testing.T) {
	f := build(t, 4)
	s := &memStore{}
	s.put(f.docFor(t, 4, nil))
	s.put(f.docFor(t, 2, nil))
	other := f.docFor(t, 3, func(d *anchor.Document) { d.TenantID = "ten_bb" })
	s.put(other)
	aj, err := bundle.ExportAnchors(deadline(t), s, tenant)
	if err != nil {
		t.Fatalf("ExportAnchors: %v", err)
	}
	var set bundle.AnchorSet
	if err := json.Unmarshal(aj, &set); err != nil {
		t.Fatal(err)
	}
	if set.Format != bundle.AnchorsFormat || set.TenantID != tenant || len(set.Anchors) != 2 || set.Anchors[0].Key >= set.Anchors[1].Key {
		t.Fatalf("set = %+v; want the format, the tenant and two anchors in key order", set)
	}
	bj, _ := json.Marshal(f.b)
	kj, _ := json.Marshal(f.ks)
	res, err := bundle.VerifyAnchored(bj, kj, aj)
	if err != nil || res.Anchors != bundle.AnchorsChecked || res.AnchorCount != 2 {
		t.Fatalf("VerifyAnchored = %+v, %v; want CHECKED over 2 anchors", res, err)
	}
	again, _ := bundle.ExportAnchors(deadline(t), s, tenant)
	if string(again) != string(aj) {
		t.Fatal("two exports of one store differ (INV-21)")
	}
}

// An unreadable store is an error with no document, never an empty set that would read as "no anchors".
func TestExportAnchorsRefusesAnUnreadableStore(t *testing.T) {
	f := build(t, 2)
	for name, s := range map[string]*memStore{
		"the listing fails": {listErr: errors.New("boom")},
		"a read fails":      func() *memStore { m := &memStore{getErr: errors.New("boom")}; m.put(f.docFor(t, 2, nil)); return m }(),
	} {
		t.Run(name, func(t *testing.T) {
			if aj, err := bundle.ExportAnchors(deadline(t), s, tenant); err == nil || aj != nil {
				t.Fatalf("ExportAnchors = %q, %v; want an error and nothing", aj, err)
			}
		})
	}
}

func TestExportAnchorsRefusesBadInput(t *testing.T) {
	s := &memStore{}
	if _, err := bundle.ExportAnchors(context.Background(), s, tenant); err == nil {
		t.Error("a context with no deadline was accepted")
	}
	if _, err := bundle.ExportAnchors(deadline(t), s, "TEN"); err == nil {
		t.Error("a tenant id of the wrong shape was accepted")
	}
	if _, err := bundle.ExportAnchors(deadline(t), nil, tenant); err == nil {
		t.Error("a nil reader was accepted")
	}
}

// The try-to-break cases of the anchor check (REQ-AUD-007): an empty chain against an anchor, a replayed anchor listed twice, a long listing, an anchor of
// the first event, and the same inputs read by many goroutines at once.
func TestAnchorCheckBoundaries(t *testing.T) {
	t.Run("an empty chain against an anchor of a longer one is truncated", func(t *testing.T) {
		longer := build(t, 3)
		a := longer.docFor(t, 3, nil)
		f := build(t, 0)
		f.b.Head = bundle.Head{Seq: 0, Hash: chainGenesis()}
		_, err := f.verifyAnchored(t, f.anchorSet(a))
		want(t, err, bundle.KindAnchorTrunc, 3)
	})
	t.Run("an anchor listed twice is read twice and still matches", func(t *testing.T) {
		f := build(t, 2)
		a := f.docFor(t, 2, nil)
		res, err := f.verifyAnchored(t, f.anchorSet(a, a))
		if err != nil || res.AnchorCount != 2 {
			t.Fatalf("result = %+v, %v; want CHECKED over 2 reads", res, err)
		}
	})
	t.Run("an anchor of the first event matches", func(t *testing.T) {
		f := build(t, 3)
		if res, err := f.verifyAnchored(t, f.anchorSet(f.docFor(t, 1, nil))); err != nil || res.Anchors != bundle.AnchorsChecked {
			t.Fatalf("result = %+v, %v", res, err)
		}
	})
	t.Run("many anchors are all read", func(t *testing.T) {
		f := build(t, 3)
		var all []bundle.StoredAnchor
		for i := 0; i < 500; i++ {
			a := f.docFor(t, 3, func(d *anchor.Document) { d.Kind = anchor.KindRunBoundary; d.RunID = fmt.Sprintf("run-%04d", i) })
			a.VersionID = fmt.Sprintf("v%04d", i)
			all = append(all, a)
		}
		if res, err := f.verifyAnchored(t, f.anchorSet(all...)); err != nil || res.AnchorCount != 500 {
			t.Fatalf("result = %+v, %v; want 500 anchors read", res, err)
		}
	})
	t.Run("a version ID that is not the one listed is not read", func(t *testing.T) {
		f := build(t, 2)
		a := f.docFor(t, 2, func(d *anchor.Document) { d.HeadHash = zeroHash })
		good := f.docFor(t, 2, nil)
		good.VersionID = "v-other"
		_, err := f.verifyAnchored(t, f.anchorSet(a, good))
		want(t, err, bundle.KindAnchorMismatch, 2)
	})
	t.Run("concurrent reads agree", func(t *testing.T) {
		f := build(t, 4)
		set := f.anchorSet(f.docFor(t, 2, nil), f.docFor(t, 4, nil))
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if res, err := f.verifyAnchored(t, set); err != nil || res.AnchorCount != 2 {
					t.Errorf("result = %+v, %v", res, err)
				}
			}()
		}
		wg.Wait()
	})
}

func chainGenesis() string { return chain.GenesisHash(tenant) }

// REQ-AUD-007: two different documents under one key and one version are refused: the store has one document for a version, and only the first of the two would be compared.
func TestAnAnchorSetWithTwoDocumentsForOneVersionIsRefused(t *testing.T) {
	f := build(t, 2)
	good := f.docFor(t, 2, nil)
	other := good
	other.Document = f.docFor(t, 2, func(d *anchor.Document) { d.HeadHash = zeroHash }).Document
	res, err := f.verifyAnchored(t, f.anchorSet(good, other))
	if want(t, err, bundle.KindAnchors, 0); res != (bundle.Result{}) {
		t.Errorf("%+v beside the refusal", res)
	}
	other.VersionID += "b"
	_, err = f.verifyAnchored(t, f.anchorSet(good, other))
	want(t, err, bundle.KindAnchorMismatch, 2) // under a version of its own it is compared
}
