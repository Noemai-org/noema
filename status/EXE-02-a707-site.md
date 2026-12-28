# Session 2026-11-29 · EXE-02 · A707, A788 (C1, interim, relayed): the build site of the Dispatcher and the Revalidator

## Session summary
- What changed: `execution/bridge/site.go`: `Site` (the port: `Dispatcher()` and `Revalidator()`, naming only controller types) and `CaseSite{Case, Records}`, the production implementation over one client of mock-case. Both ports are built over the same client; no `Case` is `ErrNoClient`; no `Records` leaves evidence and complaint with no mapping, as before. README row added.
- Why: A707 ("a small port in `execution/bridge` that `cmd/core` implements over a client from the composition") and A788 (it is C1's). `cmd/core` may not import `adapters`, so it could not build the two ports itself and received them as separate seams.
- Risks: nothing consumes `Site` yet. The consumer is the Controller wiring (`executionSeams` taking a `Site`), which A788 gives to C1 in a separate PR and which touches `cmd/core/execution_side.go`, so it is not in this one.
- Tests added (REQ-EXE-003, REQ-EXE-006; INV-03): `site_test.go` (four). Regression cases: the red at `6dccbf04d`. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: `cmd/core` builds the Execution side from a `bridge.Site` (replacing the `Dispatcher` and `Revalidator` seams of `executionSeams`), and the composition root gives it `bridge.CaseSite{Case: <client>, Records: <client>}` built where `adapters` may be imported.
- Do not touch: `execution/bridge/dispatch.go`, `revalidate.go`.
