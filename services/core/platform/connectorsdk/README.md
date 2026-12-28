# platform/connectorsdk

Date: 2026-12-22 · Task CON-13 · Status: built · SYNTHETIC targets only

**What it does.** The connector author's kit: strict readers and builders for the answers of `action-connector.v1` (`outcome.go`), what a wire answer lets a connector say (`wire.go`, `replay.go`), the safe order of one governed write over a `Target` you write (`engine.go`), a guard with a circuit and a rate limit as ports (`guard.go`), and a connector made of functions (`funcs.go`). Standard library, `internal/contracts` and `platform/clock` only. It retries nothing, signs nothing, picks no tier and injects no failure.

**REQs and IDs.** REQ-CAP-007, REQ-EXE-010, REQ-CAP-003, REQ-OPS-006; INV-03, INV-07, INV-33, INV-34, INV-37, INV-38; AGENT-07, AGENT-08, AGENT-21.

**Run its tests.** `cd services/core && go test -race ./platform/connectorsdk/...`

**Read first.** [`docs/connectors/guide.md`](../../../../docs/connectors/guide.md). **Per process:** the engine's bound flag and the guard's circuit and counts are in memory and are lost at a restart.

**Children.** [`conformance`](conformance/README.md): the conformance suite, with the wire fault proxy in `conformance/wire`.
