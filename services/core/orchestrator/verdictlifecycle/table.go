package verdictlifecycle

import "github.com/Noemai-org/noema/services/core/orchestrator"

// Row is one verdict's place in the lifecycle: the state the investigation is in when the verdict arrives, the state it moves to, and whether the verdict
// is success. A verdict with two arrival points has two rows.
type Row struct {
	Verdict string
	From    orchestrator.State
	To      orchestrator.State
	Success bool
}

// rows is the table. Each row is an arrow of transitions.yaml (a test checks it); none adds a state.
var rows = []Row{
	{Verdict: "ACHIEVED", From: "AWAITING_VERIFICATION", To: "EXPLAINING", Success: true},         // all verdicts ACHIEVED
	{Verdict: "ACHIEVED", From: "AWAITING_EXTERNAL_OUTCOME", To: "COMPLETED", Success: true},      // the watch's verdict
	{Verdict: "PENDING_EXTERNAL", From: "AWAITING_VERIFICATION", To: "AWAITING_EXTERNAL_OUTCOME"}, // not an outcome yet
	{Verdict: "NOT_ACHIEVED", From: "AWAITING_VERIFICATION", To: "RECOVERING"},                    // any other verdict
	{Verdict: "PARTIALLY_ACHIEVED", From: "AWAITING_VERIFICATION", To: "RECOVERING"},
	{Verdict: "COMPENSATED", From: "AWAITING_VERIFICATION", To: "RECOVERING"},
	{Verdict: "UNKNOWN", From: "AWAITING_VERIFICATION", To: "RECOVERING"},
	{Verdict: "UNKNOWN", From: "AWAITING_EXTERNAL_OUTCOME", To: "RECOVERING"}, // the deadline is reached with no verdict
}

// Rows returns a copy of the table.
func Rows() []Row { return append([]Row(nil), rows...) }
