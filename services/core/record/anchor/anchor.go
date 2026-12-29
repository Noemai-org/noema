package anchor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Kind says why a head was anchored.
type Kind string

// The two kinds of REQ-AUD-007: on a schedule, and at every benchmark-run boundary.
const (
	KindScheduled   Kind = "SCHEDULED"
	KindRunBoundary Kind = "RUN_BOUNDARY"
)

// DocumentVersion is the version of the anchor document.
const DocumentVersion = 1

const stampLayout = "2006-01-02T15:04:05Z"

var (
	hashRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	runRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// Document is the object written to the store: identifiers, a hash and a time, never event content.
type Document struct {
	Version    int    `json:"version"`
	TenantID   string `json:"tenant_id"`
	Seq        int64  `json:"seq"`
	HeadHash   string `json:"head_hash"`
	Kind       Kind   `json:"kind"`
	RunID      string `json:"run_id,omitempty"`
	AnchoredAt string `json:"anchored_at"`
}

// checkKind refuses a kind and run ID that do not go together: a run boundary names its run, a scheduled anchor has none.
// ValidRunID reports whether s is a run ID a run-boundary anchor may carry: 1 to 64 letters, digits, - or _.
func ValidRunID(s string) bool { return runRe.MatchString(s) }

func checkKind(kind Kind, runID string) error {
	switch kind {
	case KindScheduled:
		if runID != "" {
			return errors.New("a scheduled anchor has no run ID")
		}
	case KindRunBoundary:
		if !runRe.MatchString(runID) {
			return errors.New("a run-boundary anchor needs a run ID of 1 to 64 letters, digits, - or _")
		}
	default:
		return fmt.Errorf("unknown kind %q", kind)
	}
	return nil
}

// Validate refuses a document that is not exactly what the publisher writes.
func (d Document) Validate() error {
	switch {
	case d.Version != DocumentVersion:
		return fmt.Errorf("%sversion %d is not %d", errPrefix, d.Version, DocumentVersion)
	case !chain.ValidTenantID(d.TenantID):
		return errors.New(errPrefix + "the tenant ID is not valid")
	case d.Seq < 1:
		return errors.New(errPrefix + "the sequence must be at least 1")
	case !hashRe.MatchString(d.HeadHash):
		return errors.New(errPrefix + "the head hash is not a sha256 hash")
	}
	if err := checkKind(d.Kind, d.RunID); err != nil {
		return fmt.Errorf("%s%w", errPrefix, err)
	}
	if t, err := time.Parse(stampLayout, d.AnchoredAt); err != nil || t.Format(stampLayout) != d.AnchoredAt {
		return errors.New(errPrefix + "anchored_at is not a UTC time to the second")
	}
	return nil
}

// Canonical is the RFC 8785 form of the document.
func (d Document) Canonical() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return crypto.CanonicalJSON(d)
}

// TenantPrefix is the key prefix under which a tenant's anchors are listed.
func TenantPrefix(tenantID string) string { return "anchors/v1/" + tenantID + "/" }

// Key is the object key of the document. The sequence is zero-padded so a listing reads in chain order.
func (d Document) Key() string {
	name := fmt.Sprintf("%020d-%s", d.Seq, d.Kind)
	if d.RunID != "" {
		name += "-" + d.RunID
	}
	return TenantPrefix(d.TenantID) + name + ".json"
}

// ParseDocument reads a stored document. It refuses unknown members and any bytes that are not the document's canonical form, so a document
// with a duplicate member, extra white space or trailing bytes is refused as well.
func ParseDocument(b []byte) (Document, error) {
	var d Document
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Document{}, fmt.Errorf("%sparse: %w", errPrefix, err)
	}
	canon, err := d.Canonical()
	if err != nil {
		return Document{}, err
	}
	if !bytes.Equal(canon, b) {
		return Document{}, errors.New(errPrefix + "the bytes are not the canonical form of the document")
	}
	return d, nil
}

// stamp is the time form of AnchoredAt.
func stamp(t time.Time) string { return t.UTC().Format(stampLayout) }
