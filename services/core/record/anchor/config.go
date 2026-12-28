package anchor

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"time"
)

// anchorLimitsSchemaVersion is the schema_version of the pack's anchor_limits.json.
const anchorLimitsSchemaVersion = "1.0"

type limitsDocument struct {
	SchemaVersion   string           `json:"schema_version"`
	PackID          string           `json:"pack_id"`
	Label           string           `json:"label"`
	AnchorPublisher *publisherLimits `json:"anchor_publisher"`
}

type publisherLimits struct {
	IntervalS       *int64 `json:"interval_s"`
	Attempts        *int   `json:"attempts"`
	AttemptTimeoutS *int64 `json:"attempt_timeout_s"`
	BackoffS        *int64 `json:"backoff_s"`
	MaxBackoffS     *int64 `json:"max_backoff_s"`
}

// LoadConfig reads the publisher's schedule and retry budget from the bytes of the pack's anchor_limits.json (REC-07, A838, A843). The values are
// pack data (AGENT-16, REQ-OPS-003): the code carries no default. packID is the id of the pack the caller loaded the document from; it is required (an empty id is refused) and the
// code names no pack (INV-14, A1050). The document is strict: an unknown member, a missing member, a pack other than packID, a label other than SYNTHETIC, trailing data and any value
// Config.Validate refuses are all errors.
func LoadConfig(data []byte, packID string) (Config, error) {
	if packID == "" {
		return Config{}, errors.New(errPrefix + "the anchor limits need the id of the pack they were loaded from")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc limitsDocument
	if err := dec.Decode(&doc); err != nil {
		return Config{}, errors.New(errPrefix + "the anchor limits are not a valid document")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Config{}, errors.New(errPrefix + "the anchor limits carry data after the document")
	}
	if doc.SchemaVersion != anchorLimitsSchemaVersion || doc.PackID != packID || doc.Label != "SYNTHETIC" {
		return Config{}, errors.New(errPrefix + "the anchor limits name another schema version, pack or label")
	}
	p := doc.AnchorPublisher
	if p == nil || p.IntervalS == nil || p.Attempts == nil || p.AttemptTimeoutS == nil || p.BackoffS == nil || p.MaxBackoffS == nil {
		return Config{}, errors.New(errPrefix + "the anchor limits lack a member")
	}
	for _, secs := range []int64{*p.IntervalS, *p.AttemptTimeoutS, *p.BackoffS, *p.MaxBackoffS} {
		if secs > math.MaxInt64/int64(time.Second) {
			return Config{}, errors.New(errPrefix + "an anchor limit is too large to be a duration")
		}
	}
	c := Config{
		Interval:       time.Duration(*p.IntervalS) * time.Second,
		Attempts:       *p.Attempts,
		AttemptTimeout: time.Duration(*p.AttemptTimeoutS) * time.Second,
		Backoff:        time.Duration(*p.BackoffS) * time.Second,
		MaxBackoff:     time.Duration(*p.MaxBackoffS) * time.Second,
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}
