# TRU-14 · reject-needs-decision-id (28 Dec 2026)

Follow-up to the review on noema#1680 (carried by #1830, merged). `askUnresolved` requires a plain decision ID for a REJECT as it does for CLARIFY and ESCALATE; UNKNOWN stays without one.

Files: `services/core/orchestrator/unresolved.go`, `unresolved_test.go`, the status file
Tests: `go test ./orchestrator/... ./cmd/core` passes on PG17; the two new table rows failed before the fix (state REJECTED, no error)
Review items not answered by this PR stay with their owners on noema#1680.
