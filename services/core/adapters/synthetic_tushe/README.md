# services/core/adapters/synthetic_tushe

Date: 2026-12-26 · Status: built clients; testdata holds recorded exchanges

## What this is for

Clients of the synthetic enterprise behind the interfaces in `adapters`. `StandinClient` reads the Noema-side stand-in for the ledger, switch and destination, and `TusheReader` reads the transition log and event feed. They normalise answers and errors into the shared vocabulary. They only read. Everything is SYNTHETIC. The case system, its client and everything only it used left on 26 Dec 2026 (rulings A2309, A2310).

## Tasks and requirements

- ENV-03 – Go adapter interfaces and synthetic_tushe implementations – In progress (blocked=true). ENV-04 – In review (blocked=true). ENV-05 – In progress (blocked=true). EXE-05 – In progress (blocked=true). EVD-05 – Backlog (cited for schema drift). All per tasks.csv.
- SYN-91 appears in code; no row in tasks.csv.
- REQ-ENV-001, REQ-NFR-006, REQ-EXE-007, REQ-ENV-008, REQ-CTX-008, REQ-EXE-006.

## What is done

- `standin_client.go`, `tushe_log_reader.go` and their tests (`standin_client_test.go`, `standin_recorded_test.go`, `tushe_log_reader_test.go`).
- Data-only `testdata/`: `standin_recordings.json`, `standin_faulted_recordings.json` and `tushe_v1_3/`. Recorded exchanges replayed by the tests; provenance is inside the files. No README of its own.

## What is not done

- Any other client of hosted Tushe is paused (see `../README.md`). How an API key is presented and the envelope of each list are parameters, not guessed (asked on noema#690).

## Blockers and constraints

- The runtime credential is read from a file and never logged; no code for the truth or control listeners and never the bench credential (a test checks the source). May import `platform/{clock,config,telemetry,redaction}` and `internal/contracts` (`doc.go`). No CODEOWNERS line for this folder.

## What it needs

- The Tushe documents named in AGENTS.md section 2 item 4 for Tushe behaviour.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| adapters | interfaces implemented here | [services/core/adapters](..) |
| synthetic | the stand-in | [synthetic](../../../../synthetic) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./adapters/synthetic_tushe/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: old README (first 76 lines), `doc.go` head, testdata listing.
- Not recorded: the full list of Tushe documents the delta v1.3 reader relies on beyond those named in the old README.

## Earlier notes (kept from earlier sessions)

Clients of the synthetic enterprise behind the interfaces in `adapters` (PERD §64.2). **Built:** `StandinClient` and `TusheReader` (below). **Not built:** the other clients of hosted Tushe (paused; see `../README.md`).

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

### The transition log and the event feed (ENV-05; ruling A310; delta v1.3 section 3)

`TusheReader` (`tushe_log_reader.go`) reads `GET /v1/accounts/{accountId}/payouts/{payoutId}/transitions` and the event feed (`GET /v1/events?after={sequence}&limit={n}`, read forward on `sequence`, never on a timestamp) into the neutral types of `adapters/tushe_log.go`. GET only; no redirect; no retry; the credential from a file, never in an error; every failure is a `*ReadError` (UNAVAILABLE for a timeout or a 5xx, UNAUTHORIZED, NOT_FOUND, and MALFORMED for a body it cannot read, which is UNKNOWN to the caller and never "no rows").

**What it asserts, and what it does not.** The transition row has exactly the members the delta names (`seq`, `lifecycle`, `fromState`, `toState`, `source`, `sourceRef`, `inferred`, `injected`, `reason`, `occurredAt`, `observedAt`, `actor`, `request.{id, idempotencyKey}`); a member it does not name is refused as drift. The sequence of a log must strictly rise and the feed's sequence must rise past its cursor: a repeat or a rewind is MALFORMED. An event needs `id`, `sequence` (a JSON number) and `traceId`; every other member is kept in `Raw`.

**Not in any governing document, so a parameter or left raw, never guessed (asked on noema#690):** how an API key is presented (the caller passes `PresentBearer` or `PresentAPIKeyHeader`; there is no default); the envelope of each list (`ListShapes`: the body is the array, or the array is a member of a named name; no default); the type of each member beyond what the tests pin; what a state means (states are raw strings; none is mapped); whether `fromState` is null on the first row (null reads as an empty string); the audit-events shape (`GET /v1/audit-events` is not read); which transition member is the `traceId` of the two-call join (BO's plan, noema#627). The fixtures in `testdata/tushe_v1_3/` hold only the delta's members and are SYNTHETIC; no part of this has been observed against Tushe.

**Tests:** `tushe_log_reader_test.go`, from `services/core/`: `go test ./adapters/synthetic_tushe/`.
