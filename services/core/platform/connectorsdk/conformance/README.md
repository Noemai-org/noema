# platform/connectorsdk/conformance

Date: 2026-12-22 · Task CON-13 · Status: built · SYNTHETIC targets only

**What it does.** The suite every connector passes before any write is enabled. `Run(ctx, harness, config)` drives the connector through a `Harness` (a real target, a wire proxy, the target's own controls and truth view) and returns a `Report`: every check with its result, `Conformant`, the missing guarantees, the tier from `TierOf` (A884; `testdata/tier_vectors.json` is read by the Python kit too) and the unsigned `connector-qualification-record.v1` body. A safety check that fails or was not run is not conformant and the tier is C. It holds no key and signs nothing. 17 families: see the guide, section 2. Wire faults come from `wire` (a Go proxy with the hostility proxy's effect names); the target's own faults come from the target.

**Not here.** The harnesses and the runs against the repository's connectors are `services/core/adapters/conformance_e2e` (test files only: it imports the connectors, so it cannot live here). Nothing in the core imports this package (a test there checks it).

**REQs and IDs.** REQ-CAP-007, REQ-OPS-006, REQ-EXE-010, REQ-TST-012; INV-03, INV-07, INV-34, INV-37, INV-38; A884, A1016, A1031, A1042.

**Run its tests.** `cd services/core && go test ./platform/connectorsdk/conformance/...` (unit); `go test ./adapters/conformance_e2e` (the runs: Go, PostgreSQL server binaries).
