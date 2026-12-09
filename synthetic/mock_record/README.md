# synthetic/mock_record

**Implements:** REQ-ENV-013 (task ENV-25, rulings A861 and A862; [REC] in the PERD), REQ-CAP-007 (speaks `contracts/schemas/action-connector.v1.json` natively), INV-14, INV-22, INV-33, INV-37; the pattern of `synthetic/mock_case` (REQ-ENV-008).
**Built by:** the Benchmark Owner.
**Status:** first slice, 5 Dec 2026. SYNTHETIC: every response carries `X-Mock-Record-Synthetic: true`, the clock is a SYNTHETIC clock kept in the database, and every record is invented. Results from it are "deterministic synthetic verification". It has not been run by the qualification kit.

The Vellum Communications record service: subscriber and bundle records, and one billing re-credit, for the `tel` pack's cases. A separate Go module with its own Dockerfile, its own PostgreSQL database and its own read, write and bench credentials (file-mounted; they must all differ). It imports nothing from `services/` and is not a Noema deployable (DEC-2026-10-16 E5). No telecom term enters core (INV-14).

## Routes

| Surface | Credential | What |
|---|---|---|
| `GET /v1/records/{subject_ref}` | read | `read_state`. `subject_ref` is `tel.subscriber:<id>` or `tel.bundle:<id>`; a record is found only under its own kind |
| `GET /v1/effects/{key}?subject_ref=` | read | `find_effect`: `FOUND`, `ABSENT_AUTHORITATIVE`, or `NOT_YET_KNOWN` while an apply of that key is still running. No or a malformed `subject_ref` is `400`; a key whose effect is on another subject is `409`, never found or absent |
| `GET /v1/describe` | read | `describe` |
| `POST /v1/apply` | write | `apply`: `APPLIED`, `DUPLICATE`, `VERSION_CONFLICT`, `REFUSED` with a code. Anything but a valid apply request is `400` |
| `GET /healthz` | none | liveness |
| `GET /truth/v1/state` (truth listener) | bench | every record and effect, for the benchmark |

The read credential cannot apply and the write credential cannot read: any token but the route's own is answered `401`. An `apply` for a tenant other than `MOCK_RECORD_TENANT_ID` is answered `403` and writes nothing.

## The two listeners

The runtime listener (`MOCK_RECORD_ADDR`, `:8108`) has no truth route. The truth listener (port 8109) must be reachable on `bench_net` only: Compose binds it beside `vellum-anchor` (`MOCK_RECORD_BENCH_BIND_VIA`). With an address setting instead, when the address names no host, it is bound to the one local address that shares a subnet with the service's own database, which is on `bench_net` only. If that cannot be decided, the service does not start. An address that names a host is used as it is.

## The one command

`tel.cap.recredit_bundle_charge` (**provisional ID**: no committed `tel` pack declares a write command). Parameters, exactly: `subject` (the bundle ID), `amount_minor` (a positive integer, at most the charge) and `currency` (the charge's).

| Refusal code | When |
|---|---|
| `SUBJECT_MISMATCH` | `subject_ref` is not `tel.bundle:<params.subject>` (A886); checked first, before the store or any fault |
| `UNKNOWN_COMMAND` | any other command |
| `SUBJECT_NOT_FOUND` | no such record |
| `SUBJECT_NOT_ELIGIBLE` | not a bundle, or its provisioning is not `FAILED` or `PROVISIONED` (a `PENDING` one may still succeed) |
| `ORIGINAL_EFFECT_CONFIRMED` | the bundle was provisioned |
| `REMEDY_SLOT_TAKEN` | the slot key already has an effect |
| `ALREADY_CORRECTED` | the bundle was already re-credited (one re-credit per original, even a part amount) |
| `PARAMETER_INVALID` | amount, currency or parameter set wrong |
| `MAGNITUDE_EXCEEDS_BOUND` | more than the charge |
| `IDEMPOTENCY_CONFLICT` | the key was used with another tenant, command, parameters or slot key |

A re-credit marks the record only. There is no balance, no transfer and no other write (BD-08).

Seeded records: `SUB-4001`; bundles `BND-3001` and `BND-3004` (`FAILED`), `BND-3002` (`PROVISIONED`), `BND-3003` (`PENDING`).

## Faults (A926, A937, A960)

The route is the one IL specified on noema#1198, on the bench listener with the bench credential only (the runtime listener answers 404):
`POST /control/v1/faults` with `{"fault_id","kind","match":{"ref","operation"},"params":{},"count"}` answers `{"fault_id"}`; the same id and body is the same fault, the same id with another body is 409. `GET /truth/v1/faults` lists the faults and how often each `fired`; `POST /control/v1/reset` clears them (data is kept). The six proxy kinds, any other name, a missing `match.ref` or wrong params are 422. `match.ref` is a record (`tel.bundle:BND-3001`); the status-read kinds also take an idempotency key.

| Kind | Observable effect |
|---|---|
| `apply_partial` | the next matching `apply` commits the record's re-credit, writes no effect and answers 500; the partial state stays readable |
| `lying_ack` | the next matching `apply` answers APPLIED and writes nothing |
| `outside_writer` | at the post, a write on the record: its version moves, `outside_edit` is set, no effect explains it |
| `target_db_unavailable` (`duration_ms`) | every runtime request answers 503 for that long on the process's own clock, then recovers |
| `verification_flaps` (`count`) | of the next `count` matching `find_effect` reads, the first, third and so on answer the opposite |
| `status_lag` (`delay_ms`) | a matching `find_effect` answers NOT_YET_KNOWN until `delay_ms` after the key was first asked about |
| `contradictory_settlement` | every other `read_state` of the record answers as if nothing was corrected |

IL's table lists the last two for the payment rail; A937 has this target produce them too, on the same route.

## Kit controls (A994)

Bench listener and bench credential only; not fault kinds. All are `POST`.

| Route | Effect |
|---|---|
| `/control/v1/subjects` `{}` | adds a fresh bundle whose provisioning failed; answers `ref` and `version_token` |
| `/control/v1/hold` `{"ref","duration_ms"}` | the next `apply` on the record waits, with nothing written and `find_effect` answering NOT_YET_KNOWN, until release or `duration_ms` (1 to 4000, the default; it must end inside the request deadline) |
| `/control/v1/release` `{}` | releases held applies and drops unused holds; answers `released` |
| `/control/v1/fail-midway` `{"ref"}` | the next `apply` on the record fails after its first write and rolls back: 500, nothing persists |

`/control/v1/reset` clears these too. Subjects stay: records are never deleted.

## The clock and the in-flight horizon (A1017, A1031)

`POST /control/v1/clock` `{"advance_seconds"}` (a whole number from 0 to 31536000) moves the SYNTHETIC clock forward and answers `{"now"}`; anything else is 422. Same shape as `mock_ledger`. Bench listener and bench credential only (the runtime listener answers 404); not a fault kind, and `reset` does not move the clock back.

- **Horizon: 10 seconds.** Declared in `describe` as `in_flight_horizon_seconds`, from `store.InFlightHorizonSeconds` (`internal/store/clock.go`). It is this target's value, not Noema's. Only time the bench advances after an `apply` arrived counts; advances add up. The same number bounds a request in real time (5 s to read it, 5 s to run it).
- An `apply` still in flight when the clock has advanced by **more than** 10 is dropped: it answers `REFUSED` `DISPATCH_EXPIRED` and writes nothing, an `apply_partial` one included. The clock call answers only after it has rolled back, so `find_effect` then says `ABSENT_AUTHORITATIVE` and `release` counts nothing. At exactly 10 it is still `NOT_YET_KNOWN` and lands on release.
- The check and the commit are one step against the clock, so a release or the hold's timer racing an advance ends as landed or dropped, never as absent first and landed later.
- Keys never expire, so a landed effect stays `FOUND` and a dropped dispatch stays absent however far the clock goes. A new dispatch of the same key may apply.
- Differs from `mock_ledger`: there a held dispatch past the horizon reads `NOT_YET_KNOWN` until it is released or its hold ends; here the advance itself drops it, which is what the kit's horizon probe (noema#1433) watches for.
- For a kit adapter: after `hold`, send the `apply` and wait for `find_effect` to say `NOT_YET_KNOWN` before advancing; after `release`, wait for the `apply` answer before reading. The hold ends by itself after at most 4000 ms of real time, and the dispatch then lands.
- The count of advanced time is kept in the process: a restart drops every dispatch in flight with it.

## Settings

`MOCK_RECORD_READ_CREDENTIAL_FILE`, `MOCK_RECORD_WRITE_CREDENTIAL_FILE`, `MOCK_RECORD_BENCH_CREDENTIAL_FILE`, `MOCK_RECORD_DSN_FILE` (all files), `MOCK_RECORD_ADDR` and the settings below. Compose: `deploy/compose/services/mock-record.yml` (profile `vellum`).

`MOCK_RECORD_TENANT_ID` is required. The truth listener needs exactly one of `MOCK_RECORD_BENCH_BIND_VIA` (a host on bench_net only; port `MOCK_RECORD_BENCH_PORT`, 8109), `MOCK_RECORD_BENCH_ADDR` or `MOCK_RECORD_BENCH_LISTEN`; without one the service does not start (A959).

## Tests

- `make env-mock-record-test`: format, vet and the Go tests with the race detector against a real PostgreSQL (`scripts/test.sh`, or set `MOCK_RECORD_TEST_DATABASE_URL`).
- `python3 -I synthetic/mock_record/scripts/test_record_conformance.py`: runs the binary and validates live responses against the contract schema.
- `python3 -m unittest benchmark.environment.test_mock_record`: layout, credentials and the guards (needs the Docker CLI for `compose config`).

The `vellum` job runs the Go tests (without the race detector). No CI job runs the conformance test.

## Not in this slice

No fault injection (FaultPlan v3 acts from outside, ENV-21). No Record emitter (A876). No qualification run or record. No `tel` pack data. No per-tenant records: the tenant is checked for form and bound to the idempotency key only. No `tenant_id` on the two reads, which the contract's requests carry (`mock_ledger` takes it as a query parameter). No health check in the image.
