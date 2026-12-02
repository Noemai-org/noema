package anchor

import (
	"context"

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

// Result is what the check found.
type Result struct {
	Anchors  int
	Findings []Finding
}

// Checker compares the live chain with every anchor of a tenant.
type Checker struct{ Reader Reader }

// Check compares rows (the tenant's whole verified chain) with every stored anchor version. An unreadable store is an error, never a pass.
func (c Checker) Check(ctx context.Context, tenantID string, rows []chain.Row) (Result, error) {
	return Result{}, errNotBuilt
}
