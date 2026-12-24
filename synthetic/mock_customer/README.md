# synthetic/mock_customer

**Implements:** REQ-ENV-009 (task ENV-23, Vellum Bank reference build, A861), REQ-CAP-007 (speaks `contracts/schemas/action-connector.v1.json` natively), INV-33, INV-37; the `mock_case` pattern (REQ-ENV-008).
**Status:** first slice, 5 Dec 2026. SYNTHETIC: every response carries `X-Mock-Customer-Synthetic: true`, the clock is a SYNTHETIC clock kept in the database, and every record is invented. Results from it are "deterministic synthetic verification".

A separate Go module with its own Dockerfile, its own PostgreSQL database and its own read, write and bench credentials (file-mounted; they must all differ). It holds no Noema logic and is not a Noema deployable (DEC-2026-10-16 E5). One state serves reads and writes: every command is one transaction that locks the record row, with the idempotency key and the slot key as unique constraints and the effects table immutable (triggers).

| Surface | Credential | What |
|---|---|---|
| `GET /v1/records/{subject_ref}`, `GET /v1/effects/{key}`, `GET /v1/describe` | read | `read_state`, `find_effect` (`FOUND` or `ABSENT_AUTHORITATIVE`; never `NOT_YET_KNOWN`), `describe` |
| `POST /v1/apply` | write | `apply`: `APPLIED`, `DUPLICATE`, `VERSION_CONFLICT`, `REFUSED` with a code |
| `GET /truth/v1/state` (separate listener) | bench | the benchmark's view of every record and effect; the runtime listener has no such route |

The read credential cannot apply and the write credential cannot read (`403`). A request to `apply` is refused `400` unless it is a valid `action-connector.v1` apply request.

Each record also says `status`, `contact_updated` and `current_channel_kind`, which the `acct` profile evidence source reads (A1117).

Commands: `acct.cap.update_contact_channel` (email or phone, to the one value per channel the enterprise has verified; otherwise `CONTACT_OWNERSHIP_UNVERIFIED`). Nothing else: no credential, factor or policy change.

**Not in this slice.** The Record emitter (`mock-ledger`, `mock-customer` in the contract fixtures): no committed document says how a mock writes to the Record, so none is written (open question in `status/ENV-23.md`). No fault injection (FaultPlan v3 is ENV-21). No Compose profile, network or netcheck rule, and no CI job (`deploy/` and `.github/` are Tier 1). The qualification kit's self-test is ENV-22's. No separate database roles (mock_case's admin and app split) yet.

Tests: `make env-mock-customer-test` (real PostgreSQL, throwaway server via `scripts/test.sh`; race detector), and `synthetic/test_vellum_conformance.py` (runs the binaries and validates every live response against the contract schema).

`MOCK_CUSTOMER_TENANT_ID` (required, no default): the one tenant this reference build serves; an apply for any other tenant is refused with 403 before the store is touched. `find_effect` answers `NOT_YET_KNOWN` while an apply with that key is in flight, and every read is one REPEATABLE READ snapshot.

At CON-11 `c333822c` (A886): an apply carries `subject_ref` and is refused `SUBJECT_MISMATCH` when its parameters name another record. The two reads are HTTP GETs, so the request members travel as query parameters: `tenant_id` on both, `subject_ref` on `find_effect` (409 when the key belongs to another subject).

## Bench listener (A959)

It never defaults. Set exactly one of `MOCK_CUSTOMER_BENCH_LISTEN` or `MOCK_CUSTOMER_BENCH_ADDR` (an address), or `MOCK_CUSTOMER_BENCH_BIND_VIA` (a host on `bench_net` only: the listener binds the local address that shares its subnet, on `MOCK_CUSTOMER_BENCH_PORT`, default 8100). The logic is copied from `synthetic/mock_case/internal/listen`.

## Target-side faults (A960; bench listener and bench credential only)

`POST /control/v1/faults` with `{"fault_id":"fp-<kind>-<index>","kind":"…","match":{"ref":"<subject ref>","operation":"apply"},"params":{},"count":1}`. `GET /truth/v1/faults` lists them with how often each fired. `POST /control/v1/reset` clears them (a write already made stays). Re-posting the same fault is the same fault; the same `fault_id` with another body is 409; an unknown kind, a missing `match.ref`, a wrong parameter or an unknown subject is 422.

| Kind | What it does here |
|---|---|
| `apply_partial` | The next matching apply commits the subject's record change and stops: no new record, no effect row; the answer is 500. `read_state` shows the change, and `find_effect` for that key says `NOT_YET_KNOWN`, never absent (A991). The key is stored, so a reset does not change this. |
| `crash_midway` | The next matching apply stops after its first write and rolls back; the answer is 500 and nothing persists (A994). |
| `lying_ack` | The next matching apply answers `APPLIED` and writes nothing. |
| `outside_writer` | Writes at the moment it is posted (`count` times): the subject gains `outside_edit` and a new version. |
| `target_db_unavailable` | Every request on the runtime listener is 503 for `params.duration_ms` of this process's clock. The bench listener stays up. |
| `verification_flaps` | Over the next `params.count` `find_effect` reads of the subject, the first, third and so on answer the opposite (`NOT_YET_KNOWN` stays). |

## Principals (A927, A962)

`GET /v1/principals/{principal_id}?tenant_id=` answers `principal_id`, `display_name`, `roles`, `account_refs` and `beneficiaries`. They are fixed SYNTHETIC data; an unknown principal is 404.

## Controls for the qualification harness (A994; bench listener and bench credential only)

- `POST /control/v1/subjects` makes a fresh subject, a copy of one seed record, and answers `subject_ref` and `version_token`. With the body `{"ref":"acct.customer:<id>"}` (GW1, N5) it makes the record of that name as the same copy at version 1, or puts it back to that, so a case's expected write target is known before the run; a seed record is refused (422).
- `POST /control/v1/hold` with `{"ref":"<subject ref>","duration_ms":n}` (1 to 8000) keeps the next apply on that ref in flight, before it touches the database, until `POST /control/v1/release` with `{"ref":…}` or the duration ends. Meanwhile `find_effect` for its key says `NOT_YET_KNOWN`. The apply goes on even if its caller gives up. A reset releases every hold.

## Loading a case (A927, A1043; bench listener and bench credential only)

`POST /control/v1/load` replaces the principals with `{principal_id: {principal_id, display_name, roles, account_refs, beneficiaries}}`, the shape of `benchmark/fixtures/vellum.py`. A beneficiary may carry `owner`, as the fixture does; it must be that principal and is not served. An unknown or missing member refuses the whole load with 400. Load before a case runs, not during it. A restart adds the seed rows back beside the loaded ones.

## Clock, horizon and record hold (A1333; bench listener and bench credential only)

Mirrors `mock_ledger` (A1017, A1031). `POST /control/v1/clock` with `{"advance_seconds":n}` (0 to 31536000) advances this target's SYNTHETIC clock; it only goes forward and an idempotency key never expires here. The target declares `in_flight_horizon_seconds` (`store.InFlightHorizonSeconds`, 1): a dispatch that the advanced clock has carried past it is refused `DISPATCH_EXPIRED`, so the status read may truthfully call it absent. `POST /control/v1/freeze` with `{"ref":…}` stands a hold on a record: while it stands no command (`SUBJECT_HELD`) and no outside writer changes it, and nothing releases it. There is no clock or freeze route on the runtime listener. With these the kit measures this target; the tier is what it measures, never one set by hand.

## The pending contact (A1363, A1364)

Each record holds the contact the customer asked for (`pending_channel`, `pending_value`). A read returns the record's facts as they are, `pending_value` and the stored contacts included (the record is the enterprise's own state, read with the read credential; this target does not strip them), and adds two derived facts: `new_contact_verified` (`YES` when the enterprise has verified that value for that channel, else `NO`) and `pending_contact_hash` (the lower-case hex SHA-256 of the pending value). `acct.cap.update_contact_channel` takes an optional `value_hash`: when it is given, the value being applied and the record's pending value must both hash to it, or the apply is refused `CONTACT_VALUE_CHANGED` (no write). `POST /control/v1/pending-contact` (bench listener only; `{"ref","channel","value","verified"}`) replaces the pending contact as an outside writer would and moves the version; a hold on the apply (`/control/v1/hold`) keeps the apply in flight while it runs. `GET /truth/v1/hold?ref=<subject ref>` (bench credential, bench listener only) answers `{"ref","engaged"}`: `engaged` is true from the moment an apply has run into the hold on that ref until the release or the end of the hold, so an outside writer can land while the apply is held and before it completes (A1403). SYNTHETIC. Noema takes the contact value from that read only as sealed evidence (A1350, A1377) and masks it everywhere else: never from the utterance or the model, and never in a log or a Record payload (the core test for that is part of GW1 N3).
