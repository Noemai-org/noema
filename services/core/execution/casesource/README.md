# execution/casesource

Builds the Execution side's case Site (a `bridge.Site`: the Dispatcher and the Revalidator over one client of the target case system) from two required settings, `NOEMA_CASE_URL` and `NOEMA_CASE_EXECUTION_TOKEN_FILE`. It exists because `cmd/core` never imports adapters (A949).

- Implements: REQ-EXE-003, REQ-EXE-006, REQ-EXE-011, REQ-STM-001 (A707, A1037, A1893). INV-03, INV-14, INV-19, AGENT-13, AGENT-16.
- The Site is generic: `bridge.ConnectorDispatcher` and `bridge.ConnectorRevalidator` over `adapters/caseconnector`, with the bindings and the finished statuses of the served packs (`Served`, given by `cmd/core`; EXE-16, 24 Dec 2026). A capability no served pack binds has no path. `Over` builds the same Site over a client the caller holds (tests).
- `cmd/core` also needs `NOEMA_EVIDENCE_SOURCE_CASE` beside the two settings: a binding and a status word belong to a system, so without its name the seams stay empty and the setting is a named gap.
- No settings: no Site, no gap names, no error. One setting: the name of the other. An unusable setting: an error that names the settings and quotes no URL, path or token. Nothing is dialled by `Build`.
- Tests: `cd services/core && go test ./execution/casesource`.
