package anchor

import (
	"errors"
	"time"
)

var errNotBuilt = errors.New("anchor: not built")

// Kind says why a head was anchored.
type Kind string

// The two kinds of REQ-AUD-007: on a schedule, and at every benchmark-run boundary.
const (
	KindScheduled   Kind = "SCHEDULED"
	KindRunBoundary Kind = "RUN_BOUNDARY"
)

// DocumentVersion is the version of the anchor document.
const DocumentVersion = 1

// Document is the object written to the store.
type Document struct {
	Version    int    `json:"version"`
	TenantID   string `json:"tenant_id"`
	Seq        int64  `json:"seq"`
	HeadHash   string `json:"head_hash"`
	Kind       Kind   `json:"kind"`
	RunID      string `json:"run_id,omitempty"`
	AnchoredAt string `json:"anchored_at"`
}

// Validate refuses a document that is not exactly what the publisher writes.
func (d Document) Validate() error { return errNotBuilt }

// Canonical is the RFC 8785 form of the document.
func (d Document) Canonical() ([]byte, error) { return nil, errNotBuilt }

// Key is the object key of the document.
func (d Document) Key() string { return "" }

// TenantPrefix is the key prefix under which a tenant's anchors are listed.
func TenantPrefix(tenantID string) string { return "" }

// ParseDocument reads a stored document. It refuses unknown members and any bytes that are not the document's canonical form.
func ParseDocument(b []byte) (Document, error) { return Document{}, errNotBuilt }

// stamp is the time form of AnchoredAt.
func stamp(t time.Time) string { return "" }
