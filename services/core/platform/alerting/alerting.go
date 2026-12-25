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
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	cursor map[string]int64 // per tenant: the Record sequence number ObserveRecord has read to, with no gap
	seen   map[string]int64 // per tenant: the highest Record sequence number ObserveRecord was given. Above the cursor, a row between them is missing
	unread map[string]int   // per tenant: the SECURITY_EVENT bodies ObserveRecord could not read. The Record does not change, so it never falls
}

// NewStandard registers every gate and every stage in a new registry. A gate whose metric cannot be registered is an error: there is no partial registry.
func NewStandard() (*Standard, error) {
	if loadErr != nil {
		return nil, loadErr
	}
	s := &Standard{Reg: metrics.NewRegistry(), counters: map[string]*metrics.Counter{}, vecs: map[string]*metrics.CounterVec{}, hists: map[string]*metrics.Histogram{}, cursor: map[string]int64{}, seen: map[string]int64{}, unread: map[string]int{}}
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
// sequence number already read to for that tenant is not counted again. The cursor is in memory: a restart reads the chain again and counts what it finds (persisting it needs a table, which is
// a migration and is not built here). It reads as far as the rows have no gap: past one it counts nothing, keeps the cursor before it and returns an error, in every call until the missing row is
// given. The first rows of a tenant say where its reading starts, so a caller gives the chain from its first event. It returns the number counted, and an error, naming no content, if a SECURITY_EVENT body of this tenant could not be read, in this call
// or in an earlier one: that event stays uncounted, so the count is never again a full one. The readable events are counted regardless.
func (s *Standard) ObserveRecord(tenantID string, rows []chain.Row) (int, error) {
	if tenantID == "" {
		return 0, errors.New("alerting: ObserveRecord needs the tenant of the chain")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	last, counted := s.cursor[tenantID], 0
	fresh := make([]chain.Row, 0, len(rows))
	for _, r := range rows {
		if r.Seq > last {
			fresh = append(fresh, r)
		}
	}
	slices.SortFunc(fresh, func(a, b chain.Row) int { return cmp.Compare(a.Seq, b.Seq) })
	if len(fresh) > 0 {
		s.seen[tenantID] = max(s.seen[tenantID], fresh[len(fresh)-1].Seq)
		if last == 0 { // the first rows of the tenant say where its reading starts
			last = fresh[0].Seq - 1
		}
	}
	for _, r := range fresh {
		if r.Seq > last+1 { // a row is missing: what follows it is read when the gap is closed
			break
		}
		if r.Seq == last {
			continue
		}
		last = r.Seq
		if r.EventType != securityEvent {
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
	s.cursor[tenantID] = last
	var gap, unread error
	if last < s.seen[tenantID] {
		gap = fmt.Errorf("alerting: the rows after sequence %d have a gap", last)
	}
	if n := s.unread[tenantID]; n > 0 {
		unread = fmt.Errorf("alerting: %d SECURITY_EVENT bodies could not be read", n)
	}
	return counted, errors.Join(gap, unread)
}
