package bundle

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/record/anchor"
)

// RED STUB (REC-12 anchor check): VerifyAnchored does not check anchors yet; the tests in anchors_test.go fail against it.

// The anchor words.
const (
	AnchorsFormat  = "noema/record-anchors/v1"
	AnchorsChecked = "CHECKED"
	AnchorsNone    = "NONE"

	KindAnchors        Kind = "ANCHORS"
	KindAnchorMismatch Kind = "ANCHOR_MISMATCH"
	KindAnchorTrunc    Kind = "ANCHOR_TRUNCATED"
	KindAnchorBad      Kind = "ANCHOR_MALFORMED"
)

// StoredAnchor is one stored version of an anchor document.
type StoredAnchor struct {
	Key       string `json:"key"`
	VersionID string `json:"version_id"`
	Document  string `json:"document"`
}

// AnchorSet is the anchors of one tenant.
type AnchorSet struct {
	Format   string         `json:"format"`
	TenantID string         `json:"tenant_id"`
	Anchors  []StoredAnchor `json:"anchors"`
}

// VerifyAnchored is a stub.
func VerifyAnchored(bundleJSON, keysJSON, anchorsJSON []byte) (Result, error) {
	return Verify(bundleJSON, keysJSON)
}

// ExportAnchors is a stub.
func ExportAnchors(ctx context.Context, r anchor.Reader, tenantID string) ([]byte, error) {
	return nil, errors.New("not built")
}
