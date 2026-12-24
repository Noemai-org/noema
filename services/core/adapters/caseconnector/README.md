# adapters/caseconnector

SYNTHETIC (EXE-16, A1860; 24 Dec 2026). The Action Connector of a case system: the four operations of `action-connector.v1` over the ports `adapters.Case` and `adapters.CaseRecords`. The case system's commands, parameters and statuses are here; Execution holds none of them (REQ-EXE-011).

- `connector.go`: the commands, `Describe`, `ReadState` and who a case belongs to. `apply.go`: the one write and its answer in the contract's words. `find.go`: `FindEffect`, which never proves an absence.
- A connector is made for one planned write: `System{Case, Records, Clock, Description}.For(principal, command, params, timeout)`. It is used by `bridge.ConnectorDispatcher` and `bridge.ConnectorRevalidator` through their `Scope`.
- `Unread()` lists the declared reads that nobody makes. It is a list of gaps, not of permissions.
- `parity_test.go` and `property_test.go` compare the old per-capability path with the generic one on one HTTP target. Each listed difference is marked `LISTED DIFFERENCE`.

Not wired: nothing in `cmd/core` composes it. Tests, from `services/core/`: `go test ./adapters/caseconnector`.
