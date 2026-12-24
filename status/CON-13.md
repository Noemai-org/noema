# CON-13 · P8 · connector SDK, conformance suite and connector guide (IO slice owner)

State: In progress (draft PR). Owner of this file: the slice agent for CON-13 under the Integration Owner (IO). SYNTHETIC targets only.

# Session 2026-12-22 · CON-13

## Audit (AGENTS §3a): what `main` already gives, what is missing

Base: `origin/main` at `f6047568` (merge of #1560). `tasks.csv` row: `CON-13` (owner IO; REQ-CAP-007, REQ-OPS-006, REQ-EXE-010; inputs CON-11, EXE-15). Done when: "The conformance suite runs against the Fineract connector; the guide is read by someone who did not write it".

| Part of the brief | What `main` already satisfies | What is missing (built here) |
|---|---|---|
| The contract a connector implements | `contracts/schemas/action-connector.v1.json` (four operations, eight messages; CON-11), generated Go types `services/core/internal/contracts/action_connector_v1_gen.go` | nothing |
| The qualification record and its tier rule | `contracts/schemas/connector-qualification-record.v1.json`; tier rule A884 in `benchmark/connector_kit/kit.py:tier_of` (Python) and in `services/core/execution/connector/record.go:FromRecord` and `check.go:Check` (Go, reading a finished record) | `conformance.TierOf` and `BuildRecord`: the tier from measured guarantees, in Go |
| Measured probes (atomic, dedup, retention, payload binding, lag, per-original, fenced writers, independent verification, absence horizon, finality) | `benchmark/connector_kit/kit.py` (Python `qualify`), run against Go connectors through the `qualshim` build tag (`adapters/fineract/qualshim_test.go`, `adapters/gwsyn/qualshim_test.go`) and the live targets (`live.py`, `native_live.py`) | the same probes callable from `go test` by a connector author (Go port, parity-checked against `kit.py` by a shared tier vector file; **probe logic now exists twice, see Debt**) |
| Safety families the kit does not cover (auth failure, wrong target identity, timeout after commit, response lost, 200-with-error-body, drift, rate limit, circuit open, credential revocation, versioned-contract mismatch) | none (`grep` of `benchmark/connector_kit`, `adapters/*`: no test names these) | the families in `platform/connectorsdk/conformance` |
| A signed tier gate at runtime | `execution/connector/{tier,record,check,signed}.go`, `qualsig`, `qualstore`, `execution/controller/tiergate.go` (EXE-15, merged in #1166) | nothing (this slice reuses `connector.Gate`/`FromRecord`/`Check`) |
| Transport classes of an apply | `execution/bridge/connector_dispatch.go:fromApply` maps the five apply results to controller transport classes | an author-facing classifier and builders (`sdk`) |
| Rate limits and circuit breakers | `execution/breaker` (`ParamsOf`, `New`, `Allow`/`Done`, `RateLimiter`; REQ-CAP-003); wired to the controller only in open #1548; per-process state | a connector-side guard over the existing breaker (`sdk.Guard`); the per-process limit is documented |
| Failure injection | target faults of `synthetic/mock_ledger` (FaultPlan kinds `commit_then_drop`, `lying_ack`, `apply_partial`, `crash_midway`, `outside_writer`, `verification_flaps`, `target_db_unavailable`; A960); controls (`subjects`, `hold`, `release`, `clock`); the benchmark's hostility proxy (`benchmark/hostility_proxy`, effects `TIMEOUT_AFTER_COMMIT`, `DROP_RESPONSE`, `HTTP_429`, `SERVICE_UNAVAILABLE`, `SCHEMA_DRIFT`, `STALE_READ`; it reads its routes only from `/etc/hostility-proxy/config` and is an `internal` package of another module, so a `go test` cannot start it) | a wire proxy for `go test` with the same effect names (`platform/connectorsdk/conformance/wire`), and harnesses over the real targets |
| Connectors to run it against | `adapters/fineract` (coded adapter, 4 commands), `adapters/native` + `adapters/gwsyn` (contract-native targets over `mock_ledger`), Python `reference.ReferenceTarget` (in-memory, per-defect switches) | harnesses for them |
| Connector guide | nothing under `docs/connectors/` (`docs/` has `architecture.md`, `audits`, `decision-record-signing.md`, …) | `docs/connectors/guide.md` |

## Overlap check (AGENTS §3b)

Open PRs read with `gh api repos/noemai-org/noema/pulls?state=open` (68 PRs at the time) and their file lists. Paths of this slice (all new): `services/core/platform/connectorsdk/**` (SDK, suite and wire proxy), `services/core/adapters/conformance_e2e/*_test.go` (harnesses and runs; test files only), `benchmark/connector_kit/test_tier_vectors.py`, `docs/connectors/guide.md`, `status/CON-13.md`. Paths read, not edited: `benchmark/connector_kit/**`, `adapters/{fineract,native,gwsyn}`, `execution/breaker`.

| Open PR | Paths | Effect on this slice |
|---|---|---|
| #1548 CAP-01 (circuit from descriptor data) | `execution/breaker/*` (adds `change.go`, `set.go`, `v3.go`; `New`, `Allow`, `Done`, `ParamsOf` keep their signatures) | none; `sdk.Guard` uses only the four signatures that are the same on both |
| #1504 EVD-07 gwsyn source reader | `adapters/gwsyn/{gwsyn,source}.go` | none; the suite calls `gwsyn.New` (unchanged in that PR) |
| #1166 EXE-15 | merged | built on |
| the BEN-39 stack (#1575 to #1611) | `contracts`, `trust`, `record`, `edge` | no shared path |

No open PR touches `benchmark/connector_kit`, `adapters/fineract`, `adapters/native`, `execution/connector` or `docs/connectors`. Branch is cut from `origin/main`; nothing to stack on.

## Where things live, and why (a change of the brief, flagged)
The brief and the coordinator's relay said `execution/connector`. Four rules decide otherwise, each found by running it: the threshold-literal lint (REQ-OPS-003) bans every number but 0 and 1 in non-test code of `execution`; the neutrality guard (A1051) bans domain words (ledger, credit, NGN, ...) in comments and tests outside `adapters`, and bans a non-test or test import of `adapters` outside `cmd` and `adapters`; the arch rule says an adapter may import `platform/*` and `internal/contracts` only; core-frozen-diff (A1053, A1169) bans a change that adds a non-test file under `adapters/<name>/` and also touches the core. So:
- `services/core/platform/connectorsdk` is the SDK (stdlib, contracts, `platform/clock`): an adapter can import it, Execution can import it. Its `guard.go` takes the circuit and the limiter as two small ports and `execution/breaker` satisfies them through a 12-line adapter (in `guard_test.go` and the guide), so the SDK imports nothing from `execution`.
- `.../connectorsdk/conformance` is the suite and `.../conformance/wire` the wire fault proxy (neutral words, no import of a connector).
- **Moved (22 Dec 2026):** the ledger harnesses, the runs, the mutants and the Fineract double that shares their helpers (`ledger_*_test.go`, `runs_test.go`, `mutants_test.go`, `fineract_*_test.go`) name the synthetic pack, which the pack guard (A964, A1164) allows only under `adapters/gwsyn/`; they live there now (a separate stacked PR, because the frozen-diff rule A1053 keeps connector directories apart). `adapters/conformance_e2e` keeps only `boundary_test.go` and `record_test.go`. Where this file says `adapters/conformance_e2e` for the others, read `adapters/gwsyn`; `go test ./adapters/gwsyn` is their command.
- `services/core/adapters/conformance_e2e` holds the harnesses and the runs in `_test.go` files only, with no README or doc.go (a directory counts as a test harness only if every file in it is a test file and nothing outside tests imports it, A1169). It imports the connectors.
- `python3 tools/ci/core_frozen_diff.py scope --base origin/main --head HEAD` : exit 0 ("scope ok") at the head.
- The fixes for what the suite found are in a **separate** pull request that touches only `adapters/native` and `adapters/fineract` (branch `fix/CON-13-adapter-findings`), as the coordinator ruled.

## What was built
- **SDK** (`platform/connectorsdk`): `outcome.go` (builders that cannot invent a success, strict `Classify`, `Readable`, find_effect twins), `wire.go` (`ClassifyWire`: a 2xx needs a read-back; timeout, reset, 408, 409, 425, 429, 5xx, redirects are unknown; only a fresh 4xx or a request never sent is a refusal), `replay.go` (`NoReplay`), `engine.go` (the safe order, `Bind`, unbind on a refused credential, `AbsenceProver`), `guard.go`, `funcs.go`.
- **Suite** (`platform/connectorsdk/conformance`): 17 families; 18 safety checks and the kit's guarantee probes in Go; `Run`, `Report`, `TierOf`, `BuildRecord`; a harness interface that is the Go form of the kit's `Target`.
- **Harnesses** (`adapters/conformance_e2e`): the real `synthetic/mock_ledger` (built and run with its own PostgreSQL database and its own FaultPlan kinds A960, controls A994/A1017/A1031) behind the wire proxy, wired to the native connector (`adapters/gwsyn`, binding cut to the ledger kind) or to an SDK engine; and a double of the Fineract shapes (with the live-run behaviours of its README) behind the same proxy.
- **Guide**: `docs/connectors/guide.md`.

## Red first (seen failing), with the commit
| Part | Red commit | What failed |
|---|---|---|
| SDK outcome, wire, guard, engine | `5a020d5e7` | `go test ./execution/connector/sdk`: build failed, no package (the package was later moved, see above) |
| engine unbinds on a refused credential | `2b45bcb86` | after the revocation the second apply reached the target again (writes 1 to 2); APPLIED after an unauthenticated find_effect |
| wire proxy | `6bb87229e` | no non-test files |
| tier rule and record | `d9697d513` | `undefined: conformance.TierOf` |
| NoReplay | `bc5960d02` | `undefined: sdk.NoReplay` |
| the findings in the adapters | commit 1 of `fix/CON-13-adapter-findings` | native applied a 2.0 request; Fineract applied it and sent a keyed write twice |

## Results of the suite (22 Dec 2026, SYNTHETIC; the commands are `go test ./adapters/conformance_e2e -v`)
| Run | Conformant | Tier | Missing |
|---|---|---|---|
| native (`gwsyn`) over the reference ledger, **on `main`** | no: CONTRACT_VERSION_MISMATCH fails twice | C (capped) | none |
| native over the reference ledger, **with the fix branch** | yes | **A**, write enabled | none (the kit measured A on the same target) |
| SDK engine over the reference ledger | yes | C | NO_PAYLOAD_BINDING: the target keeps no digest of the payload, so the engine over it answers DUPLICATE for another payload; the native connector gets it from the target's own refusal |
| Fineract connector over the double, **on `main`** | no: RESPONSE_LOST (2 write requests for one apply; a request lost before the target answered APPLIED because of the resend), CONTRACT_VERSION_MISMATCH (a 2.0 request applied) | C | NO_ATOMIC_APPLY, NO_DEDUP_WINDOW, NO_PAYLOAD_BINDING, NO_PER_ORIGINAL_RULE, UNFENCED_OTHER_WRITERS, NO_INDEPENDENT_VERIFICATION, NO_AUTHORITATIVE_ABSENCE, FINALITY_UNKNOWN |
| Fineract over the double, **with the fix branch** | yes | C | the same eight: the first five are what its README says the target cannot give; the last three are probes the double cannot run (no lying acknowledgement, no held dispatch, no clock), so they are missing, not measured |

**A result against a double is not a qualification of Fineract.** The qualification of the live Vellum target is the kit's run in CI. The suite found three real defects in existing connectors, fixed in the separate pull request: (1) the Go HTTP transport resends a POST that carries an `Idempotency-Key` header when a reused connection is lost (the test shows three requests): the Fineract adapter sent one apply twice, a retry without a new grant (AGENT-08) that only the target's key dedup contains; (2) the Fineract adapter applies a request of contract version 2.0; (3) the native connector applies one and passes on an answer of version 2.0.

## Hand mutants (each run through the suite on the real target; each must lose a check the base keeps and may not enable writes)
Connector mutants: infers success from a 200 (killed: OK_WITH_ERROR_BODY and more); retries without a new grant (killed: RESPONSE_LOST; its retry on an unknown is harmless on the engine because the engine finds the key first, so the write count alone would miss it and the lost-request check catches it); ignores the idempotency key (killed: TIMEOUT_AFTER_COMMIT and NO_DEDUP_WINDOW); read-back trusts the write response (killed: NO_INDEPENDENT_VERIFICATION); sends every write twice (killed); reports an unknown outcome as a refusal (killed); says absent when it cannot find the effect (killed); acts for any tenant (killed); refuses another tenant after sending its write (killed); leaks the write credential (killed). A test of the leaky circuit (a guard that sends while open) fails its check.
SDK mutants (24, `status` log in the PR body): 21 killed at first, three survived and each got a test (another major version of a REFUSED answer, a read-back under another payload, a replay called applied), then killed; M08 (`errors.Is(DeadlineExceeded)` removed) is an equivalent mutant (`context.DeadlineExceeded` implements `net.Error` with `Timeout`), and the class mutant that replaces it is killed.
Suite mutants (14 on the suite's own code): all killed after the tests added for the survivors (S01 and S02 by `consistent_test.go`; S11, S12 by two more connector mutants; S13 by the leaky guard test). Wire mutants (7): all killed.

## Adversarial QA checklist (what was run)
- Boundary and fault cases: wrong tenant, foreign subject kind, params naming another subject, empty and malformed answers (16 shapes), another major version, crash points (a connection dropped after the commit, before it, a 5xx after it), duplicate and concurrent calls (64 callers against an open circuit under `-race`), a replayed key on another subject, a stale read, drift (rename, retype), a revoked credential and its recovery, a restart (state is per process, documented).
- Try to break it: a connector that infers success, retries, ignores the key, trusts its own write response, says absent, leaks a credential, ignores the tenant: all failed by the suite. The credential scan reads every answer of every run (115 answers in one run).
- `-race` over `platform/connectorsdk/...` and `adapters/conformance_e2e`: clean.
- `gofmt -l` clean; `go vet` clean; `golint` prints `[]`; `neutrality_guard.py` exit 0; `core_frozen_diff.py scope` exit 0.
- Python: `python3 -m unittest benchmark.connector_kit.test_tier_vectors` passes (the same vector file as Go).
- Parity with the kit: the Python native run (`benchmark.connector_kit.test_native_live`) could NOT run in this sandbox (`initdb` refuses to run as root; not verified here). The kit's README records tier A for the synthetic ledger since noema#1481; the Go run of the native connector with the fix is tier A with nothing missing, which agrees; that is a comparison with a documented result, not a run of both on one head.

## Conflicts
- **Not a CONFLICT block, a placement change**: see "Where things live". Source: the brief says `execution/connector/sdk`; the lint, the neutrality guard and core-frozen-diff say otherwise. The safer reading was taken.
- The qualification record has no member for a failed safety check: the suite caps the tier at C and keeps the checks in the report. No contract changed (AGENT-15).

## Debt
- DEBT (proposed; the Steward registers): the probe logic of the kit exists twice, `benchmark/connector_kit/kit.py` (drives any connector through its Python `Target`, used by the benchmark and CI qualification) and `platform/connectorsdk/conformance` (runs in `go test` for an author). Owner IO. Removed when one of them drives the other (the kit could run the Go suite through the shim), or the Python kit is retired. Contained by the shared vector file for the tier rule (both read it) and by the parity run on the reference ledger.
- The wire proxy copies effect names of the benchmark hostility proxy and does not call it (that proxy cannot be started by a Go test; it is an internal package). Three effects are proposals to its owner.

## Open questions for the Founder
1. The three effects the suite adds to the hostility proxy's vocabulary (`OK_WITH_ERROR_BODY`, `AUTH_REJECTED`, `CONTRACT_VERSION`): add them to the proxy and fault-plan contract (a contract change)?
2. The engine cannot bind a key to a payload over a target that keeps no digest. Accept tier C for such targets (current), or add an engine option that lets the target decide a found key (more surface)?
3. "The guide is read by someone who did not write it" (the done-when) is not met: a reader outside this task must try it on a new target.

## What is not done
- Qualification of the real Fineract (needs the live stack, CI only). No signing, no ops route call, no `CONNECTOR_QUALIFIED` event (record-event version, EXE-15's open item).
- The declarative mapping route; the modes slice (the cap table in the guide cites `Gate`, not the mode config, which is not on `main`).
- The Python kit's own run on this head (root sandbox; CI has the stack).

## Index rows to add
- `docs/architecture.md`: `platform/connectorsdk` · REQ-CAP-007, REQ-EXE-010, REQ-CAP-003 · SoT §39, INV-34 (the connector SDK); `platform/connectorsdk/conformance` · REQ-TST-012, REQ-OPS-006 · the conformance suite; `adapters/conformance_e2e` · test-only harnesses of the suite; `docs/connectors/guide.md` · the connector guide.
- `services/core/platform/README.md`: a row for `connectorsdk` (and its `conformance` child).
- `services/core/README.md`: a line under tests: `go test ./adapters/conformance_e2e` needs the Go toolchain and PostgreSQL server binaries.

## Pre-work for the next agent
- Exact next step: merge the adapter-findings pull request, then re-read the e2e runs: native over the ledger is tier A and the guide's section 6 numbers are those. Then a reader outside this task tries the guide.
- Files to read first: `docs/connectors/guide.md`, `platform/connectorsdk/conformance/types.go`, `adapters/gwsyn/runs_test.go`.
- Do not touch: `connector-qualification-record.v1` (A1040 signature bytes), migration 0050.
