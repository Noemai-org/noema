# INP-01 · contradiction-flag-by-pack (28 Dec 2026)

Follow-up to the review on noema#1789 (carried by #1830, merged). `settledByChoice` appends the contradiction flag only when `contradictionFlagOf` finds it in that intent's own pack; an unreadable or unlisted pack settles none.

Files: `services/core/cmd/core/compose_contradiction.go`, `compose_contradiction_settled_test.go`, the status file
Tests: `go test ./cmd/core` passes (92 s, PG17); the new test failed before the fix (`[CONTRADICTS_PRIOR_TURN MANY_B]; want [MANY_B]`), seen locally only
Review items not answered by this PR stay with their owners on noema#1789.
