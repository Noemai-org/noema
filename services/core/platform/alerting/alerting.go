// Package alerting ties the must-be-zero gates to metrics and to alert rules (OBS-04; REQ-OBS-001, REQ-OBS-002; SoT 38.3 and 49; PERD 44.1; DEBT-02 criterion 2's fixture). Standard library
// only.
//
// One list (gates.go) is the single source: Standard registers a counter for each entry, RulesYAML writes one alert rule for each, and the tests prove, for each, that the metric exists, the rule
// exists and the rule fires on a fixture that makes the metric non-zero. The package computes no breach: the component that detects one counts it (the hooks below are the two that exist in
// the code today: record/completeness and record/verify), and a metric is diagnostic, never proof of an outcome (AGENT-21). It delivers nothing to anyone: no receiver, channel or recipient is
// chosen (DEBT-02, OD-P-71).
//
// May import: platform/metrics, record/chain, record/completeness, record/verify (their metrics hooks and row type). Must never: be imported by trust, execution or outcome.
package alerting

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	metricChainBreak = "noema_record_chain_break_total"
	metricAudit      = "noema_audit_incomplete_total"
	metricSignature  = "noema_signature_invalid_total"
	kindUnknown      = "UNKNOWN"
	securityEvent    = "SECURITY_EVENT"
	kindSignature    = "SIGNATURE_INVALID"
)

// Standard is the registry of the gates and the timed stages, and the hooks that feed it. It is safe for concurrent use.
type Standard struct {
	// Reg is the registry; a composition mounts Reg.Handler().
	Reg *metrics.Registry

	counters map[string]*metrics.Counter
	vecs     map[string]*metrics.CounterVec
	hists    map[string]*metrics.Histogram

	mu     sync.Mutex
	cursor map[string]int64 // per tenant: the highest Record sequence number ObserveRecord has read
	unread map[string]int   // per tenant: the SECURITY_EVENT bodies ObserveRecord could not read. The Record does not change, so it never falls
}

// NewStandard registers every gate and every stage in a new registry. A gate whose metric cannot be registered is an error: there is no partial registry.
func NewStandard() (*Standard, error) {
	if loadErr != nil {
		return nil, loadErr
	}
	s := &Standard{Reg: metrics.NewRegistry(), counters: map[string]*metrics.Counter{}, vecs: map[string]*metrics.CounterVec{}, hists: map[string]*metrics.Histogram{}, cursor: map[string]int64{}, unread: map[string]int{}}
	for _, g := range All() {
		if len(g.Labels) == 0 {
			c, err := s.Reg.NewCounter(g.Metric, "must be zero: "+g.Text)
			if err != nil {
				return nil, fmt.Errorf("alerting: %s: %w", g.Metric, err)
			}
			s.counters[g.Metric] = c
			continue
		}
		v, err := s.Reg.NewCounterVec(g.Metric, "must be zero: "+g.Text, g.Labels...)
		if err != nil {
			return nil, fmt.Errorf("alerting: %s: %w", g.Metric, err)
		}
		s.vecs[g.Metric] = v
	}
	for _, st := range Stages {
		h, err := s.Reg.NewHistogram(st.Metric, "latency of the "+st.Power+" stage in milliseconds; "+st.Budget, BucketsMS)
		if err != nil {
			return nil, fmt.Errorf("alerting: %s: %w", st.Metric, err)
		}
		s.hists[st.Metric] = h
	}
	return s, nil
}

// Counter returns the counter of an unlabelled gate.
func (s *Standard) Counter(metric string) (*metrics.Counter, bool) {
	c, ok := s.counters[metric]
	return c, ok
}

// Vec returns the counter vector of a labelled gate.
func (s *Standard) Vec(metric string) (*metrics.CounterVec, bool) {
	v, ok := s.vecs[metric]
	return v, ok
}

// Histogram returns the histogram of a stage.
func (s *Standard) Histogram(metric string) (*metrics.Histogram, bool) {
	h, ok := s.hists[metric]
	return h, ok
}

// AuditIncomplete implements record/completeness.Metrics: noema_audit_incomplete_total, once for each incomplete correlation (REQ-AUD-002).
func (s *Standard) AuditIncomplete() { s.counters[metricAudit].Inc() }

// ChainBreak implements record/verify.Metrics: noema_record_chain_break_total{kind} (REQ-AUD-005). A kind outside the enum is counted as UNKNOWN: a must-be-zero count is never dropped.
func (s *Standard) ChainBreak(kind string) {
	v := s.vecs[metricChainBreak]
	c, err := v.With(kind)
	if err != nil {
		c, err = v.With(kindUnknown)
		if err != nil {
			return // unreachable: UNKNOWN is in the enum, and a test pins that
		}
	}
	c.Inc()
}

// ObserveRecord counts, in noema_signature_invalid_total, the SECURITY_EVENT SIGNATURE_INVALID events of one tenant's chain that it has not counted before (DEBT-02 criterion 2's fixture path:
// forged receipt signature, SECURITY_EVENT, metric, rule). The count is derived from the Record, which stays the evidence. rows are one tenant's chain rows in any order; a row at or below the
// highest sequence number already read for that tenant is not counted again. The cursor is in memory: a restart reads the chain again and counts what it finds (persisting it needs a table, which is
// a migration and is not built here). It returns the number counted, and an error, naming no content, if a SECURITY_EVENT body of this tenant could not be read, in this call
// or in an earlier one: that event stays uncounted, so the count is never again a full one. The readable events are counted regardless.
func (s *Standard) ObserveRecord(tenantID string, rows []chain.Row) (int, error) {
	if tenantID == "" {
		return 0, errors.New("alerting: ObserveRecord needs the tenant of the chain")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	last := s.cursor[tenantID]
	high, counted := last, 0
	for _, r := range rows {
		if r.Seq > high {
			high = r.Seq
		}
		if r.Seq <= last || r.EventType != securityEvent {
			continue
		}
		var b struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
			s.unread[tenantID]++
			continue
		}
		if b.Kind == kindSignature {
			s.counters[metricSignature].Inc()
			counted++
		}
	}
	s.cursor[tenantID] = high
	if n := s.unread[tenantID]; n > 0 {
		return counted, fmt.Errorf("alerting: %d SECURITY_EVENT bodies could not be read", n)
	}
	return counted, nil
}
