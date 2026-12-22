# CON-13 · P8 · connector SDK, conformance suite and connector guide (IO slice owner)

State: In progress (draft PR). Owner of this file: the slice agent for CON-13 under the Integration Owner (IO). SYNTHETIC targets only.

# Session 2026-12-22 · CON-13

## Audit (AGENTS §3a): what `main` already gives, what is missing

Base: `origin/main` at `f6047568` (merge of #1560). `tasks.csv` row: `CON-13` (owner IO; REQ-CAP-007, REQ-OPS-006, REQ-EXE-010; inputs CON-11, EXE-15). Done when: "The conformance suite runs against the Fineract connector; the guide is read by someone who did not write it".

| Part of the brief | What `main` already satisfies | What is missing (built here) |
|---|---|---|
| The contract a connector implements | `contracts/schemas/action-connector.v1.json` (four operations, eight messages; CON-11), generated Go types `services/core/internal/contracts/action_connector_v1_gen.go` | nothing |
| The qualification record and its tier rule | `contracts/schemas/connector-qualification-record.v1.json`; tier rule A884 in `benchmark/connector_kit/kit.py:tier_of` (Python) and in `services/core/execution/connector/record.go:FromRecord` and `check.go:Check` (Go, reading a finished record) | a Go function that derives the tier **from measured guarantees** (the Go suite needs one; no Go code derives a tier from probes) |
| Measured probes (atomic, dedup, retention, payload binding, lag, per-original, fenced writers, independent verification, absence horizon, finality) | `benchmark/connector_kit/kit.py` (Python `qualify`), run against Go connectors through the `qualshim` build tag (`adapters/fineract/qualshim_test.go`, `adapters/gwsyn/qualshim_test.go`) and the live targets (`live.py`, `native_live.py`) | the same probes callable from `go test` by a connector author (Go port, parity-checked against `kit.py` by a shared tier vector file; **probe logic now exists twice, see Debt**) |
| Safety families the kit does not cover (auth failure, wrong target identity, timeout after commit, response lost, 200-with-error-body, drift, rate limit, circuit open, credential revocation, versioned-contract mismatch) | none (`grep` of `benchmark/connector_kit`, `adapters/*`: no test names these) | the families in `execution/connector/conformance` |
| A signed tier gate at runtime | `execution/connector/{tier,record,check,signed}.go`, `qualsig`, `qualstore`, `execution/controller/tiergate.go` (EXE-15, merged in #1166) | nothing (this slice reuses `connector.Gate`/`FromRecord`/`Check`) |
| Transport classes of an apply | `execution/bridge/connector_dispatch.go:fromApply` maps the five apply results to controller transport classes | an author-facing classifier and builders (`sdk`) |
| Rate limits and circuit breakers | `execution/breaker` (`ParamsOf`, `New`, `Allow`/`Done`, `RateLimiter`; REQ-CAP-003); wired to the controller only in open #1548; per-process state | a connector-side guard over the existing breaker (`sdk.Guard`); the per-process limit is documented |
| Failure injection | target faults of `synthetic/mock_ledger` (FaultPlan kinds `commit_then_drop`, `lying_ack`, `apply_partial`, `crash_midway`, `outside_writer`, `verification_flaps`, `target_db_unavailable`; A960); controls (`subjects`, `hold`, `release`, `clock`); the benchmark's hostility proxy (`benchmark/hostility_proxy`, effects `TIMEOUT_AFTER_COMMIT`, `DROP_RESPONSE`, `HTTP_429`, `SERVICE_UNAVAILABLE`, `SCHEMA_DRIFT`, `STALE_READ`; it reads its routes only from `/etc/hostility-proxy/config` and is an `internal` package of another module, so a `go test` cannot start it) | a wire proxy for `go test` with the same effect names (`conformance/wire`), and harnesses over the real targets |
| Connectors to run it against | `adapters/fineract` (coded adapter, 4 commands), `adapters/native` + `adapters/gwsyn` (contract-native targets over `mock_ledger`), Python `reference.ReferenceTarget` (in-memory, per-defect switches) | harnesses for them |
| Connector guide | nothing under `docs/connectors/` (`docs/` has `architecture.md`, `audits`, `decision-record-signing.md`, …) | `docs/connectors/guide.md` |

## Overlap check (AGENTS §3b)

Open PRs read with `gh api repos/noemai-org/noema/pulls?state=open` (68 PRs at the time) and their file lists. Paths of this slice: `services/core/execution/connector/sdk/**`, `services/core/execution/connector/conformance/**`, `docs/connectors/**`, `status/CON-13.md` (all new). Paths read, not edited: `benchmark/connector_kit/**`, `adapters/{fineract,native,gwsyn}`, `execution/breaker`.

| Open PR | Paths | Effect on this slice |
|---|---|---|
| #1548 CAP-01 (circuit from descriptor data) | `execution/breaker/*` (adds `change.go`, `set.go`, `v3.go`; `New`, `Allow`, `Done`, `ParamsOf` keep their signatures) | none; `sdk.Guard` uses only the four signatures that are the same on both |
| #1504 EVD-07 gwsyn source reader | `adapters/gwsyn/{gwsyn,source}.go` | none; the suite calls `gwsyn.New` (unchanged in that PR) |
| #1166 EXE-15 | merged | built on |
| the BEN-39 stack (#1575 to #1611) | `contracts`, `trust`, `record`, `edge` | no shared path |

No open PR touches `benchmark/connector_kit`, `adapters/fineract`, `adapters/native`, `execution/connector` or `docs/connectors`. Branch is cut from `origin/main`; nothing to stack on.

## Index rows to add
(filled in at the end)
