package verify

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The anchor findings as breaks (REC-07, REQ-AUD-007). STUB: red commit.
const (
	BreakAnchorMismatch  chain.BreakKind = "ANCHOR_MISMATCH"
	BreakAnchorTruncated chain.BreakKind = "ANCHOR_TRUNCATED"
	BreakAnchorMalformed chain.BreakKind = "ANCHOR_MALFORMED"
)

// AnchorChecker compares a tenant's chain with every stored anchor.
type AnchorChecker interface {
	Check(ctx context.Context, tenantID string, rows []chain.Row) (anchor.Result, error)
}

// AnchorOutcome is what the anchor check found for a tenant.
type AnchorOutcome string

// The outcomes stored with a verification result.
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
	Newest   *anchor.Newest
}

// StoredResult is one verification result as it is stored.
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

// PGResultStore appends to record_verification_result. STUB: red commit.
type PGResultStore struct{ DB Execer }

// Store appends one row.
func (s PGResultStore) Store(context.Context, StoredResult) error {
	return errors.New(errPrefix + "not built")
}
