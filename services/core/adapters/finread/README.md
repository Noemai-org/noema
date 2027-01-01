# adapters/finread

Date: 2026-12-29 · Status: moved (PCK-07 B2; A1052)

SYNTHETIC. The read model the connectors of the Tushe-dependent services share: `Transactions`, `Ledger`, `Switch` and `Destination`, the `fin.*` payloads with their `Validate`, the typed `ReadError`, the bridge onto `platform/sourceread` and the neutral transition-log types (PERD 34.4 [REC]; REQ-ENV-001, REQ-NFR-006). It was `adapters/fin.go`, `readerror.go`, `sourceread_bridge.go` and `tushe_log.go` in the package `adapters`, in the core's port layer; A1052 moves the payments types into `adapters/<target>/`, behind the generic ports of package `ports`. The move changed no code: the package name is `finread`, and the importers say `finread.X` where they said `adapters.X`.

Its callers in the core's evidence layer (`evidence/portread`, `evidence/layer`, `evidence/candidates_api`) still import it until PCK-07 B3 moves them onto the sources the pack declares.

Run its tests: `cd services/core && go test ./adapters/finread/`.
