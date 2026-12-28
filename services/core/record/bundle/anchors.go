package bundle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The anchor check of REC-12 (N8, A830; REQ-AUD-007): a chain kept only in Postgres can be rewritten and re-hashed by someone with database power, and a
// bundle of it verifies. The anchors are the chain heads the Record copied to a write-once store outside Postgres (REC-07). The auditor reads them from
// that store with the read-only credential and passes them beside the bundle and the key set, as the keys are passed (OD-P-155): an anchor inside the
// bundle would come from the same place as the chain it checks. The check is the one the live verifier makes, `anchor.Checker`, over an in-memory view of
// the set, so the two cannot disagree about what a mismatch is. It makes a rewrite detectable; it does not prevent one (D20).

// The anchor words. AnchorsChecked says the anchor check was made over at least one anchor; AnchorsNone says an anchor set was passed and held none, so
// nothing was compared; AnchorsNotChecked (format.go) says no anchor set was passed.
const (
	AnchorsFormat  = "noema/record-anchors/v1"
	AnchorsChecked = "CHECKED"
	AnchorsNone    = "NONE"
)

// The kinds the anchor check adds. The three findings are the live checker's words (anchor.FindingKind).
const (
	KindAnchors        Kind = "ANCHORS"                     // the anchor set is not a record-anchors/v1 document of this bundle's tenant, or has two documents for one version
	KindAnchorMismatch Kind = Kind(anchor.FindingMismatch)  // the chain's hash at an anchored sequence is not the anchored head hash
	KindAnchorTrunc    Kind = Kind(anchor.FindingTruncated) // an anchor names a sequence the bundle does not reach
	KindAnchorBad      Kind = Kind(anchor.FindingMalformed) // a stored anchor is not exactly what the publisher writes
)

// anchorCheckTimeout bounds the in-memory read: the checker requires a deadline, and no network or store is read here.
const anchorCheckTimeout = time.Minute

// StoredAnchor is one stored version of an anchor document: the object key, the store's version ID and the document bytes as stored (the canonical form).
type StoredAnchor struct {
	Key       string `json:"key"`
	VersionID string `json:"version_id"`
	Document  string `json:"document"`
}

// AnchorSet is every stored anchor version of one tenant, in key order.
type AnchorSet struct {
	Format   string         `json:"format"`
	TenantID string         `json:"tenant_id"`
	Anchors  []StoredAnchor `json:"anchors"`
}

var anchorFindingDetail = map[Kind]string{
	KindAnchorMismatch: "the chain's hash at an anchored sequence is not the anchored head hash",
	KindAnchorTrunc:    "an anchor names a sequence the bundle does not reach",
	KindAnchorBad:      "a stored anchor is not exactly what the publisher writes, or is not this tenant's",
}

// VerifyAnchored is Verify and then the anchor check. The chain is checked first and a chain finding is returned before the anchors are read. A clean result
// is AnchorsChecked with the number of anchors read, or AnchorsNone when the set held none: an empty set compares nothing and is never reported as a check.
// A caller therefore tests Result.Anchors == AnchorsChecked, not only err: a nil error with AnchorsNone is a chain that no anchor was compared with.
// The first anchor finding is returned as a *Error whose Seq is the anchored sequence (0 for a malformed document) and whose detail is fixed text: no hash,
// key or document is in it (AGENT-13).
func VerifyAnchored(bundleJSON, keysJSON, anchorsJSON []byte) (Result, error) {
	res, rows, err := verifyChain(bundleJSON, keysJSON)
	if err != nil {
		return Result{}, err
	}
	var set AnchorSet
	bad := func(d string) error { return &Error{Kind: KindAnchors, Detail: d} }
	if err := decodeStrict(anchorsJSON, &set); err != nil {
		return Result{}, bad("the anchor set is not a " + AnchorsFormat + " document")
	}
	switch {
	case set.Format != AnchorsFormat:
		return Result{}, bad("the anchor set format is not " + AnchorsFormat)
	case set.TenantID != res.TenantID:
		return Result{}, bad("the anchor set is not of the bundle's tenant")
	case set.Anchors == nil:
		return Result{}, bad("the anchor set has no anchors member")
	}
	if len(set.Anchors) == 0 {
		res.Anchors = AnchorsNone
		return res, nil
	}
	docs := make(map[anchor.Version]string, len(set.Anchors))
	for _, a := range set.Anchors { // the store has one document for a version: of two, only the first would be compared
		v := anchor.Version{Key: a.Key, VersionID: a.VersionID}
		if doc, ok := docs[v]; ok && doc != a.Document {
			return Result{}, bad("the anchor set has two documents for one version")
		}
		docs[v] = a.Document
	}
	ctx, cancel := context.WithTimeout(context.Background(), anchorCheckTimeout)
	defer cancel()
	got, err := anchor.Checker{Reader: setReader(set)}.Check(ctx, res.TenantID, rows)
	if err != nil {
		return Result{}, fmt.Errorf("%scheck the anchors: %w", errPrefix, err)
	}
	if len(got.Findings) > 0 {
		f := got.Findings[0]
		return Result{}, &Error{Kind: Kind(f.Kind), Seq: f.Seq, Detail: anchorFindingDetail[Kind(f.Kind)]}
	}
	res.Anchors, res.AnchorCount = AnchorsChecked, got.Anchors
	return res, nil
}

// setReader is the anchor set as the checker's read-only view. A listing returns every version of the set whatever the prefix, so the checker itself
// finds a version stored under another tenant's key and reports it malformed instead of the listing hiding it.
type setReader AnchorSet

func (s setReader) List(context.Context, string) ([]anchor.Version, error) {
	out := make([]anchor.Version, len(s.Anchors))
	for i, a := range s.Anchors {
		out[i] = anchor.Version{Key: a.Key, VersionID: a.VersionID}
	}
	return out, nil
}

func (s setReader) Get(_ context.Context, key, versionID string) ([]byte, error) {
	for _, a := range s.Anchors {
		if a.Key == key && a.VersionID == versionID {
			return []byte(a.Document), nil
		}
	}
	return nil, errors.New("the version is not in the anchor set")
}

// ExportAnchors reads every stored anchor version of one tenant through the store's read-only view (the verifier's credential, not the publisher's) and
// returns the anchor set document, in key order, so two exports of one store are the same bytes (INV-21). An unreadable store is an error with no document:
// never an empty set that would read as "no anchors". It appends no event and writes nothing.
func ExportAnchors(ctx context.Context, r anchor.Reader, tenantID string) ([]byte, error) {
	if !chain.ValidTenantID(tenantID) {
		return nil, errors.New(errPrefix + "the tenant id is not of the tenant id shape")
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(errPrefix + "the context needs a deadline")
	}
	if r == nil {
		return nil, errors.New(errPrefix + "the anchor export needs a reader")
	}
	versions, err := r.List(ctx, anchor.TenantPrefix(tenantID))
	if err != nil {
		return nil, fmt.Errorf("%slist the anchors: %w", errPrefix, err)
	}
	sort.SliceStable(versions, func(i, j int) bool {
		if versions[i].Key != versions[j].Key {
			return versions[i].Key < versions[j].Key
		}
		return versions[i].VersionID < versions[j].VersionID
	})
	set := AnchorSet{Format: AnchorsFormat, TenantID: tenantID, Anchors: make([]StoredAnchor, 0, len(versions))}
	for _, v := range versions {
		body, err := r.Get(ctx, v.Key, v.VersionID)
		if err != nil {
			return nil, fmt.Errorf("%sread an anchor: %w", errPrefix, err)
		}
		set.Anchors = append(set.Anchors, StoredAnchor{Key: v.Key, VersionID: v.VersionID, Document: string(body)})
	}
	return json.Marshal(set)
}
