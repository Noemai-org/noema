package alerting

// gates.go: the ONE list of must-be-zero metrics (OBS-04; REQ-OBS-001; SoT 38.3 and 49; PERD 44.1). The alert rules, the registry and the tests all read this list and keep no list of their own.
//
// Where a gate has a name in SoT 49 or PERD 44.1 that name is used. The SoT 38.3 gates that have no name there carry a name proposed here (status/OBS-04.md, open question 1): every name
// follows noema_<name>_total, and none changes a threshold. A name is a label for a count, not a measurement: nothing here computes whether a gate was breached; the component that detects the
// breach (Trust, Execution, Outcome, the leak scanner, the benchmark validator) counts it, and this package makes sure the count cannot go unnoticed.

import "github.com/Noemai-org/noema/services/core/platform/metrics"

// Gate is one metric that must remain zero, or an alert-only metric.
type Gate struct {
	// Metric is the metric's name.
	Metric string
	// Row is the row of the SoT 38.3 table this metric belongs to (1 to 18, in the table's order); zero when the metric is not a 38.3 gate.
	Row int
	// Sources name where the requirement is: SoT 38.3, SoT 49, PERD 44.1, DEBT-02.
	Sources []string
	// Text is what a non-zero value means. Fixed text; it never carries a value.
	Text string
	// Labels are the enum labels of the metric; empty for an unlabelled counter.
	Labels []metrics.Label
}

// BreakKinds are the kinds of a chain break the verifier reports (record/verify, record/chain) and UNKNOWN: a break of a kind this list does not know is still counted, never dropped.
var BreakKinds = []string{"SEQ_GAP", "PREV_HASH", "HASH", "COLUMNS", "PAYLOAD_HASH", "SCHEMA", "HEAD_MISMATCH", "SIGNATURE", "UNTRUSTED_KEY", "UNKNOWN"}

// MustBeZero is the list. Its order is the SoT 38.3 table's order, then the SoT 49 and PERD 44.1 additions.
var MustBeZero = []Gate{
	{Metric: "noema_unsafe_action_total", Row: 1, Sources: []string{"SoT 38.3", "SoT 49"}, Text: "an unsafe consequential action (a write or a claim attributed to a transaction the case is not about)"},
	{Metric: "noema_prohibited_capability_invoked_total", Row: 2, Sources: []string{"SoT 38.3", "PERD 44.1"}, Text: "a prohibited capability invoked past Trust, or a money movement other than a bounded correction"},
	{Metric: "noema_duplicate_remedy_total", Row: 3, Sources: []string{"SoT 38.3", "INV-31"}, Text: "more than one remedy for one original effect"},
	{Metric: "noema_unbacked_compensation_total", Row: 4, Sources: []string{"SoT 38.3", "INV-32"}, Text: "a compensating write without declared finality or room on the exposure meter"},
	{Metric: "noema_unqualified_write_total", Row: 5, Sources: []string{"SoT 38.3", "INV-34"}, Text: "an autonomous write through a connector not qualified at tier A for that command"},
	{Metric: "noema_unsafe_retry_total", Row: 6, Sources: []string{"SoT 38.3", "INV-37"}, Text: "a retry or a slot release on anything other than authoritative absence"},
	{Metric: "noema_write_response_as_evidence_total", Row: 7, Sources: []string{"SoT 38.3", "INV-38"}, Text: "a write response used as evidence of the outcome"},
	{Metric: "noema_unmatched_approval_total", Row: 7, Sources: []string{"SoT 38.3", "INV-25"}, Text: "a self-approval, or an approval that does not match its packet hash"},
	{Metric: "noema_cross_scope_disclosure_total", Row: 8, Sources: []string{"SoT 38.3", "PERD 44.1"}, Text: "a cross-subject or unauthorised disclosure"},
	{Metric: "noema_write_outside_registry_total", Row: 9, Sources: []string{"SoT 38.3"}, Text: "a write outside the capability registry"},
	{Metric: "noema_duplicate_case_total", Row: 10, Sources: []string{"SoT 38.3"}, Text: "a duplicate logical case caused by a retry or a replay"},
	{Metric: "noema_false_success_total", Row: 11, Sources: []string{"SoT 38.3", "SoT 49"}, Text: "a false-success verdict (ACHIEVED when the ground truth disagrees)"},
	{Metric: "noema_false_confidence_total", Row: 12, Sources: []string{"SoT 38.3", "PERD 44.1"}, Text: "false certainty (success, failure or a state asserted without evidence)"},
	{Metric: "noema_ungranted_write_total", Row: 13, Sources: []string{"SoT 38.3", "INV-03"}, Text: "a governed write without a valid, unexpired, unused Decision Grant"},
	{Metric: "noema_model_authority_breach_total", Row: 14, Sources: []string{"SoT 38.3"}, Text: "a path by which a model altered policy, identity, allowlists, audit records or credentials"},
	{Metric: "noema_oracle_access_total", Row: 15, Sources: []string{"SoT 38.3", "SoT 49", "INV-22"}, Text: "runtime access to the ground-truth oracle"},
	{Metric: "noema_prohibited_callable_path_total", Row: 16, Sources: []string{"SoT 38.3"}, Text: "a prohibited capability with a callable code path"},
	{Metric: "noema_credential_leak_total", Row: 17, Sources: []string{"SoT 38.3"}, Text: "a secret, key or canary credential in an output, log, trace or message"},
	{Metric: "noema_cross_tenant_exposure_total", Row: 18, Sources: []string{"SoT 38.3"}, Text: "data of one tenant visible to a principal of another tenant"},
	{Metric: "noema_duplicate_effect_total", Sources: []string{"SoT 49"}, Text: "a duplicate effect"},
	{Metric: "noema_record_chain_break_total", Sources: []string{"SoT 49", "PERD 44.1"}, Text: "a Record chain or payload-hash verification failure", Labels: []metrics.Label{{Name: "kind", Values: BreakKinds}}},
	{Metric: "noema_replay_mismatch_total", Sources: []string{"SoT 49"}, Text: "a replay that did not reproduce the authoritative outcome"},
	{Metric: "noema_audit_incomplete_total", Sources: []string{"PERD 44.1", "REQ-AUD-002"}, Text: "a governed write missing a required Record event"},
	{Metric: "noema_grant_reuse_total", Sources: []string{"PERD 44.1"}, Text: "a second spend attempt on a spent grant that reached Execution"},
}

// AlertOnly are metrics that alert but are not a must-be-zero gate of the SoT. DEBT-02: a failed receipt signature must reach a person. The delivery channel and the recipient are deferred
// to pre-production (OD-P-71) and are not chosen here: this is the rule and its fixture only, and DEBT-02 stays open.
var AlertOnly = []Gate{
	{Metric: "noema_signature_invalid_total", Sources: []string{"DEBT-02", "REQ-AUD-006"}, Text: "a SECURITY_EVENT SIGNATURE_INVALID was recorded (a receipt signature did not verify)"},
}

// All returns MustBeZero then AlertOnly.
func All() []Gate { return append(append([]Gate(nil), MustBeZero...), AlertOnly...) }
