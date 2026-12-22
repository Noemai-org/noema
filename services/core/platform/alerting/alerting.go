// Package alerting ties the must-be-zero gates to metrics and to alert rules (OBS-04; REQ-OBS-001, REQ-OBS-002; SoT 38.3 and 49; PERD 44.1; DEBT-02 criterion 2's fixture).
//
// STUB for the red commit: the list of gates is data, every behaviour refuses.
package alerting

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var errStub = errors.New("alerting: not built")

// ErrNoSuchMetric is the evaluator's answer to a rule on a metric the registry does not have.
var ErrNoSuchMetric = errors.New("alerting: the metric does not exist")

// ErrExpression is the evaluator's answer to an expression outside its one grammar.
var ErrExpression = errors.New("alerting: the expression is outside the grammar")

// Sampler is what a rule is evaluated over.
type Sampler interface{ Samples() []metrics.Sample }

// Standard is the registry of the gates and the stages.
type Standard struct{ Reg *metrics.Registry }

// NewStandard registers every gate and every stage in a new registry.
func NewStandard() (*Standard, error) { return nil, errStub }

// Counter returns the counter of an unlabelled gate.
func (s *Standard) Counter(metric string) (*metrics.Counter, bool) { return nil, false }

// Vec returns the vector of a labelled gate.
func (s *Standard) Vec(metric string) (*metrics.CounterVec, bool) { return nil, false }

// AuditIncomplete implements completeness.Metrics.
func (s *Standard) AuditIncomplete() {}

// ChainBreak implements verify.Metrics.
func (s *Standard) ChainBreak(kind string) {}

// ObserveRecord counts the SECURITY_EVENTs of a tenant's chain that it has not counted before.
func (s *Standard) ObserveRecord(tenantID string, rows []chain.Row) (int, error) { return 0, errStub }

// RulesYAML is the alert rules file, generated from the list of gates.
func RulesYAML() string { return "" }

// Evaluate evaluates one rule expression over the samples.
func Evaluate(expr string, src Sampler) (bool, error) { return false, errStub }

// Stage is one timed stage.
type Stage struct{ Power, Metric, Budget string }

// Stages are the timed stages.
var Stages []Stage

// BucketsMS are the histogram bounds of every stage.
var BucketsMS []float64

// Histogram returns the histogram of a stage.
func (s *Standard) Histogram(metric string) (*metrics.Histogram, bool) { return nil, false }
