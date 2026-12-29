package verify

// REC-07 (REQ-AUD-007, REQ-AUD-005; INV-11): the verifier also proves the live chain matches every stored anchor, and stores what it found.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The anchor findings as breaks. A mismatch or a truncation proves the live chain differs from a head the store witnessed: the tenant's writes are stopped, as for any chain break. A malformed
// object under the tenant's prefix is an ERROR, not a halt (A2240): it is alerted, counted and stored as malformed, so the status can tell it from a mismatch (the tenant is not CURRENT, acting alone stops,
// reads go on). It does not stop the tenant: the store is write-once, so the object can never be removed, and halting on it would stop the tenant for ever and let anyone who can write to the store shut a tenant down.
const (
	BreakAnchorMismatch  chain.BreakKind = "ANCHOR_MISMATCH"
	BreakAnchorTruncated chain.BreakKind = "ANCHOR_TRUNCATED"
	BreakAnchorMalformed chain.BreakKind = "ANCHOR_MALFORMED"
)

// AnchorChecker compares a tenant's chain with every stored anchor. record/anchor.Checker is the implementation. The anchors are listed before the verification snapshot opens and compared
// after (A2220), so an anchor published while the verifier works is never read as truncation.
type AnchorChecker interface {
	List(ctx context.Context, tenantID string) ([]anchor.Version, error)
	CheckListed(ctx context.Context, tenantID string, listed []anchor.Version, rows []chain.Row) (anchor.Result, error)
}

// AnchorOutcome is what the anchor check found for a tenant.
type AnchorOutcome string

// The outcomes stored with a verification result. NOT_CHECKED is the outcome of a verifier with no anchor checker; ERROR is a store that could not be read (unknown is never a pass).
const (
	AnchorNotChecked AnchorOutcome = "NOT_CHECKED"
	AnchorOK         AnchorOutcome = "OK"
	AnchorNone       AnchorOutcome = "NO_ANCHORS"
	AnchorFindings   AnchorOutcome = "FINDINGS"
	AnchorError      AnchorOutcome = "ERROR"
)

// AnchorReport is the anchor half of one tenant's result.
type AnchorReport struct {
	Outcome  AnchorOutcome
	Anchors  int
	Findings int
	// Malformed is how many of the findings are malformed objects (a subset of Findings).
	Malformed int
	// Voided is how many findings a verified correction, held by the Record, voided. They are not in Findings and do not halt; they are a marker that the wrong anchor was read, found and corrected
	// (never deleted: the Founder's ruling of 28 Dec 2026). The stored result row has no column for it: the Record holds the correction's own event.
	Voided int
	// Newest is the latest anchor that matches the live chain, nil when none does.
	Newest *anchor.Newest
}

// StoredResult is one verification result as it is stored: no event content, no description of a finding.
type StoredResult struct {
	TenantID      string
	VerifiedAt    time.Time
	Chain         Status
	EventsChecked int64
	Anchor        AnchorReport
}

// ResultStore keeps verification results, append-only.
type ResultStore interface {
	Store(ctx context.Context, r StoredResult) error
}

// Execer is the part of the database the PG store needs.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// PGResultStore appends to record_verification_result (migrations 0199, 0228 and 0239) as the result writer's login (record_verify_result, A2240), which holds INSERT on it and nothing else. The verifier's
// own connection (record_verify) holds no INSERT: handed to this store it fails, and the tenant is not reported clean.
type PGResultStore struct{ DB Execer }

// Store appends one row. The row is refused by the table if its counts do not fit its outcome.
func (s PGResultStore) Store(ctx context.Context, r StoredResult) error {
	if s.DB == nil {
		return errors.New(errPrefix + "the result store has no database")
	}
	var seq *int64
	var at *time.Time
	if n := r.Anchor.Newest; n != nil {
		seq, at = &n.Seq, &n.At
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO record_verification_result
		(tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, anchor_malformed, anchor_voided, newest_anchor_seq, newest_anchor_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		r.TenantID, r.VerifiedAt, string(r.Chain), r.EventsChecked, string(r.Anchor.Outcome), r.Anchor.Anchors, r.Anchor.Findings, r.Anchor.Malformed, r.Anchor.Voided, seq, at); err != nil {
		return fmt.Errorf("%sstore the result for %s: %w", errPrefix, r.TenantID, err)
	}
	return nil
}

// halts reports whether a finding stops the tenant's writes.
func halts(k chain.BreakKind) bool { return k != BreakAnchorMalformed }

// checkAnchors compares the tenant's chain with the stored anchors inside the verification snapshot. It returns the report, the first finding that stops the tenant (or, failing that, the first
// finding) and an error when the store could not be read. A store that cannot be read is an ERROR report, never a pass.
func (v *Verifier) checkAnchors(ctx context.Context, q chain.Queryer, tenantID string, listed []anchor.Version, listErr error) (AnchorReport, *Finding, error) {
	if listErr != nil {
		return AnchorReport{Outcome: AnchorError}, nil, fmt.Errorf("%scheck the anchors of %s: %w", errPrefix, tenantID, listErr)
	}
	rows, err := chain.ReadTenantChain(ctx, q, tenantID)
	if err != nil {
		return AnchorReport{Outcome: AnchorError}, nil, err
	}
	res, err := v.Anchors.CheckListed(ctx, tenantID, listed, rows)
	if err != nil {
		return AnchorReport{Outcome: AnchorError}, nil, fmt.Errorf("%scheck the anchors of %s: %w", errPrefix, tenantID, err)
	}
	res, err = applyCorrections(ctx, q, tenantID, res, v.Corrections, v.PinnedCorrectionKeys, v.Clock.Now())
	if err != nil {
		return AnchorReport{Outcome: AnchorError}, nil, err
	}
	rep := AnchorReport{Outcome: AnchorOK, Anchors: res.Anchors, Findings: len(res.Findings), Voided: len(res.Voided), Newest: res.Newest}
	switch {
	case len(res.Findings) > 0:
		rep.Outcome = AnchorFindings
	case res.Anchors == 0:
		rep.Outcome = AnchorNone
	}
	var first *Finding
	for _, f := range res.Findings {
		if f.Kind == anchor.FindingMalformed {
			rep.Malformed++
		}
		kind := map[anchor.FindingKind]chain.BreakKind{
			anchor.FindingMismatch: BreakAnchorMismatch, anchor.FindingTruncated: BreakAnchorTruncated, anchor.FindingMalformed: BreakAnchorMalformed,
		}[f.Kind]
		if kind == "" {
			return AnchorReport{Outcome: AnchorError}, nil, fmt.Errorf("%sthe anchor check returned a finding this verifier does not know", errPrefix)
		}
		cand := &Finding{TenantID: tenantID, Seq: f.Seq, Kind: kind, Detail: "the live chain does not match a stored anchor"}
		if first == nil || (!halts(first.Kind) && halts(kind)) {
			first = cand
		}
	}
	return rep, first, nil
}
