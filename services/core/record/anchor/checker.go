package anchor

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Version names one stored object version.
type Version struct{ Key, VersionID string }

// Reader is the read-only verifier's view of the store.
type Reader interface {
	List(ctx context.Context, prefix string) ([]Version, error)
	Get(ctx context.Context, key, versionID string) ([]byte, error)
}

// FindingKind is the kind of anchor finding.
type FindingKind string

// The findings. Each is a security event and stops release evidence (REQ-AUD-007).
const (
	FindingMismatch  FindingKind = "ANCHOR_MISMATCH"
	FindingTruncated FindingKind = "ANCHOR_TRUNCATED"
	FindingMalformed FindingKind = "ANCHOR_MALFORMED"
)

// Finding is one anchor the live chain does not match.
type Finding struct {
	Kind      FindingKind
	TenantID  string
	Seq       int64
	Key       string
	VersionID string
}

// Result is what the check found. Anchors counts every stored version that was read, including those that produced a finding.
type Result struct {
	Anchors  int
	Findings []Finding
	// Voided are the findings that a verified correction, held by the Record, voided (REC-07, Founder ruling of 28 Dec 2026). The verifier fills it; the checker never does. A voided finding is
	// never deleted: it leaves Findings (so it no longer halts a tenant) and stays here, as a marker, and in the Record by the correction's own event.
	Voided []Finding
	// Corrections are the correction anchors that parsed, with where each was found. They are not counted in Anchors.
	Corrections []FoundCorrection
	// Newest is the anchor with the latest stamp among those that match the live chain, or nil when none does (or none is stamped at or before the checker's clock).
	Newest *Newest
}

// Newest names the latest matching anchor: its sequence number and the time the publisher stamped on it.
type Newest struct {
	Seq int64
	At  time.Time
}

// Checker compares the live chain with every anchor of a tenant.
type Checker struct {
	Reader Reader
	// Clock is optional. When set, an anchor stamped after it is never the newest: a stamp from the future is a clock jump or a lying store, not evidence of currency.
	Clock clock.Clock
}

// List lists the stored anchor versions of the tenant. A caller that checks a chain read from a snapshot lists first and opens the snapshot after, so that every listed anchor is at or before
// the chain it then reads: an anchor published during the check is newer than the check, never a truncation (A2220).
func (c Checker) List(ctx context.Context, tenantID string) ([]Version, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(errPrefix + "the context needs a deadline")
	}
	if c.Reader == nil {
		return nil, errors.New(errPrefix + "the checker needs a reader")
	}
	if !chain.ValidTenantID(tenantID) {
		return nil, errors.New(errPrefix + "the tenant ID is not valid")
	}
	versions, err := c.Reader.List(ctx, TenantPrefix(tenantID))
	if err != nil {
		return nil, fmt.Errorf("%slist the anchors: %w", errPrefix, err)
	}
	return versions, nil
}

// Check lists the anchors and compares rows with them. Use List and CheckListed when the rows come from a snapshot opened after the listing.
func (c Checker) Check(ctx context.Context, tenantID string, rows []chain.Row) (Result, error) {
	versions, err := c.List(ctx, tenantID)
	if err != nil {
		return Result{}, err
	}
	return c.CheckListed(ctx, tenantID, versions, rows)
}

// CheckListed compares rows (the tenant's whole chain, already verified from genesis) with every listed anchor version. A grown chain still matches an older
// anchor. An unreadable store is an error, never a pass; a tenant with no anchor returns Anchors 0 and the caller decides what that means.
func (c Checker) CheckListed(ctx context.Context, tenantID string, versions []Version, rows []chain.Row) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, errors.New(errPrefix + "the context needs a deadline")
	}
	if c.Reader == nil {
		return Result{}, errors.New(errPrefix + "the checker needs a reader")
	}
	if !chain.ValidTenantID(tenantID) {
		return Result{}, errors.New(errPrefix + "the tenant ID is not valid")
	}
	versions = append([]Version(nil), versions...)
	sort.SliceStable(versions, func(i, j int) bool { return versions[i].Key < versions[j].Key })
	byHash := map[int64]string{}
	for _, r := range rows {
		byHash[r.Seq] = r.Hash
	}
	var res Result
	var now time.Time
	if c.Clock != nil {
		now = c.Clock.Now()
	}
	for _, v := range versions {
		body, err := c.Reader.Get(ctx, v.Key, v.VersionID)
		if err != nil {
			return Result{}, fmt.Errorf("%sread an anchor: %w", errPrefix, err)
		}
		finding := func(kind FindingKind, seq int64) {
			res.Findings = append(res.Findings, Finding{Kind: kind, TenantID: tenantID, Seq: seq, Key: v.Key, VersionID: v.VersionID})
		}
		if IsCorrectionKey(v.Key) {
			// A correction (REC-07, A2241) is read apart from the anchors: it is no anchor, so it is not counted and is never the newest. One that is not a correction of this tenant, at its own key,
			// is a malformed object like any other (and counts as an object read, so that the findings never outnumber what was read). The signature is the verifier's to check.
			c, err := ParseCorrection(body)
			if err != nil || c.Key() != v.Key || c.TenantID != tenantID || !strings.HasPrefix(v.Key, TenantPrefix(tenantID)) {
				res.Anchors++
				finding(FindingMalformed, 0)
				continue
			}
			res.Corrections = append(res.Corrections, FoundCorrection{Doc: c, Key: v.Key, VersionID: v.VersionID})
			continue
		}
		res.Anchors++
		doc, err := ParseDocument(body)
		if err != nil || doc.Key() != v.Key || !strings.HasPrefix(v.Key, TenantPrefix(tenantID)) {
			finding(FindingMalformed, 0)
			continue
		}
		have, ok := byHash[doc.Seq]
		switch {
		case !ok:
			finding(FindingTruncated, doc.Seq)
		case have != doc.HeadHash:
			finding(FindingMismatch, doc.Seq)
		default:
			c.noteMatch(&res, doc, now)
		}
	}
	return res, nil
}

// noteMatch keeps the matching anchor with the latest stamp (the higher sequence on a tie). A stamp after the checker's clock is skipped: a clock that jumped, or a store that lies, must never make a Record
// look recently witnessed. Without a clock the bound is not applied.
func (c Checker) noteMatch(res *Result, doc Document, now time.Time) {
	at, err := time.Parse(stampLayout, doc.AnchoredAt)
	if err != nil || (c.Clock != nil && at.After(now)) {
		return
	}
	if res.Newest == nil || at.After(res.Newest.At) || (at.Equal(res.Newest.At) && doc.Seq > res.Newest.Seq) {
		res.Newest = &Newest{Seq: doc.Seq, At: at}
	}
}
