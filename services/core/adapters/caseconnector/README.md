# adapters/caseconnector

SYNTHETIC (EXE-16, A1860; 24 Dec 2026). The Action Connector of a case system: the four operations of `action-connector.v1` over the ports `adapters.Case` and `adapters.CaseRecords`. The case system's commands, parameters and statuses are here; Execution holds none of them (REQ-EXE-011).

- `connector.go`: the commands, `Describe`, `ReadState` and who a case belongs to. `apply.go`: the one write and its answer in the contract's words. `find.go`: `FindEffect`, which never proves an absence.
- A connector is made for one planned write: `System{Case, Records, Clock, Description}.For(principal, command, params, timeout)`. It is used by `bridge.ConnectorDispatcher` and `bridge.ConnectorRevalidator` through their `Scope`.
- `Finished` is the statuses that mean a case is over, by the pack that declares the capability (`packdoc.FinishedOf`). Every other status, an unknown one and an empty one too, counts as open (A2036).
- A list proves an absence or an "exactly one" only when it says it is complete and names no next page (`whole`).
- `Unread()` lists the declared reads that nobody makes. It is a list of gaps, not of permissions.
- `parity_test.go` and `property_test.go` compare the old per-capability path with the generic one on one HTTP target. The `oldpath_*_test.go` files are that old path, frozen from release A, so the proof stays when the bridge retires it; they are never edited. Each listed difference is marked `LISTED DIFFERENCE`.

Who composes it: `execution/casesource`, from the bindings of the served packs (noema#1785, release C). Until that is merged only the tests use it. Tests, from `services/core/`: `go test ./adapters/caseconnector`.
