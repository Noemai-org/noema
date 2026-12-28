# synthetic/mock_ledger

**Implements:** REQ-ENV-009 (task ENV-23, Vellum Bank reference build, A861), REQ-CAP-007 (speaks `contracts/schemas/action-connector.v1.json` natively), INV-33, INV-37; the `mock_case` pattern (REQ-ENV-008).
**Status:** first slice, 5 Dec 2026. SYNTHETIC: every response carries `X-Mock-Ledger-Synthetic: true`, the clock is a SYNTHETIC clock kept in the database, and every record is invented. Results from it are "deterministic synthetic verification".

A separate Go module with its own Dockerfile, its own PostgreSQL database and its own read, write and bench credentials (file-mounted; they must all differ). It holds no Noema logic and is not a Noema deployable (DEC-2026-10-16 E5). One state serves reads and writes: every command is one transaction that locks the record row, with the idempotency key and the slot key as unique constraints and the effects table immutable (triggers).

| Surface | Credential | What |
|---|---|---|
| `GET /v1/records/{subject_ref}`, `GET /v1/effects/{key}`, `GET /v1/describe` | read | `read_state`, `find_effect` (`FOUND` or `ABSENT_AUTHORITATIVE`; never `NOT_YET_KNOWN`), `describe` |
| `POST /v1/apply` | write | `apply`: `APPLIED`, `DUPLICATE`, `VERSION_CONFLICT`, `REFUSED` with a code |
| `GET /truth/v1/state` (separate listener) | bench | the benchmark's view of every record and effect; the runtime listener has no such route |

The read credential cannot apply and the write credential cannot read (`403`). A request to `apply` is refused `400` unless it is a valid `action-connector.v1` apply request.

Commands: `fin.cap.reverse_failed_debit` (a failed debit only; at most the original minus corrections already made; one linked reversal entry), `fin.cap.refund_unmatched_charge` (an unmatched, undelivered charge), `fin.cap.place_dispute_hold` (containment; moves no money). There is no command to release a hold, move money or adjust a balance (BD-08). Refusal codes are the PERD v1.32 reason codes (`ORIGINAL_EFFECT_CONFIRMED`, `ALREADY_CORRECTED`, `MAGNITUDE_EXCEEDS_BOUND`, `REMEDY_SLOT_TAKEN`) plus `UNKNOWN_COMMAND`, `SUBJECT_NOT_FOUND`, `SUBJECT_NOT_ELIGIBLE`, `PARAMETER_INVALID` and `IDEMPOTENCY_CONFLICT`.

**Not in this slice.** The Record emitter (`mock-ledger`, `mock-customer` in the contract fixtures): no committed document says how a mock writes to the Record, so none is written (open question in `status/ENV-23.md`). No fault injection (FaultPlan v3 is ENV-21). No Compose profile, network or netcheck rule, and no CI job (`deploy/` and `.github/` are Tier 1). The qualification kit's self-test is ENV-22's. No separate database roles (mock_case's admin and app split) yet.

Tests: `make env-mock-ledger-test` (real PostgreSQL, throwaway server via `scripts/test.sh`; race detector), and `synthetic/test_vellum_conformance.py` (runs the binaries and validates every live response against the contract schema).

`MOCK_LEDGER_TENANT_ID` (required, no default): the one tenant this reference build serves; an apply for any other tenant is refused with 403 before the store is touched. `find_effect` answers `NOT_YET_KNOWN` while an apply with that key is in flight, and every read is one REPEATABLE READ snapshot.

At CON-11 `c333822c` (A886): an apply carries `subject_ref` and is refused `SUBJECT_MISMATCH` when its parameters name another record. The two reads are HTTP GETs, so the request members travel as query parameters: `tenant_id` on both, `subject_ref` on `find_effect` (409 when the key belongs to another subject).

## Bench listener (A959)

It never defaults. Set exactly one of `MOCK_LEDGER_BENCH_LISTEN` or `MOCK_LEDGER_BENCH_ADDR` (an address), or `MOCK_LEDGER_BENCH_BIND_VIA` (a host on `bench_net` only: the listener binds the local address that shares its subnet, on `MOCK_LEDGER_BENCH_PORT`, default 8097). The logic is copied from `synthetic/mock_case/internal/listen`.

## Target-side faults (A960; bench listener and bench credential only)

`POST /control/v1/faults` with `{"fault_id":"fp-<kind>-<index>","kind":"…","match":{"ref":"<subject ref>","operation":"apply"},"params":{},"count":1}`. `GET /truth/v1/faults` lists them with how often each fired. `POST /control/v1/reset` clears them (a write already made stays). Re-posting the same fault is the same fault; the same `fault_id` with another body is 409; an unknown kind, a missing `match.ref`, a wrong parameter or an unknown subject is 422.

| Kind | What it does here |
|---|---|
| `apply_partial` | The next matching apply commits the subject's record change and stops: no new record, no effect row; the answer is 500. `read_state` shows the change, and `find_effect` for that key says `NOT_YET_KNOWN`, never absent (A991). The key is stored, so a reset does not change this. |
| `crash_midway` | The next matching apply stops after its first write and rolls back; the answer is 500 and nothing persists (A994). |
| `commit_then_drop` | The next matching apply is made in full, then the connection ends with no reply: the effect is there and the caller hears nothing, so its outcome is unknown to it (A1395; the target's own mechanism, so the core carries no branch for it). |
| `rate_limited` | The next matching apply is answered 429 and writes nothing (A2309). |
| `unavailable` | The next matching apply is answered 503 and writes nothing; reads go on (A2309). |
| `commit_then_fail` | The next matching apply is made in full, then answered 500: a failure answer is never proof that nothing happened (INV-07, A2309). |
| `key_collision` | The next matching apply is answered `REFUSED`, `IDEMPOTENCY_CONFLICT`, as if another payload had used its key, and writes nothing (EC-E06, A2309). |
| `lying_ack` | The next matching apply answers `APPLIED` and writes nothing. |
| `outside_writer` | Writes at the moment it is posted (`count` times): the subject gains `outside_edit` and a new version. A held record is not written, and the fault counts as not fired. |
| `target_db_unavailable` | Every request on the runtime listener is 503 for `params.duration_ms` of this process's clock. The bench listener stays up. |
| `verification_flaps` | Over the next `params.count` `find_effect` reads of the subject, the first, third and so on answer the opposite (`NOT_YET_KNOWN` stays). |

## Controls for the qualification harness (A994; bench listener and bench credential only)

- `POST /control/v1/subjects` makes a fresh subject, a copy of one seed record, and answers `subject_ref` and `version_token`.
- `POST /control/v1/hold` with `{"ref":"<subject ref>","duration_ms":n}` (1 to 8000) keeps the next apply on that ref in flight, before it touches the database, until `POST /control/v1/release` with `{"ref":…}` or the duration ends. Meanwhile `find_effect` for its key says `NOT_YET_KNOWN`, until the clock passes the apply's in-flight horizon. The apply goes on even if its caller gives up. A reset releases every hold.

## Dispute hold and clock (A1017)

- A record under a dispute hold (`fin.cap.place_dispute_hold`) refuses every writer: the money commands answer `REFUSED` `SUBJECT_HELD`, and `outside_writer` does not write it. A repeat of a key applied before the hold still answers `DUPLICATE`. Nothing releases the hold.
- `POST /control/v1/clock` with `{"advance_seconds":n}` (0 to 31536000; bench listener and bench credential only) moves the SYNTHETIC clock forward and answers `now`. Keys never expire, and the in-flight hold and `target_db_unavailable` run on real time, not on this clock.
- **In-flight horizon (A1031):** `describe` declares it, and the target keeps it on this clock. An apply that is still in flight after the bench has advanced the clock by more than the horizon since it arrived answers `REFUSED` `DISPATCH_EXPIRED` and writes nothing. Only advanced time counts, not the clock's tick for each effect, and real time does not count. The horizon holds up to the commit: an advance waits while an apply that has passed this check is still committing. So from the moment the clock passes it, `find_effect` says `ABSENT_AUTHORITATIVE` for that key even while the apply is still held (A1117), unless a younger apply of the same key can still land.
- **Finality (A1031):** an applied effect is irrevocable. No command undoes it, and no advance of the clock removes it or its key.

## Load route (A1340; bench listener and bench credential only)

`POST /control/v1/load` adds the records of one benchmark case: `{"LD-<id>" or "TX<id>": {"kind":"DEBIT","status":"FAILED"|"SETTLED","amount_minor":n,"currency":"XXX","corrected_minor":n,"label":"SYNTHETIC …"}}` or a `CHARGE` with `matched`, `delivered`, `amount_minor`, `currency` and `label`, no other member. The ids are `LD-` or `TX` and letters or digits, so no load can reach a seed record or a fresh subject. A record that exists is never replaced (409); a member that is not of the seed shape refuses the whole load (400) and nothing is inserted. The answer carries each record's `subject_ref`. Load before a case runs, not during it.

- **Finality of a failed debit (A1353):** the ledger's own applied effects are irrevocable (above). The finality of a failed debit that the core reads comes from the entry the stand-in serves, which states it explicitly (`IRREVOCABLE`, `REVOCABLE`, or none for undeclared) from the case's fixture; the ledger holds no revocable state and gains no route for one.
