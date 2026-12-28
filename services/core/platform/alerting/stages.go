package alerting

// stages.go: the timed stages (OBS-04 item 1; SoT 48; PERD 44.1). A stage is a histogram of milliseconds. The SoT 48 numbers stay targets: nothing here compares a latency to a budget or
// gates on one (P99 "is not yet a gate"). BucketsMS contain every number of the SoT 48 table, so a benchmark run reads "within budget" from the buckets.

// Stage is one timed stage: the power it belongs to, its metric and the SoT 48 row it is measured against, as text.
type Stage struct {
	Power  string
	Metric string
	// Budget names the SoT 48 row; it is documentation and is never compared in code.
	Budget string
}

// Stages are the six timed stages. The metric names of SoT 49 are used where SoT 49 has one; the other two are proposed (status/OBS-04.md, open question 2).
var Stages = []Stage{
	{Power: "Understanding", Metric: "noema_intent_compile_ms", Budget: "SoT 48: intent compilation (text)"},
	{Power: "Understanding model call", Metric: "noema_understanding_model_call_ms", Budget: "times the whole model-service call and includes the model's own time, which the core cannot separate, so it is NOT the SoT 48 budget (the model-service call row excludes model time) and is never compared to it"},
	{Power: "Trust", Metric: "noema_trust_decision_ms", Budget: "SoT 48: trust decision (excluding reads)"},
	{Power: "Execution", Metric: "noema_execution_ms", Budget: "SoT 48: safe write and receipt"},
	{Power: "Outcome", Metric: "noema_outcome_verify_ms", Budget: "SoT 48: outcome verification (settle window plus the budget)"},
	{Power: "Record", Metric: "noema_record_append_ms", Budget: "SoT 48 has no row for the Record append; it is part of the safe write"},
}

// BucketsMS are the upper bounds of every stage histogram, in milliseconds. They are measurement boundaries, not thresholds: each P50 and P95 of the SoT 48 table is one of them.
var BucketsMS = []float64{1, 2, 5, 10, 15, 20, 50, 80, 150, 200, 250, 300, 400, 600, 700, 800, 1000, 2500, 5000}
