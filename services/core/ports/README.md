# ports

Date: 2026-12-29 · Status: built (PCK-07, B2; A1052)

The three generic ports of the core: `SourceReader` (platform/sourceread's reader, A1083), `ActionConnector` (one apply of action-connector.v1) and `TargetRecordReader` (the read half: `ReadState`, `FindEffect`). They name no industry, country, pack or connector. A connector under `adapters/<target>/` implements them; Execution and Evidence depend on this package.

Implements REQ-CAP-002, REQ-CAP-007, REQ-NFR-006; INV-14. `execution/bridge.Applier` is an alias of `ActionConnector`; `connectorsdk.Connector` satisfies both interfaces (pinned in `ports_test.go`).

Run its tests: `cd services/core && go test ./ports/`.
