package controller

import "sync/atomic"

// MetricAgentKeyListSpendRefusals is the count of spends refused because the tenant's agent key list was INVALID (or held back, or not wired) at the last read before the commit
// (BEN-39 P4; A1734, last item: such a refusal is not recorded in the Record, A1510, and a metric counts it). PERD 44.1 naming: noema_<name>_total, no label.
const MetricAgentKeyListSpendRefusals = "noema_agent_key_list_spend_refusals_total"

// Metrics are the Controller's in-process counters. The core has no metric registry or exporter yet (platform/telemetry; A722: a counter stays in-process and the exporter comes later), so these
// are the values a registry reads when one exists; until then a count of zero is not evidence that no spend was refused. The zero value is ready to use; a Metrics is shared through its pointer and never copied.
type Metrics struct {
	agentKeyListSpendRefusals atomic.Uint64
	lateSendsRefused          atomic.Uint64
}

// MetricLateSendsRefused is the count of committed attempts whose deadline had passed when E9 was about to send, so nothing was sent (A2080; design v4.3 §11.2). Each one
// has a receipt that says nothing is known, which Outcome settles by key; the counter shows how often a process woke late. PERD 44.1 naming: noema_<name>_total, no label.
const MetricLateSendsRefused = "noema_late_sends_refused_total"

// AgentKeyListSpendRefusals is the count of noema_agent_key_list_spend_refusals_total so far.
func (m *Metrics) AgentKeyListSpendRefusals() uint64 { return m.agentKeyListSpendRefusals.Load() }

// countAgentKeyListSpendRefusal counts one refusal. A nil Metrics counts nothing.
func (m *Metrics) countAgentKeyListSpendRefusal() {
	if m != nil {
		m.agentKeyListSpendRefusals.Add(1)
	}
}

// LateSendsRefused is the count of noema_late_sends_refused_total so far.
func (m *Metrics) LateSendsRefused() uint64 { return m.lateSendsRefused.Load() }

// countLateSendRefused counts one send not made. A nil Metrics counts nothing.
func (m *Metrics) countLateSendRefused() {
	if m != nil {
		m.lateSendsRefused.Add(1)
	}
}
