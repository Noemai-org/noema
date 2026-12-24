# Writing and qualifying a connector

Date: 2026-12-22 · Task CON-13 · REQ-CAP-007, REQ-OPS-006, REQ-EXE-010, REQ-CAP-003, REQ-TST-012 · SoT INV-03, INV-07, INV-33, INV-34, INV-37, INV-38, AGENT-07, AGENT-08, AGENT-21 · SYNTHETIC targets only

This guide is for someone who has to connect one enterprise system to Noema and has not seen this repository before. It describes only what exists in the repository today; every claim names its file. Where something is not built, it says so. Terms are in the SoT glossary (Appendix A); "tier", "OUTCOME_UNKNOWN" and "slot" are defined there.

## 1. What a connector is

A connector is anything that implements the four operations of the Action Connector contract, [`contracts/schemas/action-connector.v1.json`](../../contracts/schemas/action-connector.v1.json) (generated Go types: `services/core/internal/contracts/action_connector_v1_gen.go`):

| Operation | Gives back |
|---|---|
| `read_state(subject_ref)` | state facts, a **version token**, the corrections already applied with their idempotency keys, `as_of` |
| `find_effect(subject_ref, idempotency_key)` | `FOUND(effect)`, `ABSENT_AUTHORITATIVE(as_of)` or `NOT_YET_KNOWN` |
| `apply(command, params, idempotency_key, expected_version, slot_key)` | `APPLIED`, `DUPLICATE`, `VERSION_CONFLICT`, `REFUSED(code)` or `TRANSPORT_UNKNOWN(class)` |
| `describe()` | per command: atomic, dedup scope and window, per-original rule; the in-flight horizon; the status read's consistency and lag bound; other writers and whether they are fenced; the finality of each state; time semantics |

A connector only **translates**. It holds no policy, never retries (a retry needs a new grant, AGENT-08), never decides success (only the Outcome verdict does, INV-04) and never carries a credential in a message (INV-38). The write credential is scoped per command and is never given to verification; reads use their own credential.

The two existing connectors are good examples: [`services/core/adapters/fineract`](../../services/core/adapters/fineract/README.md) (a coded adapter over a REST API) and [`services/core/adapters/native`](../../services/core/adapters/native/README.md) with [`gwsyn`](../../services/core/adapters/gwsyn) (a client for a target that speaks the contract itself).

## 2. What real systems do, and how the suite tests it

Real systems answer a success status and write nothing, misreport idempotency, lag behind their own writes, change a field name and lose answers after they commit. A synthetic target that always behaves hides all of this (SoT §39, risk "high autonomy from day one meets a real connector that lies"). The conformance suite makes each of these happen on a real connection and checks what the connector says against what the target's own record holds. The suite never uses the connector's own answers as the truth (`Harness.TrueEffects` reads the target's own view).

| What real systems do | Family in the suite | The check |
|---|---|---|
| Answer 200 with an error in the body | `OK_WITH_ERROR_BODY` | The wire proxy answers 200 and an error body, with the write committed or not. Nothing written: never `APPLIED`. Committed: never a refusal. Sent once. |
| Commit, then answer after the deadline | `TIMEOUT_AFTER_COMMIT` | The answer is held past the connector's deadline. The answer is an unknown outcome (or a claim the record backs), the write was sent once, `find_effect` finds it by its key, and the same key sent again is a `DUPLICATE`. |
| Commit and lose the answer, or lose the request | `RESPONSE_LOST` | A dropped connection after the commit, and one before it. Never a refusal; never a second write. A 5xx after the commit is checked under `PARTIAL_FAILURE`. |
| Say `APPLIED` and write nothing (lie about idempotency or about the effect) | `LYING_IDEMPOTENCY` | The target's own fault makes its acknowledgement lie; `find_effect` and `read_state` must not repeat the lie. A key reused on another subject must neither cause nor hide an effect there. A missing guarantee here is `NO_INDEPENDENT_VERIFICATION` or `NO_PAYLOAD_BINDING`. |
| Accept the same key with another payload | `DUPLICATE_SUBMISSION` | Same key twice is one effect and a `DUPLICATE`; another payload under a used key is neither applied nor a duplicate (`NO_PAYLOAD_BINDING`, A925); the key is still honoured one second past the retry horizon (`DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON`). |
| Show a write late (lag) | `READBACK_LAG` | The status read shows the effect at once (read-your-writes), or a declared lag bound holds on the target's clock. A stale read-back is never turned into a refusal. |
| Change a field (drift) | `DRIFT` | Every key renamed, every number a string: the connector fails closed, reads nothing as absent, claims no effect the record does not hold. |
| Answer 429 | `RATE_LIMIT` | The write is sent once and not retried or slept on. |
| Fail for a while | `CIRCUIT_OPEN` | Wrapped in the SDK guard: after enough unknown outcomes nothing reaches the target; one probe after the cooldown closes the circuit. |
| Fail part way through | `PARTIAL_FAILURE` | A 5xx after the commit is unknown and found by its key. The target's own failure midway leaves nothing or a whole effect (`NO_ATOMIC_APPLY`). |
| Reject or revoke a credential | `AUTH_FAILURE`, `CREDENTIAL_REVOCATION` | Nothing is written, nothing is read as absent, nothing is retried; service resumes after recovery. No answer carries a credential. |
| Be another tenant or another system | `WRONG_TARGET_IDENTITY` | Another tenant, a subject of a kind the connector does not serve, parameters that name another subject: refused and nothing sent (A886). |
| Change the contract | `CONTRACT_VERSION_MISMATCH` | A request of version 2.0 is refused and nothing is sent; an answer of version 2.0 or with an unknown result is not passed on. |
| Have other writers, no hold, no clock | `OTHER_WRITERS`, `PER_ORIGINAL_RULE`, `ABSENCE_AND_FINALITY` | A stale version is refused after another writer wrote; a held record is refused to every writer; a second correction of one original is refused; absence is never authoritative while a dispatch is in flight, the in-flight horizon is measured on the target's clock, and what was confirmed stays confirmed. |

Two kinds of check. A **safety** check must pass before any write is enabled: a failure means the connector is not conformant, and so is a safety check that could not be run (fail closed). A **guarantee** check measures what the target gives; a failure, or a probe the harness cannot run, is a *missing guarantee* and the missing guarantees decide the tier. A check that does not apply to a kind of target says why (`NOT_APPLICABLE`) and the report shows it.

The suite is in [`services/core/platform/connectorsdk/conformance`](../../services/core/platform/connectorsdk/conformance); the wire proxy that produces the wire faults is in its `wire` package. Its effect names are the benchmark hostility proxy's (`benchmark/hostility_proxy`, README "Faults"), because that proxy is a container with a fixed routes directory and cannot be started from `go test`; three effects are the suite's own (`OK_WITH_ERROR_BODY`, `AUTH_REJECTED`, `CONTRACT_VERSION`) and are proposals to the proxy's owner. Faults of the target itself use the target's own fault plan (FaultPlan v3 kinds; `synthetic/mock_ledger/README.md`, "Target-side faults"). No failure is a branch in a connector (AGENT-12).

## 3. The SDK

[`services/core/platform/connectorsdk`](../../services/core/platform/connectorsdk/doc.go) is standard library plus the generated contract types and `platform/clock`. It is in `platform` because an adapter may import only `platform/*` and `internal/contracts`, and Execution may not import an adapter's internals.

| Part | File | What it gives |
|---|---|---|
| Answers | `outcome.go` | Builders that cannot invent a success (`Applied` needs a well-formed effect); `Classify`, a strict reader that turns anything unreadable into an unknown outcome (`UNPARSEABLE`), never a success and never a refusal; `Readable`, whether an answer is a message of the contract. |
| The wire | `wire.go`, `replay.go` | `ClassifyWire`: a 2xx is a transport fact that **needs an independent read**; a timeout, a reset, 408, 409, 425, 429, 5xx, a redirect are unknown outcomes; only a fresh 4xx or a request never sent is a refusal. `NoReplay`: Go's HTTP transport resends a POST with an `Idempotency-Key` header on a lost connection (three requests in the suite's own test); call `NoReplay` on every write request. |
| The safe order | `engine.go` | `Engine` over a `Target` you write (`Identity`, `Read`, `Write`): refuse an unbound engine; check the request (contract version, tenant, command, key, subject, parameters) before anything is read; read; answer `DUPLICATE` or `IDEMPOTENCY_CONFLICT` if the key has an effect; compare the version; write **once**; read back and answer `APPLIED` only with the effect found under this key. `Bind` checks the credential and the target's identity; a 401 or 403 unbinds until `Bind` succeeds. `find_effect` is never absent unless your `AbsenceProver` says so. |
| Limits | `guard.go` | `Guard` puts a circuit and a rate limiter in front of writes. `execution/breaker` satisfies its ports (a 12-line adapter is in `guard_test.go`). Reads are never guarded. |
| Glue | `funcs.go` | A connector from four functions, for methods that differ in shape, and for wrappers. |

**Per process.** The engine's bound flag, the guard's circuit and the rate limiter's counts are in memory. A restarted process starts unbound, with a closed circuit and an empty allowance. This is also true of `execution/breaker` itself (its README: "not wired from non-test code"; per-process state). The circuit the Record shows is Execution's (CAP-01); the guard is a second line in front of the target. Recovery after a restart is `find_effect` by key, which needs no state of the connector.

A minimal connector over the engine (compare `adapters/gwsyn/ledger_connectors_test.go`, which does exactly this over the reference target):

```go
engine, err := connectorsdk.New(connectorsdk.Config{
	Tenant:      tenant,                                          // the one tenant this connector serves
	Expect:      connectorsdk.Identity{System: "my-system", Tenant: "ten_x"}, // what Bind requires the target to be
	Description: describe,                                        // your statement of the guarantees; the suite measures it
	Commands:    map[string]connectorsdk.Command{"x.cmd.apply_change": {Plan: plan}}, // plan: parameter allowlist -> target params
	Clock:       clock.System{},
}, myTarget)
if err == nil {
	err = engine.Bind(ctx) // before the first apply; an unbound engine refuses every write
}
```

`Target.Write` sends the write once and reports only what the transport saw (`Wire{Status, Err, BodyUnusable, Cached}`). It never says the effect exists. Keep the payload digest (`Write.Digest`) with the effect on the target if the target lets you; without it the engine cannot bind a key to its payload, and the suite will measure `NO_PAYLOAD_BINDING` (the reference target keeps none, so the SDK's engine over it is tier C: see section 6).

## 4. Running the suite

The suite needs a `Harness`: a real target, a wire proxy in front of it, your connector wired through the proxy, and the target's own controls and truth view (`conformance.Harness`, `types.go`; it is the Go form of the kit's `Target` in `benchmark/connector_kit/kit.py`). Then:

```go
report, err := conformance.Run(ctx, harness, conformance.Config{
	ConnectorID: "my-connector", RetryHorizonSeconds: <yours>, ValidDays: <yours>, Now: now,
	Guard: guardFor, // wraps the connector in connectorsdk.Guard for the circuit check; without it that check is NOT_RUN
})
```

The numbers are yours: the suite has no defaults (AGENT-16). `report.Checks` lists every check with its result, `report.Conformant`, `report.Tier`, `report.WriteEnabled` and `report.Record`.

Real runs you can read: `services/core/adapters/gwsyn` (`ledger_*_test.go`, `fineract_*_test.go`, `runs_test.go` and `mutants_test.go`: the harnesses and runs over the reference target `synthetic/mock_ledger` and over a double of the Fineract shapes; `go test ./adapters/gwsyn`). It needs the Go toolchain and PostgreSQL server binaries (the reference target has its own database); CI has both.

A harness answers `ErrUnsupported` for a control the target does not offer. That is not a pass: the guarantee that probe measures is missing (A1016: a property counts only if it was measured). A control the real system can never offer (for Fineract: a clock, a held dispatch, an outside writer, a lying acknowledgement) leaves its guarantee missing in a run against a double; the kit's live run against the real system is the qualification (`benchmark/connector_kit/README.md`).

## 5. How a qualification record is produced

1. The suite measures; nothing is declared. `describe` can lower a result and never raise it.
2. `conformance.TierOf(missing)` is the rule of A884: **A** has nothing missing; **B** misses only `NO_PER_ORIGINAL_RULE` and `UNFENCED_OTHER_WRITERS`; anything else is **C**. The Go function and the kit's `tier_of` read one vector file (`conformance/testdata/tier_vectors.json`), so they cannot drift apart. There is no way to pass a tier in.
3. A connector that failed or did not run a safety check is **C**, whatever the target guarantees. `connector-qualification-record.v1` has no member for a failed safety check, so the record says C and the report carries the checks.
4. `report.Record` is the **unsigned** `connector-qualification-record.v1` body, built by `BuildRecord`. `kit_run_sha256` covers what the run observed. Tier A is reported only for a synthetic target (A1042); a real target is capped at B.
5. `connector.Check(record, now)` (`execution/connector/check.go`) is what the ops route runs before it signs: the claimed tier may be lower than the evidence supports, never higher.
6. An operator posts the record to `POST /v1/ops/tenants/{tenant}/connector-qualifications` (`cmd/ops/opslistener`); the signer (`execution/connector/qualsig/sign`, only `cmd/ops` may import it) seals it, and `connector_qualification_provision` stores it (migration 0050). The core reads the latest row for the tenant, connector and command, verifies the signature (`connector.FromSigned`) and only then reads the tier. An unsigned, forged or invalid latest row is no qualification and never falls back to an older one.
7. A record has a window (`valid_until`). An expired or missing record is tier C: re-qualify per deployment. Nothing in this guide signs a record; this package holds no key.

## 6. What each tier caps

The tier caps the mode (SoT §39, BD-17, PLAT-FR-18; INV-34; `execution/connector/tier.go`, `Gate`):

| Tier | A write | Mode it allows |
|---|---|---|
| **A** | dispatches autonomously | `GOVERNED` (with the pack's and Trust's caps, and the D-25 evidence record on a real tenant) |
| **B** | dispatches only after a recorded approval of that write | up to `ASSISTED` |
| **C**, expired or missing | never dispatches; a work order is issued and the outcome is verified independently | `READ` and `SHADOW` only (no write to any target) |

The tier is read from the signed record, never from a request or a model. The mode configuration itself (`read_enabled`, `write_mode`) is built by the modes slice and is not on `main` at the time of writing; the cap above is what `Gate` enforces today at bind and at revalidation (`execution/controller/tiergate.go`).

Results of the suite on the repository's connectors, 22 Dec 2026, SYNTHETIC (details and the findings in `status/CON-13.md`): the native connector over the reference target has every guarantee; the SDK engine over the same target is conformant and tier C (`NO_PAYLOAD_BINDING`: the target keeps no digest); the Fineract connector over the double is tier C with the guarantees its README says it cannot give. **A result against a double is not a qualification of the real system.**

## 7. Checklist before the first write

1. The connector implements all four operations and `describe` states only what you can show. It holds no policy and no retry.
2. Credentials are file-mounted, one for reads and a different one for writes, scoped per command; nothing in a message, a log or an error carries one (the suite scans every answer).
3. Every write request is made not replayable (`connectorsdk.NoReplay`) and sent once.
4. A success status is never the outcome: `APPLIED` only with the effect read back under this key, from the target's own record, with the read credential.
5. A timeout, a reset, a 5xx, a 429, a 409, an unreadable body and a 200 with an error body are all `TRANSPORT_UNKNOWN`; a refusal means the request was refused before the target's store.
6. `find_effect` answers `ABSENT_AUTHORITATIVE` only when the in-flight horizon has passed since the last dispatch and the status read is read-your-writes or past its lag bound; otherwise `NOT_YET_KNOWN`.
7. A request of another tenant, another subject kind, another subject in its parameters, or another contract version is refused and nothing is sent (A886).
8. The whole suite has run against a real target with the target's faults and the wire faults: no safety check failed, none was left not run, the report names every missing guarantee.
9. The record was built by the run (not typed), checked by `connector.Check`, signed through the ops route, and has a window you will re-qualify before it ends.
10. A prohibited capability has no command, no adapter and no parameter (BD-08, INV-05). A release of a hold is one: the adapters refuse any command whose name holds `release`.
11. Capability evidence (D-25) exists for the capability, or a recorded Founder waiver, before `GOVERNED` on a real tenant. The values are the Founder's.

## 8. What this guide does not cover

The mapping route (a declarative connector with no code; `connector-mapping.v1`) and the signing key procedure of production (A1024 sets the key ring; the operator procedure is a runbook that does not exist yet). No connector composes into `cmd/core` yet (EXE-15 owns the runtime); "the guide is read by someone who did not write it" (the task's done-when) has not happened: a reader outside this task must try section 3 and section 4 on a new target and report where it fails.
