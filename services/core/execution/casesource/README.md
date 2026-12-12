# execution/casesource

Builds the Execution side's case Site (a `bridge.Site`: the Dispatcher and the Revalidator over one client of the target case system) from two required settings, `NOEMA_CASE_URL` and `NOEMA_CASE_EXECUTION_TOKEN_FILE`. It exists because `cmd/core` never imports adapters (A949).

- Implements: REQ-EXE-003, REQ-EXE-006, REQ-STM-001 (A707, A1037). INV-03, INV-14, AGENT-13, AGENT-16.
- No settings: no Site, no gap names, no error. One setting: the name of the other. An unusable setting: an error that names the settings and quotes no URL, path or token. Nothing is dialled by `Build`.
- Tests: `cd services/core && go test ./execution/casesource`.
