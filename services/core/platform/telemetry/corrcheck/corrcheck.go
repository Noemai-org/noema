// Package corrcheck checks the correlation chain of a case in the Record, of a log line and of a metric series (OBS-04; REQ-AUD-004, REQ-OBS-002; SoT 43.11, 49; AGENT-13; PERD 44.2).
//
// STUB for the red commit: every check reports nothing.
package corrcheck

import (
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Kind names a finding. The set is closed.
type Kind string

// The finding kinds.
const (
	CorrelationAbsent      Kind = "CORRELATION_ABSENT"
	CorrelationMalformed   Kind = "CORRELATION_MALFORMED"
	CorrelationOtherCase   Kind = "CORRELATION_OTHER_CASE"
	BodyCorrelationDiffers Kind = "BODY_CORRELATION_DIFFERS"
	EventIDAbsent          Kind = "EVENT_ID_ABSENT"
	LinkAbsent             Kind = "LINK_ABSENT"
	LinkDangling           Kind = "LINK_DANGLING"
	LinkConflict           Kind = "LINK_CONFLICT"
	PayloadUnreadable      Kind = "PAYLOAD_UNREADABLE"
	LogUnreadable          Kind = "LOG_UNREADABLE"
	LogCorrelationAbsent   Kind = "LOG_CORRELATION_ABSENT"
	LogCorrelationBad      Kind = "LOG_CORRELATION_MALFORMED"
	SeriesCarriesIdentity  Kind = "SERIES_CARRIES_IDENTITY"
)

// Finding is one failed check. Detail is fixed text and carries no payload content.
type Finding struct {
	Kind      Kind
	Seq       int64
	EventID   string
	EventType string
	Detail    string
}

// CheckCase checks the rows of one case (every row of the correlation).
func CheckCase(rows []chain.Row, correlationID string, completed bool) []Finding { return nil }

// CheckChain groups a tenant's rows by correlation and checks each case.
func CheckChain(rows []chain.Row) []Finding { return nil }

// CheckLogLine checks one JSON log line of the request path.
func CheckLogLine(line []byte) []Finding { return nil }

// CheckSamples checks that no series carries a correlation or identity in a label.
func CheckSamples(samples []metrics.Sample) []Finding { return nil }
