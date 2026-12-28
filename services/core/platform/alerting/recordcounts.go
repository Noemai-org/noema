package alerting

// recordcounts.go (stub for the red commit): OBS-01 slice 1.

import (
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The slice-1 metric names (SoT 49).
const (
	MetricTrustOutcome            = "noema_trust_outcome_total"
	MetricGrantVoided             = "noema_grant_voided_total"
	MetricEscalation              = "noema_escalation_total"
	MetricClarification           = "noema_clarification_total"
	MetricUnknownState            = "noema_unknown_state_total"
	MetricPostconditionUnverified = "noema_postcondition_unverified_total"
	MetricContradictionFreeze     = "noema_contradiction_freeze_total"
	MetricInjectionDetected       = "noema_injection_detected_total"
	MetricInputDeduplicated       = "noema_case_deduplicated_total"
	MetricCallbackFailures        = "noema_callback_delivery_failures_total"
)

// RecordCounts is the slice-1 Record-derived metrics.
type RecordCounts struct{}

// NewRecordCounts registers nothing yet.
func NewRecordCounts(_ *metrics.Registry) (*RecordCounts, error) { return &RecordCounts{}, nil }

// SetLive does nothing yet.
func (*RecordCounts) SetLive(bool) error { return nil }

// Observe counts nothing yet.
func (*RecordCounts) Observe(string, []chain.Row) (int, error) { return 0, nil }
