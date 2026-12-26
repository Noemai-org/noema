package alerting

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
)

// eval.go: the evaluator of the rules this package writes. It is NOT PromQL: it takes `sum(<metric>) > 0`, alone or as a gate's rule holds it (gateExpr), and `absent(<metric>)`, and nothing else, so that a test can show a rule firing without a
// Prometheus. A real Prometheus evaluating rules/noema-must-be-zero.rules.yml is a composition step that is not built here.

// ErrNoSuchMetric is the answer to a rule on a metric the registry does not have. An absent metric is not a zero: a rule on one is a defect, never a quiet rule.
var ErrNoSuchMetric = errors.New("alerting: the metric does not exist")

// ErrExpression is the answer to an expression outside the one grammar.
var ErrExpression = errors.New("alerting: the expression is outside the grammar")

var exprShape = regexp.MustCompile(`^sum\((noema_[a-z][a-z0-9_]*)\) > 0( or .+)?$`)

var absentShape = regexp.MustCompile(`^absent\((noema_[a-z][a-z0-9_]*)\)$`)

// Sampler is what a rule is evaluated over: the series, and whether a family of a name exists at all. *metrics.Registry is one.
type Sampler interface {
	Samples() []metrics.Sample
	Has(name string) bool
}

// Evaluate reports whether the rule's expression holds: the sum of every series of the metric is above zero or, in a rule that holds, src has the rule's own
// alert firing. A metric that is registered and has no series yet (a labelled counter nobody has
// counted) is quiet. A metric that is not registered is ErrNoSuchMetric.
// absent(<metric>) holds when the metric has no series at all: a gate that is NO SOURCE has none, and neither has a registry that nobody serves.
func Evaluate(expr string, src Sampler) (bool, error) {
	if m := absentShape.FindStringSubmatch(expr); m != nil {
		return absent(m[1], src), nil
	}
	m := exprShape.FindStringSubmatch(expr)
	if m == nil || (m[2] != "" && expr != gateExpr(m[1])) {
		return false, ErrExpression
	}
	if !src.Has(m[1]) {
		return false, fmt.Errorf("%w: %s", ErrNoSuchMetric, m[1])
	}
	var sum float64
	for _, s := range src.Samples() {
		if s.Name == m[1] {
			sum += s.Value
		}
		if m[2] != "" && s.Name == "ALERTS" && s.Labels["alertname"] == alertName(m[1]) && s.Labels["alertstate"] == "firing" {
			return true, nil
		}
	}
	return sum > 0, nil
}

func absent(metric string, src Sampler) bool {
	for _, s := range src.Samples() {
		if s.Name == metric {
			return false
		}
	}
	return true
}
