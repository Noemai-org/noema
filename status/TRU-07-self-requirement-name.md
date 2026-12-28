# TRU-07 · self-requirement-name (28 Dec 2026)

Follow-up to the review on noema#1610 (carried by #1830, merged). `confirm.RequirementSelf` is exported and compared with the contract's SELF; `cmd/core`, `trustpg2` and the trust adapter use it. No behaviour change. `modegate/trustgate.go:70` still has the literal (it does not import trust/confirm; left as is).

Files: `services/core/trust/confirm/*.go`, `cmd/core/confirmations_route.go`, `orchestrator/portadapters/trustpg2/requests.go`, `orchestrator/portadapters/trust/confirmations.go`, the test, the status file
Tests: `go test ./trust/... ./orchestrator/portadapters/... ./cmd/core` passes on PG17; the new test did not compile before the change
Review items not answered by this PR stay with their owners on noema#1610.

Follow-up, 28 Dec 2026 (Founder's order): `orchestrator/portadapters/modegate/trustgate.go` now uses `confirm.RequirementSelf` too; no `"SELF"` literal is left outside the contract's generated code and the constant. Attack pass: `go vet` and `go test ./orchestrator/portadapters/modegate` pass on PG17; a hand change of the constant to another value fails `TestTheSelfRequirementHasOneNameAndItIsTheContractsValue`; the import adds no cycle.
