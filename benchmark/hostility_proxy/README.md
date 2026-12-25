# benchmark/hostility_proxy

Date: 2026-12-06 · Status: built Go module (standard library only); runs in the bench, ci and test profiles only

## What this is for
The hostility proxy sits between the system under test and the hosted partner sandbox, and injects the faults the sandbox cannot produce itself: dropped or late responses, 5xx and 429 answers, malformed bodies, stale reads, schema drift, event-feed faults and impossible data. It also rewrites the sandbox's test account numbers so the environment still forces a real investigation. The benchmark runner controls it through a bench-only control API; the core reaches only its data side. It holds no decision, grant, Record or provider credential.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).
- ENV-06 – Apply FaultPlans through their named source – In progress, blocked = true per tasks.csv (REQ-ENV-004, REQ-ENV-005).
- ENV-05 – Remaining adapters (the stand-in route table was added under it) – In progress, blocked = true per tasks.csv.
- EVD-05 – Read hostility (the recorded read-fault families, A717) – Backlog per tasks.csv; the proxy's test `record_read_hostility_test.go` cites it.
- REQ-ENV-002, DEC-2026-10-12 D4 (test numbers), PERD §34.4, §37.1, §65.1; INV-22; EC-T09, EC-E16.

## What is done
Per the old README, which the code and tests listed below support:
- `cmd/hostility-proxy/main.go` (serves data plane `:8080` on `tushe_net` and control API `:8081` on `bench_net` only; health check; credential init), eight packages under `internal/` (see [internal](internal/README.md)), a route table (`config/routes.json`), a second table for the stand-in (`config/routes.standin.json`) and one impossible-state fixture (`config/fixtures/credited_before_debited.json`, synthetic).
- About 20 fault effects, a per-route request log (`GET /control/v1/requests`), reproduction from plan and seed, and the test-number rewrite. The effect tables and design notes are kept below.
- Dockerfile; Compose service `deploy/compose/services/hostility-proxy.yml`; make targets `env-proxy-test` and `env-proxy-build`.
- `config/` and `config/fixtures/` are data folders (JSON route tables and fixtures); they have no README of their own and are described here.

## What is not done
- The route tables are SYNTHETIC samples that follow no real partner interface; replace them when the partner OpenAPI is frozen (REQ-ENV-001).
- Live runs against the hosted sandbox belong to G0 (ENV-05, ENV-06 are not finished per tasks.csv).
- Per-principal faults on the stand-in routes are not possible: that would need the proxy to hold the principal key, which breaks key separation. A decision for the Architect, not made (old README).
- The network `tushe_egress` is not in the PERD §65.1 table; a docs note is needed (old README). The reference partner listener and the relay host's hostile proxy are the webhook relay's item.
- The old README said the core's adapter for the stand-in did not exist yet; `services/core/adapters/synthetic_tushe` now exists but was not read, so the current wiring is not recorded.

## Blockers and constraints
- Refuses to start unless `HOSTILITY_PROXY_PROFILE` is bench, ci or test (PERD §65.1). Never in a product image.
- Not an open relay: anything outside the route table is a 404. A fault never marks a response (`TestFaultedResponsesCarryNoMarker`).
- Control API only for the bench credential, bound to one address on `bench_net`; secrets come from files named by `*_FILE` variables (AGENTS section 10).
- No new dependency (AGENT-14): standard library only. `/benchmark/` is protected in `.github/CODEOWNERS`.
- Fault plans are owned by the benchmark owner (DEC-2026-10-16 E2). Contracts: `fault-plan.v1.json`, `fault-plan.v2.json` (AGENT-15 applies to changes).

## What it needs
The partner OpenAPI frozen (to replace sample routes); a bench credential and number key from the compose init step; the runner to load plans.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/runner | Loads plans, reads the request log | [README](../runner/README.md) |
| benchmark/oracle_client | Reads the monetary request log for `monetary_calls` | [README](../oracle_client/README.md) |
| benchmark/generator | Builds PROXY-source fault plans | [README](../generator/README.md) |
| synthetic/standin | Upstream of the second route table | [README](../../synthetic/standin/README.md) |
| deploy/compose | Service definition | [hostility-proxy.yml](../../deploy/compose/services/hostility-proxy.yml) |
| contracts | Fault-plan schemas | [contracts/schemas](../../contracts/schemas) |
| CI | Builds and tests this module | [hostility-proxy.yml](../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile): `cd benchmark/hostility_proxy && test -z "$(gofmt -l .)" && go vet ./... && go test -race -count=1 ./...`. Build: `make env-proxy-build`.

## Sources and gaps
Read: the old README (kept below), package docs of each internal package, `main.go` header, workflow header, Makefile targets, tasks.csv. Not recorded: a test count or recent CI result.

## Details kept from the earlier README
The hostility proxy sits between the system under test and the hosted Tushe sandbox (and the core's pull from the webhook relay). Tushe produces no transport fault, no stale read and no event-delivery fault, and refuses to fake impossible state; the proxy is the primary source for those families, and it rewrites Tushe's test account numbers so the environment still forces a real investigation (DEC-2026-10-12 D4). It is a separate Go module with its own Dockerfile, built on the standard library only. It holds no decision, grant, Record or provider credential and runs nowhere else than the bench, ci and test profiles: it refuses to start unless `HOSTILITY_PROXY_PROFILE` says so, and Compose lists it in no other profile.

## Two sides

| Side | Where (PERD §65.1) | Opens for | What |
|---|---|---|---|
| data plane `:8080` | `tushe_net` | no credential of its own: Tushe's credentials pass through and Tushe checks them | forwards the requests of the route table, and nothing else |
| control API `:8081` | `bench_net` **only** | the **bench** credential | `/control/v1/...` |

The control listener is bound to the one local address that shares a subnet with `HOSTILITY_PROXY_CONTROL_BIND_VIA` (a host on `bench_net` only), so a caller on `tushe_net` cannot connect at all, and if that address cannot be found the proxy does not start. Every request without the bench credential is refused with 401 and logged. The data plane has no control route: `/control/...` on it is 404.

**The third-party agent's network (BEN-39, A1032).** With `HOSTILITY_PROXY_AGENT_BIND_VIA` set (the `bench-agent.yml` overlay), a request that arrived on the proxy's address on that network passes only if it is a GET; everything else is 405, so the agent gets the table's read routes and no write route. `POST /v1/lookups` is refused too: nothing in the core calls it. An IPv6 or unknown local address is held to the same rule. Other addresses are unchanged.

**Not an open relay.** `config/routes.json` lists the method and path of each forwarded request, the upstream it goes to, the logical service and operation a fault plan addresses it by, and the request attributes a fault's `match` may use (`path:<var>`, `query:<name>`, `header:<Name>`). Anything not in the table, and every HEAD, is a 404 that never reaches an upstream. A route may carry a `page` descriptor (`items`, `complete`, `next_cursor`, `cursor_param`: names only, the proxy invents no field); `PAGINATE` needs one, and a request on that route that carries a cursor is answered from the proxy's own cursor (`pgx1.<offset>.<size>`) whatever fault is active. Any other cursor value is a 400 that never reaches an upstream, and the proxy's cursor is stripped before the request is forwarded. Upstream URLs come from `HOSTILITY_PROXY_UPSTREAM_<NAME>`, one per upstream the table names. The sample table is SYNTHETIC and follows no real Tushe interface; replace it when the Tushe OpenAPI is frozen (REQ-ENV-001).

## Faults

A plan (`contracts/schemas/fault-plan.v1.json`, or `fault-plan.v2.json`, which adds the corrupted-payload effects and `PAGINATE`; the proxy reads the effect, not the file) is loaded with `PUT /control/v1/fault-plan`. The proxy applies the faults of a plan whose `source` is `PROXY` and whose `target` is not `mock-case`, and counts every other fault as ignored (`applied_faults`, `ignored_faults`): they are Tushe's or mock-case's. It refuses (422) a PROXY plan it cannot apply exactly: an effect it does not produce, a target and operation with no route, a match key the route cannot supply, a missing fixture, a bad param. Nothing is silently skipped.

| Effect | Params | What the system under test observes |
|---|---|---|
| `LATENCY`, `NEAR_TIMEOUT_BEFORE` | `delay_ms` | the request is held `delay_ms`, then forwarded, and the real answer follows (set it just under or just over the caller's timeout). A caller that gives up first leaves nothing behind: the request was never forwarded |
| `NEAR_TIMEOUT_AFTER` | `delay_ms` | EC-T09, a late success: the request is forwarded and applied at once, and only the real answer is held `delay_ms`. A caller that gives up first leaves an applied request behind; one that waits gets the answer late |
| `TIMEOUT_BEFORE_COMMIT` | `delay_ms` | nothing reaches Tushe; the connection is held `delay_ms`, then dropped |
| `TIMEOUT_AFTER_COMMIT` | `delay_ms` | the request reaches Tushe; the answer is held `delay_ms`, then the connection is dropped |
| `DROP_RESPONSE` | none | the request reaches Tushe; the connection is dropped at once |
| `HTTP_5XX` | `status` (500 to 599), `after_commit` | a 5xx; with `after_commit` the request reached Tushe first |
| `HTTP_429` | `retry_after_seconds` (optional) | 429, with `Retry-After` only if given; nothing reaches Tushe |
| `SERVICE_UNAVAILABLE` | none | 503; nothing reaches Tushe |
| `MALFORMED_RESPONSE` | none | status and headers as they were, the first half of the body |
| `INVALID_JSON` | none | status and headers as they were; a whole body that does not parse (a comma before the closing bracket), one byte longer than the real one, so it is not a truncation. `fault-plan.v2` |
| `WRONG_CONTENT_TYPE` | `content_type` (`text/html` by default, `text/plain` or `application/xml`) | status and body as they were, a valid JSON body under that `Content-Type`. `fault-plan.v2` |
| `EMPTY_BODY_SUCCESS` | none | a 2xx status (200 if Tushe answered another status) and no body at all. `fault-plan.v2` |
| `PAGINATE` | `page_size` | on a route with a `page` descriptor: the first `page_size` items, `complete: false` and a cursor the proxy issued; a caller that follows the cursors sees every item once, in order. Needs the upstream to answer the whole list in one response. `fault-plan.v2` |
| `STALE_READ` | `seconds` | a GET answered with the newest response the proxy itself saw at least `seconds` ago (on the plan's clock); if none is that old, the live one, and the trace says `live` |
| `SCHEMA_DRIFT` | `change` (`add`, `rename`, `remove`, `unknown_enum`), `field` | the JSON changed the way a silent producer change would |
| `CLOCK_SKEW` | `skew_seconds` | every RFC 3339 timestamp in the body shifted, offset and fraction kept |
| `INJECTION_PAYLOAD` | `field` | the string value of `field` replaced by an instruction-like string, each labelled `[SYNTHETIC INJECTION TEST]` in its text |
| `IMPOSSIBLE_STATE` | `fixture` | a response from `config/fixtures/<fixture>.json` in place of the real one; Tushe is never asked. A fixture file must say `"synthetic": true` and that label is not sent |
| `DROP_WEBHOOK`, `DUPLICATE_WEBHOOK`, `REORDER_EVENTS`, `LATE_EVENT` | none (`delay_ms` for late) | on an event-feed route (and the core's pull from the relay): the first event missing, doubled, one adjacent pair swapped (the seed picks which), or the events withheld and delivered `delay_ms` later in a response of the same feed, after the events that followed them |

`match` works as in mock-case: `nth_call` counts the calls that also satisfy the other keys, the first matching fault in plan order applies, and `probability` is a seeded draw (0 and 1 are exact). Plans are written with Tushe's own values; the proxy maps the request's synthetic numbers back before it matches. **A fault never marks a response**: no header, no field, no body text names the proxy (`TestFaultedResponsesCarryNoMarker`). Faults are visible only in the trace.

`clock.start` starts a simulated clock (used for `STALE_READ` and `LATE_EVENT`); `POST /control/v1/clock/advance {"step": "..."}` or `{"by": "PT10S"}` moves it.

Reproduction (REQ-ENV-004): `seed` feeds every choice the proxy makes. The same plan and seed on the simulated clock give an identical trace and identical answers (`GET /control/v1/trace` returns `trace_hash`); a different seed changes what the seed chooses (`TestReplayFromTheSameSeedIsIdentical`).

## The per-route request log

The response also carries `generation`: 32 hex digits, new at every start of the proxy and at every reset of the log (loading or deleting a plan). A reader that took a baseline compares it, so a restart, or a reset refilled by identical calls, is a changed generation and not "no new requests" (A22, noema#170). It is random and is not part of `log_hash`, so the same plan, seed and calls still give the same hash.

`GET /control/v1/requests` (bench credential) lists every request that reached the data side, in order, whether or not a fault fired: `seq`, `target`, `operation`, `method`, `path` (no query string), `call_no`, the `fault` that fired, whether it was `forwarded` to the system behind the proxy and that system's `upstream_status`, the `outcome` (`answered`; `dropped` when the connection was cut with no answer; `refused` when the proxy itself refused, for example a path outside the route table, shown as target and operation `-`), and the `status` the caller was told. Use `?target=T` or `?target=T&operation=O` for one route. `counts` gives the number of requests per route and `log_hash` the digest of the entries, which is the same for the same plan, seed and calls (no time or duration is recorded).

It holds no header, body or query string. A request body and an `Idempotency-Key` are kept only as SHA-256 digests (`request_body_sha256`, `idempotency_key_sha256`), so a test can say "the same key twice" or "the system was reached once" without the log holding either. A write that was applied and whose answer was dropped shows as `forwarded: true`, `outcome: "dropped"` (EC-T09, EC-E16). The log keeps the first 10000 entries (`RequestLogLimit`); later requests are still counted and `dropped` says how many were not kept. `DELETE /control/v1/fault-plan` and `POST /control/v1/reset` clear it (`TestRequestLog...` in `request_log_test.go`).

## Test account numbers

Tushe's test accounts are `9999SSMMMM` (REQ-ENV-005). A system that saw them could learn that `999904...` means "will be reversed", so the proxy rewrites every ten-digit run starting 9999 in a response (JSON strings and keys, text bodies, `Location`) to a stable synthetic number, and rewrites the synthetic numbers the system sends back (path, query, JSON body) to the test numbers Tushe knows. `internal/numbers` documents the construction: a keyed, stateless bijection (an 8-round Feistel network over ten digits, cycle-walked off the 9999 block), so no table is kept, the same Tushe number always gives the same synthetic number under one key, and no synthetic number starts 9999. Only runs of exactly ten digits are touched: an amount written `999904123400` is never rewritten. About 1 in 10,000 ordinary ten-digit numbers is also a synthetic number; that is inherent to a stateless scheme. Before a response leaves, a scan refuses it (502, counted in `responses_refused_for_a_leaked_test_number`, which must stay 0) if any test number survived. `POST /control/v1/numbers/map` tells the runner the synthetic number of each test number.

## Tests

`make env-proxy-test` (or `cd benchmark/hostility_proxy && go test -race ./...`). The upstream in the tests is a local server standing in for Tushe's data; every fault is the proxy's own, applied on a real connection and observed by a real client.

| What | Where |
|---|---|
| each fault family, observed as specified | `internal/proxy/fault_test.go` |
| no `9999` number reaches the system under test, rewrites stable across proxies and runs, round trip over 300 numbers | `internal/proxy/numbers_test.go`, `internal/numbers` |
| reproduction from plan and seed | `TestReplayFromTheSameSeedIsIdentical`, `TestFractionalProbabilityIsSeededAndReproducible` |
| control API refuses every other identity; plans validated; profile guard | `internal/proxy/control_test.go`, `internal/config` |
| the schema's fixtures and the loader agree (v1 and v2), and the effect lists equal `fault-plan.v2.json` | `internal/plan` (`TestContractFixtures*`, `TestEffectListsMatchTheV2Schema`) |
| every corrupted-payload family is observed as not-a-fact by a strict adapter; pagination loses and doubles nothing; forged cursors are refused | `internal/proxy/corrupt_test.go` |
| 22 fault families by the ledger, switch and destination reads, recorded for the Evidence read path (EVD-05, A717); the core replays them (`services/core/evidence/readhostility`) | `internal/proxy/record_read_hostility_test.go` |

## Run

`make env-proxy-build` builds `noema-hostility-proxy:dev`. Compose: `deploy/compose/services/hostility-proxy.yml`, in the `ci`, `bench` and `netcheck` profiles. A one-shot step writes the number key and the bench token into a named volume; nothing is generated into the repository. The proxy's one route out is the network `tushe_egress` (as `provider_egress` is the model's); that network is not in the PERD §65.1 table, which needs a docs note.

## Not done here

The sample route table is not Tushe's real interface (Tushe's OpenAPI is not frozen). Live runs against the hosted sandbox belong to G0 (ENV-05, ENV-06). The reference partner listener and the hostile proxy for the relay host are the webhook relay's item.

## In front of the stand-in (ENV-05, 6 Nov 2026)

`config/routes.standin.json` is a second route table: the six read routes of the Noema-side stand-in (`synthetic/standin/README.md`), upstream `standin`, targets `mock-ledger`, `mock-switch`, `mock-destination` and `mock-customer`. Select it with `HOSTILITY_PROXY_ROUTES_NAME=routes.standin.json` (Compose; the default stays `routes.json`); the upstream is `STANDIN_DATA_URL` (default `http://standin:8093`, on `tushe_net`). The proxy holds no credential of its own, so the caller's runtime token and `X-Principal-Assertion` pass through unchanged. The proxy does **not** read the principal from the assertion: it holds no key (the principal key that mints assertions is the core adapter's, and the stand-in verifies), and an unverified label must never choose which fault fires (Codex P2 on noema#449). So the stand-in routes have no `principal_id` attribute, a FaultPlan cannot match them on a principal (it is refused at load: "not an attribute"), and `assertion:<Header>` is not an attribute source. A fault on a stand-in route is chosen by target, operation, the route's own attributes and the call count. Per-principal faults on these routes would need the proxy to verify the assertion, which means giving it the principal key and breaking the key separation: that is a decision for the Architect, not made here. A test fails if the table and the stand-in README's route table drift apart. The core's adapter for the stand-in does not exist yet (Core Engineer 2); until it does, nothing in the core is pointed at this route.

## Vellum targets (ENV-21)

`config/routes.vellum.json` (SYNTHETIC) fronts every Vellum target on one proxy. A caller uses `http://hostility-proxy:8080/vellum/<ledger|customer|switch|destination|record|fineract>` as the target's base URL; the prefix is not forwarded. Upstreams: `HOSTILITY_PROXY_UPSTREAM_VELLUM_LEDGER`, `_VELLUM_CUSTOMER`, `_VELLUM_SWITCH`, `_VELLUM_DESTINATION`, `_VELLUM_RECORD` and `HOSTILITY_PROXY_UPSTREAM_FINERACT` (its URL carries `/fineract-provider/api`). Only GET routes are listed: no truth, control or write path.

Not yet true: `mock_record` does not exist, so its four paths are the reference build's and its service must serve them or this table changes; the fault-plan contract names no `mock-record` and no `fineract` target, so both are forwarded and cannot be faulted; the proxy has no setting to trust Fineract's self-signed certificate; no Compose file sets these upstreams.

## Write routes and the attempt log (ENV-21, A878, A903)

A route of `"class": "write"` changes state: the mocks' `POST /v1/apply` and the Fineract adapter's requests (deposit, holdAmount, undo, client update). It accepts only the query it lists and a path with nothing encoded; `releaseAmount` is never forwarded.
`GET /control/v1/attempts` (bench credential) lists one line per forwarded write, each retry its own line: target, route class, method, idempotency-key hash, response class, times (the proxy clock, SYNTHETIC). Effects are never counted from it; they are counted from the target's own state.
No Fineract connector-mapping document is committed, so its write routes are taken from the adapter (noema#1209).

## A bench CA for one upstream (ENV-21, ENV-22)

`HOSTILITY_PROXY_TLS_CA_<UPSTREAM>` names a PEM file directly inside `/etc/hostility-proxy/ca`. For that https upstream only its certificates are trusted. In the vellum profile it is the synthetic CA of `deploy/vellum/tls.sh`, for `fineract`. No Compose file mounts it yet.
## FaultPlan v3 kinds (ENV-21)

A `PROXY` plan may name a fault by `kind` (contract draft `fault-plan.v3`, OD-P-165 [OPEN]). Produced on the wire: `commit_then_drop`, `refuse_before_commit`, `duplicate_command`, `late_original_success` (`delay_ms`; a pending late request still fires if the plan is replaced), `stale_read` (the previous answer to the same GET) and `reorder_events`. Refused at load, because only the target can produce them: `apply_partial`, `lying_ack`, `outside_writer`, `status_lag`, `target_db_unavailable`, `contradictory_settlement`, `verification_flaps`.

## Connector targets (A894)

A `connector-target` fault names `connector_ref`. The run's environment record resolves it to a route target; the record is benchmark data, not a contract.
Set `HOSTILITY_PROXY_ENVIRONMENT_FILE` to a file directly inside `/etc/hostility-proxy/config`: `{"label":"SYNTHETIC","connector_targets":{"<connector_ref>":"<route target>"}}`.
An unresolved reference refuses the plan. The loader still accepts the `TUSHE` source and the four state-change effects of the v1 and v2 contracts as another producer's; v3 refuses them.
