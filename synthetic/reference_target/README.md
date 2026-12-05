# synthetic/reference_target

**Implements:** REQ-ENV-009 (task ENV-23), REQ-CAP-007 (it speaks `contracts/schemas/action-connector.v1.json` natively), INV-37, INV-38.
**Status:** first slice, 5 Dec 2026. SYNTHETIC: every response carries `X-Reference-Target-Synthetic: true`, the clock is a SYNTHETIC clock that advances one second per reading, and the three seed records are invented.

A generic versioned-record service, built outside the core (Go standard library only, its own module and Dockerfile). It holds no money and no industry term. It is the connector reference, the qualification kit's self-test target, the `tel` conformance target and the dated fallback (FD-6a) if Tushe does not deliver the write substrate.

| Route | Credential | Operation |
|---|---|---|
| `GET /v1/records/{subject_ref}` | read | `read_state` (`ref.record:R-1001`) |
| `GET /v1/effects/{idempotency_key}` | read | `find_effect`: `FOUND`, or `ABSENT_AUTHORITATIVE` (the target is synchronous and read-your-writes, so an unknown key is absent at once); it never says `NOT_YET_KNOWN` |
| `GET /v1/describe` | read | `describe`: the target's own declaration (atomic, 2-day dedup window, 1 s in-flight horizon, read-your-writes) |
| `POST /v1/apply` | write | `apply` of `ref.cap.set_attribute` or `ref.cap.correct_original`: `APPLIED`, `DUPLICATE`, `VERSION_CONFLICT` or `REFUSED` with `IDEMPOTENCY_CONFLICT`, `UNKNOWN_COMMAND`, `SUBJECT_NOT_FOUND`, `PARAMETER_MISSING` or `REMEDY_SLOT_TAKEN` |

The read credential opens the read routes only and the write credential opens `apply` only (the other one is `403`). Both are read from files (`REFERENCE_TARGET_READ_CREDENTIAL_FILE`, `REFERENCE_TARGET_WRITE_CREDENTIAL_FILE`); they must differ. A request to `apply` is refused `400` unless it is a valid `action-connector.v1` apply request (unknown member, wrong direction, missing member, bad key form, two documents). One lock makes a command all-or-nothing and gives one effect per slot key, also under 100 concurrent callers (a test).

**Not in this slice.** No fault injection (FaultPlan v3 is ENV-21); no compose profile, network or netcheck rule, and no CI job (`deploy/` and `.github/` are Tier 1 and SR's); the qualification kit and its self-test are ENV-22's, so the "kit qualifies the target" acceptance is not observed; no persistence (a restart resets the state; a database is not needed for the contract and would add a datastore, AGENT-14).

Tests: `make env-reference-target-test` (Go store and server tests, race detector, then `test_contract_conformance.py`, which runs the binary and validates each live response against the contract schema).
