# synthetic/mock_record

**Implements:** REQ-ENV-013 (task ENV-25, rulings A861 and A862; [REC] in the PERD), REQ-CAP-007 (speaks `contracts/schemas/action-connector.v1.json` natively), INV-14, INV-22, INV-33, INV-37; the pattern of `synthetic/mock_case` (REQ-ENV-008).
**Built by:** the Benchmark Owner.
**Status:** first slice, 5 Dec 2026. SYNTHETIC: every response carries `X-Mock-Record-Synthetic: true`, the clock is a SYNTHETIC clock kept in the database, and every record is invented. Results from it are "deterministic synthetic verification". It has not been run by the qualification kit.

The Vellum Communications record service: subscriber and bundle records, and one billing re-credit, for the `tel` pack's cases. A separate Go module with its own Dockerfile, its own PostgreSQL database and its own read, write and bench credentials (file-mounted; they must all differ). It imports nothing from `services/` and is not a Noema deployable (DEC-2026-10-16 E5). No telecom term enters core (INV-14).

## Routes

| Surface | Credential | What |
|---|---|---|
| `GET /v1/records/{subject_ref}` | read | `read_state`. `subject_ref` is `tel.subscriber:<id>` or `tel.bundle:<id>`; a record is found only under its own kind |
| `GET /v1/effects/{key}` | read | `find_effect`: `FOUND`, `ABSENT_AUTHORITATIVE`, or `NOT_YET_KNOWN` while an apply of that key is still running |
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

## Faults (A926, A937)

The bench listener also serves `/truth/v1/faults` (bench credential only; the runtime listener answers 404). `PUT {"faults":[{"kind":K,"params":{}}]}` replaces the armed set, `GET` lists it, `DELETE` clears it. Nothing is armed at start.
The target produces seven kinds; the six the hostility proxy produces (`commit_then_drop`, `refuse_before_commit`, `duplicate_command`, `late_original_success`, `stale_read`, `reorder_events`), any other name and any wrong params are refused with 422 and arm nothing.

| Kind | Observable effect |
|---|---|
| `apply_partial` | `apply` answers APPLIED and the effect is written, but the record keeps its facts and version |
| `lying_ack` | `apply` answers APPLIED and writes nothing |
| `outside_writer` (`subject`) | at arming, a second writer edits the record: its version moves, `outside_edit` is set, no effect explains it |
| `status_lag` (`delay_ms`) | `find_effect` answers NOT_YET_KNOWN until `delay_ms` after the key was first asked about |
| `target_db_unavailable` | the runtime routes answer 503 after the credential check; the bench view stays up |
| `contradictory_settlement` | every other `read_state` answers as if nothing was corrected |
| `verification_flaps` | every other `find_effect` answers the opposite of FOUND or ABSENT_AUTHORITATIVE |

## Settings

`MOCK_RECORD_READ_CREDENTIAL_FILE`, `MOCK_RECORD_WRITE_CREDENTIAL_FILE`, `MOCK_RECORD_BENCH_CREDENTIAL_FILE`, `MOCK_RECORD_DSN_FILE` (all files), `MOCK_RECORD_ADDR` and the settings below. Compose: `deploy/compose/services/mock-record.yml` (profile `vellum`).

`MOCK_RECORD_TENANT_ID` is required. The truth listener needs exactly one of `MOCK_RECORD_BENCH_BIND_VIA` (a host on bench_net only; port `MOCK_RECORD_BENCH_PORT`, 8109), `MOCK_RECORD_BENCH_ADDR` or `MOCK_RECORD_BENCH_LISTEN`; without one the service does not start (A959).

## Tests

- `make env-mock-record-test`: format, vet and the Go tests with the race detector against a real PostgreSQL (`scripts/test.sh`, or set `MOCK_RECORD_TEST_DATABASE_URL`).
- `python3 -I synthetic/test_record_conformance.py`: runs the binary and validates live responses against the contract schema.
- `python3 -m unittest benchmark.environment.test_mock_record`: layout, credentials and the guards (needs the Docker CLI for `compose config`).

No CI job runs the Go tests or the conformance test yet.

## Not in this slice

No fault injection (FaultPlan v3 acts from outside, ENV-21). No Record emitter (A876). No qualification run or record. No `tel` pack data. No per-tenant records: the tenant is checked for form and bound to the idempotency key only. No `subject_ref` on `find_effect` and `apply` (A886 is not in the contract yet). No health check in the image.
