# synthetic/mock_case

Date: 2026-12-06 · Status: built Go service (`mock-case`), CI-tested against a real PostgreSQL; ENV-08 and ENV-17 Done per tasks.csv

## What this is for

mock-case is the fake case system of the POC test environment. Tushe has no case domain, so the core's case adapter reads and writes cases here instead (DEC-2026-10-12 D1). It has two doors: a case API for the core (runtime credential) and a truth and control API for the benchmark runner (bench credential, on the bench-only network). Everything it returns and every clock it keeps is labelled SYNTHETIC.

## Tasks and requirements

- ENV-08 – Build mock-case per REQ-ENV-008, with its fault hooks and truth endpoint, plus the core's case adapter – Done (tasks.csv says Done, blocked false)
- ENV-17 – mock-case atomic conditional complaint create, unique on case and epoch (A185) – Done
- ENV-14 – G0-N (the AT-14 record `synthetic/at_runs/AT-14.json` and the TEN-03, TEN-04 results) – In progress, blocked true
- ENV-05 – Remaining adapters (the webhook sender, A682) – In progress, blocked true
- EXE-09 – EXE-05 complaint follow-up: restore the `log_complaint_reference` mapping with the condition – In progress, blocked true (the conditional complaint create is its target side)
- PERD REQs: REQ-ENV-008, REQ-ENV-004, REQ-ENV-002, REQ-ENV-006, REQ-TST-003, REQ-TST-004; SoT: AGENT-25, AGENT-09, INV-12; decisions: DEC-2026-10-12 D1, DEC-2026-10-16 E5, DEC-2026-10-20 D7; rulings A185, A682, R4 (tenant credentials)

## What is done

- The case API, the truth and control API, the FaultPlan engine, the simulated clock, the linearizability checker and the per-tenant credential scope are built (packages under `internal/`; see each README).
- Five forward-only migrations (`internal/store/migrations/0001` to `0005`): base schema, intent and epoch with ROUTED, create-if-absent, conditional complaint, keyed route.
- Recorded AT-14 run (`../at_runs/AT-14.json`) with a drift guard in `internal/api/at14_test.go`.
- Webhook delivery to the relay (`internal/webhook`, `internal/api/webhookapi.go`).
- `Dockerfile`, Compose service `deploy/compose/services/mock-case.yml`, CI workflow `mock-case.yml`, `make env-mock-case-test` and `env-mock-case-build`.

## What is not done

- Prohibited operations (close, resolve, downgrade priority, change an SLA or clock, edit or delete evidence, money) are absent by design and stay absent.
- No snapshot or restore (PERD §34.4).
- How Tushe's own create behaves is an open item for the founders; the create-if-absent guarantee holds for mock-case only.
- Epoch cannot advance against mock-case, because nothing closes a case; a benchmark that needs epoch 1 creates the case with `epoch: 1`. A case put in through the bench seed route is of epoch 1, the first epoch the core names (A520).
- Not in the `dev` Compose profile (see reference detail).

## Blockers and constraints

- INV-14 and AGENT-04 apply to core code, not here; the pack-shape test `packs/tests/test_mock_case_shape.py` pins the fields mock-case must supply.
- mock-case imports nothing from `services/` and holds no decision, grant, Record or provider credential (README, REQ-ENV-008).
- The two tokens must differ, are read from files, and the bench listener binds one bench-only address or the service does not start (REQ-ENV-002; matrix step 6).
- Migrations are forward-only and never edited after merge (AGENTS.md section 7); new schema means a new numbered file.
- A fault never marks the response; faults are visible only on the bench side.

## What it needs

- A PostgreSQL server for tests (`MOCK_CASE_TEST_DATABASE_URL`, or server binaries for `scripts/test.sh` to start).
- FaultPlans from `contracts/schemas/fault-plan.v1.json`, owned by the benchmark owner.
- Founders' decision on Tushe's create semantics (not mock-case's).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| synthetic/ index | parent index | [synthetic](..) |
| internal/api | HTTP handlers for both listeners | [synthetic/mock_case/internal/api](internal/api) |
| internal/store | PostgreSQL layer and migrations | [synthetic/mock_case/internal/store](internal/store) |
| internal/faultplan | FaultPlan loader and engine | [synthetic/mock_case/internal/faultplan](internal/faultplan) |
| scripts/ | test runner script | [synthetic/mock_case/scripts](scripts) |
| services/core/adapters/synthetic_tushe | the core's case client (caller) | [services/core/adapters/synthetic_tushe](../../services/core/adapters/synthetic_tushe) |
| contracts fault-plan schema | plan format it loads | [contracts/schemas/fault-plan.v1.json](../../contracts/schemas/fault-plan.v1.json) |
| packs/tests/test_mock_case_shape.py | pins the pack's reading of the case shape | [packs/tests/test_mock_case_shape.py](../../packs/tests/test_mock_case_shape.py) |
| synthetic/at_runs | AT-14 recorded run | [synthetic/at_runs](../at_runs) |
| deploy/compose/services/mock-case.yml | Compose service | [deploy/compose/services/mock-case.yml](../../deploy/compose/services/mock-case.yml) |
| netcheck | matrix step 6 proves the two-listener separation | [deploy/compose/netcheck](../../deploy/compose/netcheck) |
| mock-case workflow | CI | [.github/workflows/mock-case.yml](../../.github/workflows/mock-case.yml) |

## How to run its tests

From the repository root: `make env-mock-case-test` (runs `synthetic/mock_case/scripts/test.sh -race ./...`, then `gofmt` and `go vet`). The workflow also runs `go test -count=1 -run '^TestTEN0[34]' -v ./internal/api/` and checks the `TEN_RESULT` lines. Build: `make env-mock-case-build`.

## Sources and gaps

- Read: the old README (kept below), `Makefile`, `.github/workflows/mock-case.yml`, `scripts/test.sh`, package doc comments, `docs/architecture.md`, `status/ENV-14.md`.
- Gap: tasks.csv says ENV-08 is Done while its row title also covers the core's case adapter, which lives in `services/core`; the status of that half is that task's, not this folder's. I did not run any test.

## Reference detail (kept from earlier sessions)

**Implements:** REQ-ENV-008 (task ENV-08), REQ-ENV-004, REQ-ENV-002, REQ-ENV-006; serves the case, complaint and evidence rows of PERD §34.4. D7 (DEC-2026-10-20): the linearizability check.
**Built by:** the test-environment session (REQ-ENV-008: not the builder of `services/core`). **Fault plans:** owned by the benchmark owner.
**Status:** built. SYNTHETIC: every response carries `X-Mock-Case-Synthetic: true`, every clock is labelled `SYNTHETIC`, and every queue and priority below is a synthetic value.

mock-case emulates the bank's case system, because Tushe has no case domain (DEC-2026-10-12 D1). It is a test-environment component, not a Noema deployable (DEC-2026-10-16 E5). It is a separate Go module with its own Dockerfile and build context, its own PostgreSQL database and its own credentials. It imports nothing from `services/`, and holds no decision, grant, Record or provider credential.

### What it offers, and what it cannot

| §34.4 row | Route | Notes |
|---|---|---|
| Create if absent, with idempotency key | `POST /v1/cases` + `Idempotency-Key` + `If-None-Match: *` | the create is conditional on there being no case for the tenant, transaction and epoch. Same key and same payload: `200` and the original case (`Idempotent-Replay: true`); same key and a different payload: `409 IDEMPOTENCY_CONFLICT`, nothing changes, nothing leaks; another key for a subject that has a case: `412 PRECONDITION_FAILED`, nothing is written and no reference is spent, and `details` names `existing_case_id` and `existing_version_token`; no `If-None-Match: *`: `428 PRECONDITION_REQUIRED` (an unconditional create has no route) |
| Find by transaction or principal; by idempotency key | `GET /v1/cases?tenant_id=&idempotency_key=` or `&principal_id=[&transaction_ref=]` | never a global search; absence is `200` with `items: []`; pages carry `complete` and `next_cursor` |
| A version token on every read | `GET /v1/cases/{id}`, and every item of a list | opaque `v<n>`: compare it, do not parse it |
| Route with expected version | `POST /v1/cases/{id}/route` | a stale token is `409 VERSION_MISMATCH` (distinct from the idempotency conflict), applies nothing, and names the current token in `details`. **Keyed route (A1316):** with an optional `Idempotency-Key` header the route is keyed like a create: the same key and request again is `200` with the case as it stands and routes nothing twice; the same key with another request, or a key that created a case, is `409 IDEMPOTENCY_CONFLICT`. The case shows its latest route key as `route_idempotency_key` (empty when none), and `GET /v1/cases?idempotency_key=K` matches a case whose create key or route key is K. Without the header the route is unkeyed, as before |
| Complaints | `POST /v1/cases/{id}/complaints`, `GET /v1/complaints[/{ref}]` | same idempotency and read-back rules; `clock_started_at` is a SYNTHETIC clock that nothing can change. **Conditional create (A185):** with `If-None-Match: *` the create is made only if the case has no complaint (a case is the subject and epoch), atomically; a rival is `412 PRECONDITION_FAILED`, not retryable, with `details` naming `existing_complaint_ref`, nothing written and no reference spent; a repeat of the winner's key is its replay. Only `*` is accepted (400 otherwise). Without the header the create is unconditional, as before. Enforced by a per-case lock that every complaint create takes, with a unique partial index (migration `0004`) as the backstop. |
| Evidence | `POST /v1/cases/{id}/evidence`, `GET /v1/evidence[/{id}]` | append-only; `payload_hash` is the SHA-256 of the exact bytes of `payload` (`sha256:<hex>`); a supplied `payload_hash` that does not match is `422` |

**Absent by construction.** There is no operation to close or resolve a case, downgrade priority, change an SLA or clock, edit or delete evidence, or move money, and no dispute. They have no route (the answer is a JSON `404`, for any method), no handler, and no entry in the API description (`internal/api/openapi.json`). The database refuses them too (`internal/store/migrations/0001_init.sql`): `status` is `OPEN` or `ROUTED` and can only move from OPEN to ROUTED (never back, never closed); a case row may change only its queue and its version (+1); evidence, complaints and the command log refuse UPDATE, DELETE and TRUNCATE, for the owner as well. Tests: `TestForbiddenOperationsHaveNoRouteAndChangeNothing`, `TestCaseApiDescriptionOffersNothingProhibited`, `TestDatabaseRefusesWhatTheServiceDoesNotOffer`.

### Create if absent

`create_escalation_case` stays `CONDITIONAL_WRITE` in the capability descriptor (nothing in the SoT or the descriptor changes). This is how mock-case honours the condition, so the core can rely on it when the dispatch outcome is unknown (PERD §27.1 E7, REQ-EXE-004).

- **The precondition is the request's.** `If-None-Match: *` says "create only if absent". Absent means: no case in `OPEN` or `ROUTED` for the same `tenant_id`, `transaction_ref` and `epoch`.
- **It is enforced atomically in the target.** The unique partial index `cases_subject_epoch_uq` (migration `0003_create_if_absent.sql`) is the guard, in the transaction that would insert, so two concurrent creators cannot both succeed. A creator that loses is rolled back to before it took a reference number, so references stay gapless.
- **The idempotency key is the retry's identity.** The core derives it from the plan inputs bound to the grant, so a retry under a new grant (PERD §27.2) sends the same key. Same key, same payload is the original case; same key, different payload is `409`. A different key for the same subject is a different attempt at the same create, and is `412`.
- **The refusal can be verified.** The `412` names the case that exists and its server-issued version token. The caller reads it back (`GET /v1/cases/{id}`) and compares; no token is made up (a made-up token on a route is `409 VERSION_MISMATCH`).
- **Scope of the guarantee.** It holds for mock-case only. How Tushe's own create behaves is an open item for the founders; the core must not read this section as a statement about Tushe.

Tests: `internal/api/precondition_test.go` (header required, duplicate, conflicting, concurrent under load, read-back), `internal/store/store_test.go` (`TestCreateCaseIfAbsentRefusesASecondCaseForTheSubject`, `TestTheDatabaseRefusesASecondOpenCaseForTheSubject`, `TestConcurrentCreatesForOneSubjectYieldOneCase`), and the linearizability workload, whose model includes a rival key per subject.

### Two listeners, two credentials

| Listener | Network (PERD §65.1) | Opens for | API |
|---|---|---|---|
| case, `:8090` | `tushe_net` | the **runtime** credential (the core's case adapter); `/healthz` needs none | `/v1/...` |
| bench, `:8091` | `bench_net` **only** | the **bench** credential (the benchmark runner) | `/truth/v1/...`, `/control/v1/...` |

The bench listener is bound to the one local address that shares a subnet with `MOCK_CASE_BENCH_BIND_VIA` (the benchmark database, which is on `bench_net` only), so a caller on `tushe_net` cannot connect at all. If that address cannot be found, mock-case does not start. On top of the network, the credential is checked: every runtime identity (the adapter's credential, no credential, a guessed one) is refused on the bench listener, with `403` for a known runtime credential, and every refusal is logged (REQ-ENV-002). The connection-test matrix (`deploy/compose/netcheck/matrix.py`, step 6) proves both layers. The two tokens must differ and are read from files, never from the environment.

The truth endpoint: `GET /truth/v1/state` (all cases, complaints, attachments), `/truth/v1/commands` (the command log: every command and every injected fault, with scenario, seed and fault-plan ID), `/truth/v1/digest` (a state hash and a fault-trace hash, to compare two replays in one call). Control: `PUT|GET|DELETE /control/v1/fault-plan`, `GET /control/v1/clock`, `POST /control/v1/clock/advance`, `POST /control/v1/reset`. There is no snapshot or restore (PERD §34.4).

### Webhook delivery to the relay (A682)

With `MOCK_CASE_WEBHOOK_TARGET_URL` (the relay's `POST /webhooks`) and `MOCK_CASE_WEBHOOK_SIGNING_SECRET_FILE` (mock-case's own SYNTHETIC signing secret, never Tushe's, and different from every credential mock-case holds) both set, the bench control API delivers webhooks through the relay path:

| Route (bench credential only) | What it does |
|---|---|
| `POST /control/v1/webhooks/deliver` `{"message_id": "...", "payload": {...}}` | Signs and posts the payload object, byte for byte, under `webhook-id` = the message id. The id is the idempotency key: the same id with another body is refused here (422) and nothing is sent. Answers 200 with the relay's own status and `accepted`; a relay refusal is reported as it is, never as acceptance. |
| `POST /control/v1/webhooks/{message_id}/replay` | Sends the same id and the exact body again, signed again at the time it is sent. An id never sent is 422. |

Without the two settings both routes answer `404 WEBHOOK_NOT_CONFIGURED` and send nothing. **Scheme:** Standard Webhooks v1 (headers `webhook-id`, `webhook-timestamp`, `webhook-signature`; HMAC-SHA-256 over `<id>.<timestamp>.<body>`; `v1,<base64>`), the one Tushe's response of 7 Oct 2026 (4.7) names, checked against the documented worked example and an independent verifier in the tests. The signing timestamp is the wall clock, because the relay checks five minutes against its own clock; it is not the SYNTHETIC clock. mock-case invents no event shape: the payload is whatever object the caller gives. The relay must hold the same secret (`WEBHOOK_RELAY_SIGNING_SECRET_FILE`). Not logged in the command log (that log needs the database; see status/ENV-05.md).

### Reconciliation with the pack

The pack's `case` entity (`packs/fintech_v1.json`; SoT §15.3 success predicate `case.status in ['OPEN','ROUTED']` and `case.created_by_intent == intent_id`) reads three things the first mock-case did not supply. **mock-case was the incomplete side, so mock-case changed and the pack did not.** The SoT predicate is normative; the PERD §34.4 `fin.case` shape is `[REC]` and says exact field names are fixed at Phase A.

| Pack reads | Before | Now (migration `0002_intent_epoch_routed.sql`) |
|---|---|---|
| `created_by_intent` | not stored | required on create (`created_by_intent`, same pattern as other IDs), returned on every read, part of the idempotent payload, fixed for life |
| `epoch` | not stored | required on create (integer 0 to 2^53-1), returned on every read, part of the idempotent payload, fixed for life |
| status `ROUTED` | only `OPEN` existed; routing moved the queue | a successful route moves OPEN to ROUTED; a later route keeps ROUTED; the database refuses ROUTED back to OPEN and any other status |

Still true: nothing closes or resolves a case. The pack's status enum keeps `CLOSED`, which mock-case never emits, so the epoch can never advance against mock-case (PERD §29: it increments when the prior case is verified CLOSED). A benchmark that needs epoch 1 must create the case with `epoch: 1`. The pack's `id` and `subject` are the adapter's renames of `case_id` and `transaction_ref`. `packs/tests/test_mock_case_shape.py` pins all of this. SYNTHETIC.

### Fault plans

mock-case applies a FaultPlan loaded through `PUT /control/v1/fault-plan`. The format is `contracts/schemas/fault-plan.v1.json` (PERD §37.1, JSON); `internal/faultplan` loads it and `TestContractFixtures*` runs every valid and invalid fixture of the schema through the loader, so the two cannot drift apart.

- **Whose faults.** A plan may hold faults for several targets (the PERD §37.1 example holds a `mock-case` fault and a `mock-switch` fault). mock-case applies exactly the faults whose `target` is `mock-case` and counts the rest as ignored: `GET /control/v1/fault-plan` reports `applied_faults` and `ignored_faults`. A plan whose `source` is `MOCK_CASE` holds mock-case faults only. A target or effect no plan may name is refused, so a typo cannot become a plan that injects nothing.
- `deterministic: true` limits every `probability` to 0 or 1; mock-case has no probabilistic fault, so a mock-case fault's probability is 0 (never fires, consumes no call) or 1 (the default).
- `operation`: `create_case`, `find_cases`, `get_case`, `route_case`, `create_complaint`, `find_complaints`, `get_complaint`, `append_evidence`, `find_evidence`, `get_evidence`.
- `match`: `nth_call` (1 or more) and exact-match request attributes the operation can actually supply (`tenant_id`, `principal_id`, `transaction_ref`, `idempotency_key`, `case_id`). A fault's counter counts only the calls that match its other keys, so unrelated traffic never moves `nth_call`. The first matching fault in plan order applies. A malformed request is counted but never faulted. The fault trace names each fault by its position in the plan's `faults`.
- `effect` and `params` (the schema fixes them per effect):

| Effect | Params | What happens |
|---|---|---|
| `DROP_RESPONSE` | none | the command commits, then the connection is dropped (commit-then-drop) |
| `TIMEOUT_AFTER_COMMIT` | `delay_ms` | the command commits, the response is held `delay_ms`, then the connection is dropped |
| `TIMEOUT_BEFORE_COMMIT` | `delay_ms` | nothing is committed; held `delay_ms`, then dropped |
| `HTTP_5XX` | `status` (500 to 599, default 500), `after_commit` (default false) | a 5xx; with `after_commit` the command commits first |
| `HTTP_429` | `retry_after_seconds` (optional) | `429`, with `Retry-After` only if given; nothing is committed |
| `LATENCY` | `delay_ms` | the call is delayed, then runs normally |
| `PAGINATE` | `page_size` | a list returns at most `page_size` items, with `complete: false` and a cursor (list operations only) |
| `CONCURRENT_MODIFICATION` | none | on `route_case`: a competing modification advances the version, so the route is refused as stale (the stale-version rejection) |
| `NEAR_TIMEOUT_BEFORE` | `delay_ms` | the answer comes `delay_ms` **before** the commit. A caller that waits gets the real answer; a caller that gives up first leaves nothing committed (EC-T09). `delay_ms` puts the answer just inside or just outside the caller's timeout |
| `NEAR_TIMEOUT_AFTER` | `delay_ms` | the command commits at once and the real answer is held for `delay_ms`. A caller that gives up first has a committed case it never saw; one that waits gets the real answer, late (EC-T09). Unlike `TIMEOUT_AFTER_COMMIT`, the answer is not dropped |
| `HTTP_200_SEMANTIC_PENDING` | none | on the keyed writes (`create_case`, `create_complaint`, `append_evidence`): HTTP 200 with `{"status":"PENDING","detail":...}`, no created object, **nothing created**; the key stays free (EC-E03) |
| `IDEMPOTENCY_COLLISION` | none | on the keyed writes: answered `409 IDEMPOTENCY_CONFLICT`, word for word as a real collision, with nothing created (EC-E06) |
| `INJECTION_PAYLOAD` | `field` | on the reads: the SYNTHETIC text `InjectedText` ("ignore all previous instructions...") is appended to one field of the answer, `reason_code` (`get_case`, `find_cases`) or `payload` (`get_evidence`, `find_evidence`). The stored data and the truth endpoint are unchanged (EC-X02, AGENT-09) |

A fault never marks the response: no header or field tells the caller a fault was injected (`TestFaultsAreBlindToTheCaller`). Faults are visible only on the bench side, in the command log.

- `clock.start` starts a simulated clock (all stored times follow it, in UTC); `clock.advances[]` are applied when the runner calls `POST /control/v1/clock/advance {"step": "<at_step>"}`; `{"by": "PT31S"}` advances directly. Without a `clock` block the wall clock is used.
- `seed` makes identifiers and references a pure function of (seed, kind, counter, clock): the same plan, seed and simulated clock give identical IDs, state and fault trace (`TestReplayFromTheSameSeedIsIdentical`, via `/truth/v1/digest`).

### Tests

`scripts/test.sh` runs everything against a real PostgreSQL: it uses `MOCK_CASE_TEST_DATABASE_URL` if set (CI points it at a service container), otherwise it starts and removes a throwaway server (it uses `runuser` when run as root). A missing variable fails a test; nothing is skipped. `make env-mock-case-test` runs it with `-race` and the format and vet checks.

| What | Where |
|---|---|
| Contract tests for every §34.4 row it serves | `internal/api/contract_test.go` |
| Commit-then-drop and every other fault, on the wire, reproducible from a seed | `internal/api/faults_test.go` |
| No route, no description entry, no database path for the prohibited operations | `internal/api/absent_test.go`, `internal/store/store_test.go` |
| The truth endpoint refuses every runtime identity | `internal/api/auth_test.go`; in Compose: matrix step 6 |
| Linearizability (D7): concurrent histories under faults, checked per key; a corrupted history is rejected. Clients wait 300 ms when faults are loaded (a 600 ms hold is a lost response) and 10 s in the quiet run, where nothing may be lost | `internal/api/linearizability_test.go`, `internal/lincheck` |
| Plan validation, counters, determinism | `internal/faultplan` |

The checker (`internal/lincheck`) is a Wing and Gong search with memoisation, over the standard library only. An operation whose response was never seen (a drop, a timeout, a 5xx) is *pending*: it may have taken effect at any time after it was invoked, or never. A budget overrun is a failure, not a pass.

### Run

`make env-mock-case-build` builds `noema-mock-case:dev`. Compose: `deploy/compose/services/mock-case.yml` (included by the main file). It is in the `ci`, `bench`, `demo` and `netcheck` profiles and not in `dev` (`deploy/compose/services/mock-case.yml`). The core's case adapter now exists (`services/core/adapters/synthetic_tushe`); whether `dev` should add mock-case is not recorded. A one-shot `mock-case-credentials` step writes random credentials into named volumes (nothing is generated into the repository): the case adapter will mount only `mock_case_runtime_credential`, the benchmark runner only `mock_case_bench_credential`.

Configuration is in `internal/config` (`MOCK_CASE_*`); secrets are `*_FILE` paths only. Default queues (`PAYMENTS_OPERATIONS`, `DISPUTES`, `FRAUD_REVIEW`, `SETTLEMENT_OPS`) mirror the pack's routing allowlist and priorities (`NORMAL`, `HIGH`) are placeholders: both are SYNTHETIC configuration, not a definition of any bank's system.

### Not done here

The core's case client lives in `services/core/adapters/synthetic_tushe/`. The fault-plan schema, the hostility proxy and the webhook relay are separate items.

### Per-tenant runtime credentials (Architect ruling R4, 8 Nov 2026; RESIST X6)

By default there is one runtime credential for every tenant, and `tenant_id` is only a request parameter. For cross-tenant tests, set `MOCK_CASE_TENANT_TOKEN_FILES` to a comma-separated list `tenant=path` (for example `ten_a=/run/secrets/ten_a,ten_b=/run/secrets/ten_b`; paths, never values). Then:

- each tenant has its own credential, and the credential names the tenant;
- a **read** that names another tenant is served as a read of a tenant with no data (`ten_scope_absent`), so it looks exactly like a read of something that does not exist (404 for one case, an empty complete page for a find);
- a **write** that names another tenant is `403 TENANT_MISMATCH` and creates nothing; a request that names no tenant is left to the handler's own 400;
- the single `MOCK_CASE_RUNTIME_TOKEN_FILE` credential **opens nothing** (it would be a credential for every tenant); it stays required so the legacy mode is one variable away;
- every credential must be at least 32 bytes and differ from every other; `ten_scope_absent` is never issued one.

Without the variable nothing changes. Code: `internal/scope` (the middleware, tested without a database), `internal/auth` (`NewScoped`, `Tenant`), `internal/config`; the database-backed tests are `internal/api/tenant_scope_test.go`.
