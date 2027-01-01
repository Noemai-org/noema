# services/core/cmd/record-anchor

Date: 2026-12-24 · Status: built and tested command (REC-07 slices 2 to 4); no real store value is configured anywhere, so no real anchor exists yet (SEC-16: unknown, not pass)

## What this is for

It RUNS the anchoring. A hash chain kept only in Postgres can be rewritten by someone with database power; this command copies each tenant's chain head to the write-once store on a schedule, verifies the live chain against every stored anchor, stores what it found, and prints the status the console and Trust read. It makes a rewrite detectable and says "tamper-evident", never "tamper-proof".

## Tasks and requirements

- REC-07 (Record-head anchoring; A2020), SEC-16 (the Founder restores the store's `ANCHOR_*` values; until then `unknown, not pass`). PERD: REQ-AUD-007, REQ-AUD-005, REQ-OPS-003. SoT: INV-11, OD-06, A1894.
- Libraries it runs: `record/anchor` (publisher, checker), `record/verify` (the anchor check and the stored result), `record/anchorstatus` (the status read).

## The verbs

| Verb | What it does | Exit 0 | Exit 1 | Exit 2 |
|---|---|---|---|---|
| `publish` | anchors every tenant's head as SCHEDULED on the pack's interval until SIGINT or SIGTERM | stopped on a signal, no anchor missed | an anchor was missed (alert line printed) | a setting is absent, the database or store client could not be built, the publisher could not run |
| `publish-once` | one tick, then exit | every tenant with a head was anchored | an anchor was missed | as above, or nothing was anchored |
| `publish-boundary <run-id>` | one RUN_BOUNDARY anchor of every tenant's head for the run, with the writer identity only (REQ-AUD-007: "at every benchmark-run boundary"). The benchmark runner calls it twice, `<run>-start` and `<run>-end` (`benchmark/runner/record_anchor.py`, `--record-anchor-command`) | every tenant with a head was anchored | an anchor was missed (alert line printed) | as `publish-once`, or a run ID that is not 1 to 64 letters, digits, `-` or `_`, or nothing was anchored |
| `verify` | chain + signatures + head + every stored anchor, per tenant; stores one `record_verification_result` row per tenant | every tenant verified and anchored | a break or an anchor finding (mismatch, truncation, or a malformed object, which is alerted and stops no tenant) | could not verify, or a tenant with events has no anchor, or the store was unreadable |
| `status` | prints per tenant: state, reason, last result, last anchor time and sequence, last verification time | every tenant CURRENT | some tenant STALE and none UNKNOWN | some tenant UNKNOWN, none listed, or a read failed |

An unreadable store, an unchecked store and a tenant with events and no anchor are never a pass. A break wins over an unreadable tenant in the same run.

## Settings (all required, none has a default; AGENT-16)

| Setting | Used by | What it is |
|---|---|---|
| `NOEMA_RECORD_ANCHOR_DSN_FILE` | all | absolute path of a file holding the connection string of the restricted verification login (`record_verify`); a login that may write the Record is refused |
| `NOEMA_RECORD_ANCHOR_RESULT_DSN_FILE` | `verify` | absolute path of a file holding the connection string of the verification-result writer's own login (`noema_verify_result`, a member of `record_verify_result`: INSERT on `record_verification_result` and nothing else, A2240). It is refused if it holds the verification login's string or if the login is a superuser, is a member of `record_verify`, or holds any other privilege on the Record tables; `publish`, `publish-once` and `status` never read it. A verification login that can itself write a result is refused by every verb |
| `NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE` | `verify` (optional, no default) | absolute path of a file holding the correction keys pinned OUTSIDE the database, as JSON: `{"keys":[{"key_id":"core-record.ed25519.1","identity":"core-record","public_key_hex":"<64 hex>"}]}`. Public keys only: an unknown member, a key that is not 32 bytes, an identity other than `core-record`, a repeated key id, trailing content or an unreadable or empty file is refused by this setting's name. Not set: no correction is ever honoured (REC-07; SR on #1882). |
| `NOEMA_ANCHOR_WRITER_FILE` | `publish`, `publish-once` | the put-only identity: `{"schema_version":"1.0","region","bucket","key_id","secret"}` |
| `NOEMA_ANCHOR_VERIFIER_FILE` | `verify` | the read-only identity, same shape; a process never reads the other's file |
| `NOEMA_ANCHOR_LIMITS_FILE`, `NOEMA_ANCHOR_PACK_ID` | `publish`, `publish-once` | the pack's `anchor_limits.json` (interval and retry budget) and the id of the pack it was loaded from; the code names no pack |
| `NOEMA_RECORD_ANCHOR_RUN_TIMEOUT_S` | `publish-once`, `verify`, `status` | the deadline of one run, whole seconds 1 to 86400 |
| `NOEMA_ANCHOR_CURRENCY_TOLERANCE_S` | `status` (and every reader of `record/anchorstatus`) | the longest age at which the newest anchor and the verification that saw it still count as current; absent means every tenant is UNKNOWN (`TOLERANCE_NOT_SET`) |

A file that is absent, empty, not the document, or missing a value is a refusal naming the setting; the command opens nothing and invents nothing. Nothing prints a value: a credential, a store error and event content never reach the output (tests plant markers and look for them).

## What is not done

- No real store value is configured, so no real anchor has been published and no real bucket has been read (SEC-16 stays unknown). The AWS check is `record/anchor/aws_integration_test.go`, which runs only in the `anchor-store` Environment.
- Run-boundary anchors: the command has the verb and the runner calls it when given `--record-anchor-command` and `--record-anchor-timeout-s`; no deployed stack passes them yet (see the publisher gap, `status/REC-07-publisher.md` if present), so a run records `NOT_CONFIGURED`, never ANCHORED.
- The command is not in the core image or the Compose files, and nothing schedules `verify`; the values for the interval, the run timeout and the tolerance are the Founder's.
- A tenant with no events has no anchor, so its status reads STALE `NO_ANCHORS`.

## When the verifier stops a tenant (runbook)

- What it means: `verify` found `ANCHOR_MISMATCH` or `ANCHOR_TRUNCATED` for the tenant. The verifier turned the tenant's kill switch on (REC-05) and raised the alert; its result row says `FINDINGS` and the status reads STALE or UNKNOWN, never CURRENT. `ANCHOR_MALFORMED` alerts and stores a result but does not stop the tenant.
- The verifier lists the anchors before it opens its snapshot (A2220), so an anchor published while it works is newer than the check, never a truncation. A finding is therefore about the Record or about the store, not about timing.
- A stored anchor cannot be removed or changed (write-once), so a well-formed anchor that is wrong, or a truncated Record, gives the same finding on every later verification. The verifier cannot clear the switch itself.
- What to do: keep the tenant stopped. Read the result row and the alert for the sequence and the anchor key (never a value), compare the Record with the anchor, and treat it as a security event (REQ-AUD-007). Releasing the kill switch is the operator's own action in the console (fresh login, A2023); this README does not say when it is safe.
- Open decision (Architect): the recovery rule for a well-formed but wrong anchor in a write-once store, which can never be corrected. Tracked in `status/REC-07.md`.

## How to run its tests

`cd services/core && go test -race -count=1 ./cmd/record-anchor ./record/anchor ./record/anchorstatus ./record/verify ./platform/db`. The end-to-end tests append signed events, so they need the pgsodium extension (CI has it).

## Works with

[`record/anchor`](../../record/anchor/README.md), [`record/verify`](../../record/verify/README.md), [`record/anchorstatus`](../../record/anchorstatus/README.md), [`cmd/record-verify`](../record-verify/README.md) (the chain-only job, unchanged), migration `0199_record_verification_result.sql` (placeholder number).

## store-count (ruling 5 of 1 Jan 2027)

`record-anchor store-count` lists every tenant's anchors with the verifier's read-only identity and prints one line, `RECORD_ANCHOR_STORE_LISTING` with `anchors` and `tenants`. It exits 0 only when the store was read; a store that could not be read, or no tenant to list, prints no count and exits 2, so "zero" is never said of a store that was not read. The anchor-publisher workflow publishes the first anchor before `verify` only when this count is 0; otherwise it verifies first and publishes after. `verify`'s exit code is never masked.
