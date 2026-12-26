# services/core/adapters/synthetic_tushe

Date: 2026-12-06 · Status: built clients; testdata holds recorded exchanges

## What this is for

Clients of the synthetic enterprise behind the interfaces in `adapters`. `CaseClient` talks to `mock-case` (create, route, read, evidence, complaint), `StandinClient` reads the Noema-side stand-in for the ledger, switch and destination, and `TusheReader` reads the transition log and event feed. They normalise answers and errors into the shared vocabulary and never retry a write. Everything is SYNTHETIC.

## Tasks and requirements

- ENV-03 – Go adapter interfaces and synthetic_tushe implementations – In progress (blocked=true). ENV-04 – In review (blocked=true). ENV-05 – In progress (blocked=true). EXE-05 – In progress (blocked=true). EVD-05 – Backlog (cited for schema drift). All per tasks.csv.
- SYN-91 appears in code; no row in tasks.csv.
- REQ-ENV-001, REQ-NFR-006, REQ-EXE-007, REQ-ENV-008, REQ-CTX-008, REQ-EXE-006.

## What is done

- `case_lists.go` (the generic list port, EVD-07) and its test. `targets/`: Outcome's two reads of the case system (A1052), a package of its own because Execution imports this one.
- `case_client.go`, `records.go`, `standin_client.go`, `tushe_log_reader.go` and their tests (`case_client_test.go`, `case_client_rawhash_test.go`, `complaint_conditional_test.go`, `corrupted_test.go`, `records_test.go`, `standin_client_test.go`, `standin_recorded_test.go`, `tushe_log_reader_test.go`).
- Data-only `testdata/`: `mock_case_recordings.json`, `corrupted_recordings.json`, `standin_recordings.json`, `standin_faulted_recordings.json` and `tushe_v1_3/`. Recorded exchanges replayed by the tests; provenance is inside the files. No README of its own.

## What is not done

- Any other client of hosted Tushe is paused (see `../README.md`). How an API key is presented and the envelope of each list are parameters, not guessed (asked on noema#690).

## Blockers and constraints

- The runtime credential is read from a file and never logged; no code for the truth or control listeners and never the bench credential (a test checks the source). One request per write, never retried (REQ-EXE-006). May import `platform/{clock,config,telemetry,redaction}` and `internal/contracts` (`doc.go`). No CODEOWNERS line for this folder.

## What it needs

- A running `mock-case` for live tests (CI builds it in `mock-case.yml`); the Tushe documents named in AGENTS.md section 2 item 4 for Tushe behaviour.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| adapters | interfaces implemented here | [services/core/adapters](..) |
| outcome_e2e | real mock-case tests | [services/core/adapters/outcome_e2e](../outcome_e2e) |
| synthetic | the stand-in and mock-case | [synthetic](../../../../synthetic) |
| `mock-case.yml` workflow | target service CI | [.github/workflows/mock-case.yml](../../../../.github/workflows/mock-case.yml) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./adapters/synthetic_tushe/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README (first 76 lines), `doc.go` head, testdata listing.
- Not recorded: the full list of Tushe documents the delta v1.3 reader relies on beyond those named in the old README.

## Earlier notes (kept from earlier sessions)

Clients of the synthetic enterprise behind the interfaces in `adapters` (PERD §64.2). **Built:** `CaseClient`, the client of `mock-case` (REQ-ENV-001, REQ-EXE-007, REQ-ENV-008). **Built since:** `StandinClient` and `TusheReader` (below). **Not built:** the other clients of hosted Tushe (paused; see `../README.md`).

### CaseClient

- Talks to the case listener with the **runtime** credential, read from a file (`NewCaseClient(baseURL, tokenFile, httpClient)`; the content is never logged, returned in an error or sent to another host; redirects are not followed). It has no code for the truth or control listeners and never holds the bench credential; a test fails if such a path appears in the source.
- Sends exactly one request per write and never retries (REQ-EXE-006). A write needs a positive timeout; a read needs a context deadline.
- Classification (PERD §27.1 E10, REQ-EXE-007), raw code kept beside it:

| mock-case answers | Class | Raw code | Note |
|---|---|---|---|
| 201 with a case | `ACK_2XX` | `201` | `ExternalAck` is the case reference |
| 200 replay of the same payload | `ACK_2XX` | `200:REPLAY` | `ExternalAck` is the existing reference |
| 200 `{"status":"PENDING"}`, nothing created | `ACK_2XX` | `200:PENDING` | no reference; Outcome decides (EC-E03) |
| 409 `IDEMPOTENCY_CONFLICT` | `REJECTED_4XX` | `409:IDEMPOTENCY_CONFLICT` | `KeyCollision` is true (EC-E06); never acknowledged |
| 409 `VERSION_MISMATCH` (route) | `VERSION_CONFLICT_409_412` | `409:VERSION_MISMATCH` | `CurrentVersionToken` carries the current token |
| 412 `PRECONDITION_FAILED` (create) | `DUPLICATE_CREATE` | `412:PRECONDITION_FAILED` | the subject already has a case under another key; Execution gives `REJECTED_BY_TARGET`; `ExistingCaseID` and `CurrentVersionToken` name the case that exists; any other 412 is `REJECTED_4XX` |
| 429 | `REJECTED_4XX` | `429:RATE_LIMITED` | `RetryAfter` if sent |
| other 4xx | `REJECTED_4XX` | `<status>:<CODE>` | |
| 5xx | `SERVER_5XX` | `<status>:<CODE>` | committed or not, it is never read as failure |
| timeout, dropped connection, reset, no response | `TIMEOUT`, `NO_RESPONSE`, `CONNECTION_RESET` | same | the write may have happened |
| a 2xx the adapter cannot read | `NO_RESPONSE` | `<status>:UNRECOGNISED` | schema drift is unknown (EVD-05) |
| bad input to the adapter | `ADAPTER_NON_RETRYABLE_DEFECT` | `ADAPTER:INVALID_INPUT` | nothing is sent |

- Reads return a `CaseRecord` with its version token, or a `CasePage` with `Complete`; a transport failure is `UNAVAILABLE`, never `NOT_FOUND`; unknown fields are `MALFORMED`.

### Tests

`case_client_test.go` replays 19 exchanges recorded from the real mock-case (real PostgreSQL, faults from real FaultPlans: `HTTP_200_SEMANTIC_PENDING`, `IDEMPOTENCY_COLLISION`, `HTTP_5XX`, `HTTP_429`, `DROP_RESPONSE`, `TIMEOUT_AFTER_COMMIT`, `PAGINATE`, `CONCURRENT_MODIFICATION`, `INJECTION_PAYLOAD`) in `testdata/mock_case_recordings.json` (provenance inside). Each replay fails if the adapter's request differs from the one the real mock-case accepted. Mutation check: seven deliberate breaks of the adapter were all caught.

### Constraints and open

- SYNTHETIC only; no real credential or data.
- Open: a live CI run against a running mock-case (workflow change); the Execution bridge; complaint and evidence operations.

### Corrupted payloads (ENV-15, REQ-ENV-005 as amended)

`testdata/corrupted_recordings.json` holds 18 exchanges: three operations (get by id, find by key, create) under six corrupted-payload families (truncated body, invalid JSON, wrong `Content-Type`, empty body with a success status, extra field, missing required field). They were made by the real hostility proxy, over a real connection, in front of responses recorded from the real mock-case; nothing is written by hand. `benchmark/hostility_proxy` regenerates the file in memory and fails if the committed copy differs (`NOEMA_RECORD_CORRUPTED=1 go test ./internal/proxy -run TestCorruptedCaseExchanges` re-records it). `TestEveryCorruptedPayloadIsNeverAFactOrASuccess` requires each read to be `MALFORMED` or `UNAVAILABLE` and each write to be an unknown outcome (`NO_RESPONSE`, `201:UNRECOGNISED`, no acknowledgement). A 2xx body is read only when the response declares `application/json`; error statuses keep their classification whatever their `Content-Type`.

### StandinClient (ENV-04/05, 6 Nov 2026)

The client of the Noema-side stand-in (`synthetic/standin`), implementing the read ports `Transactions`, `Ledger`, `Switch` and `Destination` of `adapters/fin.go`. Read-only: no write method, no control path, never the loader's credential (a test reads the source). It holds the runtime token and the principal key (files; they must differ) and mints `X-Principal-Assertion` from the `Scope`'s principal on each call (INV-12); the clock is injected. What the Evidence Layer relies on (noema#174 comment):

| Expectation | Behaviour |
|---|---|
| deadline on every call | no deadline in the context: `ReadInvalid` `ADAPTER:NO_DEADLINE`, nothing sent |
| typed errors | `*adapters.ReadError`: 503, 5xx, 429 (with `RetryAfter`) and transport failures are `UNAVAILABLE` with `RawCode` `TIMEOUT`, `CONNECTION_RESET`, `NO_RESPONSE` or `<status>:<CODE>`; 404 `NOT_FOUND`; 400 `INVALID`; 401/403 `UNAUTHORIZED`; anything else `MALFORMED` |
| `unavailable: true` | `Unavailable` on the read (never an empty answer); the stand-in's `UNAVAILABLE` state strings are not read as states |
| hash of the wire bytes | `Provenance.RawHash` = `sha256:` + SHA-256 of the exact response bytes |
| labels | `data_source: "stand-in"` and `synthetic: true` are required and passed through in `Provenance`; any other label is `MALFORMED` |
| schema drift | unknown fields, wrong `Content-Type`, truncated or trailing data, unknown enum values, a transaction other than the one asked for: `MALFORMED` (UNKNOWN) |
| no pagination | the stand-in has none; an answer with more items than the query's `Limit` is `MALFORMED`, never cut |

Tests: `standin_client_test.go` (the pinned assertion vector of the stand-in README, every status above, the request's credentials and expiry, a missing deadline, a timeout). Four deliberate breaks of the client (label check, hash, limit check, assertion lifetime) were each caught.

### Evidence and complaints (EXE-05, ruling A157)

`CaseClient` also implements `adapters.CaseRecords` (`records.go`): `AppendEvidence` and `LogComplaint` (one keyed POST each, `Idempotency-Key`, never retried), `GetEvidence`, `GetComplaint`, `FindEvidence` and `FindComplaints`. There is no method that changes or deletes a record, moves a clock or closes a case.

- `AppendEvidence` sends the tenant, the exact payload and the SHA-256 of its exact bytes (`sha256:<hex>`), so the target refuses a payload that changed on the way (422 `PAYLOAD_HASH_MISMATCH`, `REJECTED_4XX`).
- A 201 or 200 is `ACK_2XX` only if its body is exactly the record of THIS request: the same tenant, case and idempotency key (and, for evidence, the hash of the payload sent and a payload that matches it). Anything else is `NO_RESPONSE` with `<status>:UNRECOGNISED`: the write may have happened, so it is unknown. `ExternalAck` is the attachment ID or the complaint reference; `200:REPLAY` marks a replay.
- 409 `IDEMPOTENCY_CONFLICT` sets `KeyCollision` (EC-E06); 404 (no such case in the tenant) is `REJECTED_4XX`; 429, 5xx, timeouts and the rest are classified as above.
- A read returns the record with the hash of the bytes received (`RawHash`); a body that is not exactly the record asked for (another tenant, another ID, a payload that does not match its hash, an unknown member) is `MALFORMED`. A page carries the completeness marker: complete has no cursor, incomplete has one, anything else is `MALFORMED`; an empty complete page means none.

Tests: `records_test.go` (the request and every status; wire shapes from `synthetic/mock_case/internal/api/openapi.json`) and `adapters/outcome_e2e/records_test.go` (the same operations against the real mock-case).

### The transition log and the event feed (ENV-05; ruling A310; delta v1.3 section 3)

`TusheReader` (`tushe_log_reader.go`) reads `GET /v1/accounts/{accountId}/payouts/{payoutId}/transitions` and the event feed (`GET /v1/events?after={sequence}&limit={n}`, read forward on `sequence`, never on a timestamp) into the neutral types of `adapters/tushe_log.go`. GET only; no redirect; no retry; the credential from a file, never in an error; every failure is a `*ReadError` (UNAVAILABLE for a timeout or a 5xx, UNAUTHORIZED, NOT_FOUND, and MALFORMED for a body it cannot read, which is UNKNOWN to the caller and never "no rows").

**What it asserts, and what it does not.** The transition row has exactly the members the delta names (`seq`, `lifecycle`, `fromState`, `toState`, `source`, `sourceRef`, `inferred`, `injected`, `reason`, `occurredAt`, `observedAt`, `actor`, `request.{id, idempotencyKey}`); a member it does not name is refused as drift. The sequence of a log must strictly rise and the feed's sequence must rise past its cursor: a repeat or a rewind is MALFORMED. An event needs `id`, `sequence` (a JSON number) and `traceId`; every other member is kept in `Raw`.

**Not in any governing document, so a parameter or left raw, never guessed (asked on noema#690):** how an API key is presented (the caller passes `PresentBearer` or `PresentAPIKeyHeader`; there is no default); the envelope of each list (`ListShapes`: the body is the array, or the array is a member of a named name; no default); the type of each member beyond what the tests pin; what a state means (states are raw strings; none is mapped); whether `fromState` is null on the first row (null reads as an empty string); the audit-events shape (`GET /v1/audit-events` is not read); which transition member is the `traceId` of the two-call join (BO's plan, noema#627). The fixtures in `testdata/tushe_v1_3/` hold only the delta's members and are SYNTHETIC; no part of this has been observed against Tushe.

**Tests:** `tushe_log_reader_test.go`, from `services/core/`: `go test ./adapters/synthetic_tushe/`.
