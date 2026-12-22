# synthetic/webhook_relay

Date: 2026-12-06 · Status: built Go service (`webhook-relay`); ENV-13 is In review per tasks.csv

## What this is for

The webhook relay is a small public mailbox. Tushe delivers its signed webhooks to it; the relay checks each signature, stores the delivery on disk, and only then answers 200. The core never exposes a receiver; it pulls the stored deliveries from the relay over `tushe_net`. The relay is not an authority: the core's Record is.

## Tasks and requirements

- ENV-13 – Webhook relay (`synthetic/webhook_relay/`; DEC-2026-10-16 E5, E6) – In review, blocked true (tasks.csv)
- GOV-20 – Decide where the public webhook receiver runs and how it is secured (PERD OQ-15) – Done (tasks.csv)
- PERD REQs: REQ-API-008, REQ-ENV-005, REQ-SEC-002; SoT: INV-30, INV-29 (in spirit); decisions DEC-2026-10-16 E5 and E6, DEC-2026-11-05 D5

## What is done

- `POST /webhooks` (Standard Webhooks v1 check, fsync, then 200), `GET /v1/deliveries`, `GET /v1/stats`, `GET /healthz`; replay stored once; id reuse with another body refused.
- Refuses to start if its environment carries any other credential; pull token derived from the signing secret.
- Optional bench-only hold (`WEBHOOK_RELAY_HOLD_SECONDS`, ruling A247).
- Tests in `internal/verify`, `server`, `config`, `store`; `Dockerfile`; `make env-relay-test` and `env-relay-build`; workflow `webhook-relay.yml`; Compose `deploy/compose/services/webhook-relay.yml`; public host script in [deploy/relay-host](../../deploy/relay-host/README.md).

## What is not done

- The core's pull client, the `.env.example` entries and the documentation of the pull contract belong to other sessions (old README).
- `deploy/relay-host/README.md` says the DuckDNS call, the Docker start and Caddy's certificate request were not exercised where it was written; the first run on the host is the test.
- tasks.csv says ENV-13 is In review and blocked; the blocker is not named in the row.

## Blockers and constraints

- INV-30: a mailbox, never an authority. The relay holds one secret and no TLS key; the public name forwards only `/webhooks` and `/healthz`.
- The signing secret Tushe returns goes into the relay's volume file only, never into the core's environment.
- SYNTHETIC; not a Noema deployable.

## What it needs

- A Founder to run the host script (`deploy/relay-host`) and send Tushe the address message.
- Review of ENV-13 (In review).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| synthetic/ index | parent index | [synthetic](..) |
| internal/verify | signature check | [synthetic/webhook_relay/internal/verify](internal/verify) |
| internal/server | HTTP surface | [synthetic/webhook_relay/internal/server](internal/server) |
| internal/store | append-only file | [synthetic/webhook_relay/internal/store](internal/store) |
| internal/config | settings | [synthetic/webhook_relay/internal/config](internal/config) |
| cmd/webhook-relay | entry point | [synthetic/webhook_relay/cmd/webhook-relay](cmd/webhook-relay) |
| deploy/relay-host | puts the relay on a public host | [deploy/relay-host](../../deploy/relay-host) |
| deploy/compose/services/webhook-relay.yml | Compose service | [deploy/compose/services/webhook-relay.yml](../../deploy/compose/services/webhook-relay.yml) |
| synthetic/mock_case | sends signed test webhooks to it (A682) | [synthetic/mock_case](../mock_case) |
| benchmark/hostility_proxy | forwards relay pulls | [benchmark/hostility_proxy](../../benchmark/hostility_proxy) |
| webhook-relay workflow | CI | [.github/workflows/webhook-relay.yml](../../.github/workflows/webhook-relay.yml) |

## How to run its tests

From the repository root: `make env-relay-test` (gofmt, go vet, `go test -race -count=1 ./...`) and `make env-relay-build`.

## Sources and gaps

- Read: old README (kept below), `Makefile`, `.github/workflows/webhook-relay.yml`, package doc comments, tasks.csv rows, `deploy/relay-host/README.md`.
- Not recorded: the ENV-13 blocker. No test run.

## Reference detail (kept from earlier sessions)

Date: 2026-10-21. Owner task: ENV-13 (session B). Everything here is SYNTHETIC test environment, not a Noema deployable
(DEC-2026-10-16 E5).

The webhook relay of DEC-2026-10-16 E6 and REQ-API-008. Tushe delivers its webhooks to the relay; the core never
exposes a receiver. The relay verifies each delivery, stores it, and lets the core **pull** it. It is a mailbox, not an
authority: the core's Record is (INV-30).

### What it does

| Endpoint | Caller | Behaviour |
|---|---|---|
| `POST /webhooks` | Tushe | Verifies a [Standard Webhooks](https://www.standardwebhooks.com) v1 signature, stores the delivery on disk (fsync) and only then answers 200. |
| `GET /v1/deliveries?after=<seq>&limit=<n>` | the core | Verified deliveries in order, with the exact body bytes (base64). `next_after` is the cursor. Limit 1 to 500, default 100. |
| `GET /v1/stats` | the core | Counters per refusal reason, duplicates, stored total. |
| `GET /healthz` | Compose | Liveness. No data. |

Verification (`internal/verify`): headers `webhook-id`, `webhook-timestamp`, `webhook-signature`; HMAC-SHA-256 over
`<id>.<timestamp>.<body>`; one or more space-separated `v1,<base64>` entries (key rotation); timestamp within five
minutes **in either direction**; the exact body bytes as received. The check is constant-time over every entry.

Every refusal is a `400 delivery_refused` with no detail, and is counted by reason (`refused_bad_signature`,
`refused_timestamp_too_old`, `refused_timestamp_in_the_future`, `refused_missing_header`, `refused_bad_id`,
`refused_bad_timestamp`). A refused delivery is never stored.

Replays: the same `webhook-id` with the same body is acknowledged (200 `duplicate`) and stored once. The same id with a
different body is refused (409 `id_reused_with_a_different_body`) and not stored. The store is an append-only JSON-lines
file; a restart reads it again, a torn last line is cut, and a corrupt line anywhere else stops the start.

### Credentials: one secret, nothing else

The relay holds the webhook signing secret and nothing more (`WEBHOOK_RELAY_SIGNING_SECRET_FILE`, a path; the value is
never read from the environment). It **refuses to start** if its environment carries any variable that looks like a
credential (token, password, secret, key, database URL, Temporal, provider names, TLS key). It holds no TLS key and
serves plain HTTP: put the deployment's TLS terminator in front of it.

The pull token is derived from the signing secret (`HMAC-SHA-256(secret, "noema/webhook-relay/pull/v1")`, hex), so the
core can hold a credential that does not reveal the secret:

    docker compose --profile relay run --rm webhook-relay pull-token

The signing secret itself is not accepted as a pull token (tested).

### Configuration

| Variable | Meaning |
|---|---|
| `WEBHOOK_RELAY_SIGNING_SECRET_FILE` | required; `whsec_<base64>` (as Standard Webhooks writes it) or raw bytes, at least 24 bytes |
| `WEBHOOK_RELAY_STORE_FILE` | required; the JSON-lines store |
| `WEBHOOK_RELAY_LISTEN` | default `:8090` |
| `WEBHOOK_RELAY_HOLD_SECONDS` | optional, **bench only**; no default. A whole number of seconds strictly above Tushe's 12-second delivery timeout (the bench value is 15, ruling A247; Tushe's number is from its addendum of 15 Nov 2026, A240). The relay stores the delivery first (on disk), then holds its 200 for that long, so Tushe records a timeout and may send the message again; the second delivery is answered `duplicate` and stored once. A refused delivery is never held. Unset means no hold; any other value is refused at start. The listener's write timeout is extended by the hold. `/v1/stats` counts `held`. What this shows is the relay's side; whether Tushe records a distinct timeout is Tushe's, shown in the joint session |

### Compose

`deploy/compose/services/webhook-relay.yml`, profiles `relay`, `ci`, `netcheck` (never `dev` or `demo` unless asked for
with `--profile relay`). A one-shot writes a fresh signing secret into a named volume (kept across restarts); to use the
secret Tushe was given, write it to that volume file. The port is published on `127.0.0.1:8090` by default; set
`WEBHOOK_RELAY_PUBLISH` to publish it to Tushe deliberately. The relay is on `tushe_net` (the core pulls through it)
and on `tushe_egress`, which exists only so Docker can publish the port: the relay dials nothing.

### Tests

    make env-relay-test        # gofmt, go vet, go test -race; standard library only, no database needed
    make env-relay-build       # docker build

`internal/verify` checks the documented Standard Webhooks example vector, the tolerance boundary (±300 s accepted, ±301 s
refused), key rotation and every malformed-header case. `internal/server` checks forged, tampered, unsigned, stale and
future deliveries (none stored, each counted), replay stored once, id conflict, persistence across a restart, pull
authentication and paging. `internal/config` checks the refusal on any extra credential.

### Not done here

The core's pull client, the `.env.example` entries and the documentation of the pull contract belong to the sessions
that own those paths. The sample the hostility proxy forwards for relay pulls is in `benchmark/hostility_proxy`.
