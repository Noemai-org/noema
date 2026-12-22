// Package verdictlifecycle holds the one mapping table from an Outcome Verdict to the investigation lifecycle (REC-14, N10, OD-P-157; PERD REQ-AUD-001).
// It adds no state and no state machine: every state it names is a state of orchestrator/transitions.yaml and every verdict is one of enums.v1 `Verdict`.
// Only ACHIEVED is success (INV-04); UNKNOWN leads to recovery and never to an answer (INV-07).
package verdictlifecycle
