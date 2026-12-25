# cmd/brakehelper

**What it does.** The bench-only brake helper (BEN-33, ENV-04; REQ-EXE-008, REQ-OPS-002, REQ-TST-004; INV-12; rulings A829, A837, A845). SYNTHETIC. The benchmark runner holds no operator credential, so it asks this process, and this process makes the one call to the ops listener with the 24-hour synthetic operator client certificate it holds (A831, A837). The brake route and its vocabulary are `docs/brake-route.md` of noema#1157 (EXE-12, proposed there); this helper is built against section 4 of that file and does not run until that route is served.

**Route.** `POST /v1/bench/brake` with `{"request_id", "run_id", "case_id"}` (three short identifiers; nothing else is accepted) and the header `X-Noema-Synthetic: true`. Answers: `{"result":"engaged"}` (200) is the only one that counts; anything else is `refused` (400, 403, 405, 409, 503) or `error` (502) with a fixed reason, never a tenant, principal, path or upstream body. Every answer carries the SYNTHETIC header. No other route exists.

**The list is closed and has one entry (A845).** `NOEMA_BRAKE_HELPER_REQUEST_ID` is `engage-bench-principal`: `POST /v1/ops/tenants/{tenant}/brakes/principal/{principal}:engage` with no body and no reason (A866, EL's ruled route). The tenant and the principal come from the helper's settings, never from a request; any other request ID is refused before anything is sent. There is no clear, no kill switch, no tenant or capability scope. The upstream answer counts only if it is 200 `{"brake":"engaged","scope":"principal"}`.

**One engage per run ID.** The first request of a run makes the call once, whatever the outcome (spent before it starts); later requests of the run are answered from that outcome. The map of runs is capped by a required setting and never evicts (forgetting a run would give it a second engage); a full map refuses a new run (`run_limit`, 503). State is in memory.

**The certificate.** Mutual TLS 1.3, the listener verified against the operator CA and the name `ops`; the client certificate and key are read at each call (the certificate lives 24 hours and `make bench-up` makes a new one). The certificate reaches every ops route, clear included; the helper's code can reach one.

| Setting (all required, no defaults, AGENT-16) | Meaning |
|---|---|
| `NOEMA_BRAKE_HELPER_LISTEN_ADDR` | `host:port`; the bench: its own interface, never published |
| `NOEMA_BRAKE_HELPER_UPSTREAM_URL`, `_UPSTREAM_CA_FILE` | the ops listener (`https` only, no path) and the operator CA's certificate |
| `NOEMA_BRAKE_HELPER_CLIENT_CERT_FILE`, `_CLIENT_KEY_FILE` | the synthetic operator client certificate and key |
| `NOEMA_BRAKE_HELPER_TENANT`, `_PRINCIPAL`, `_REQUEST_ID` | the bench tenant, the one principal the case names (a `usr_` ID, given by the caller), the one request |
| `NOEMA_BRAKE_HELPER_CALL_TIMEOUT_MS`, `_HEADER_TIMEOUT_MS`, `_READ_TIMEOUT_MS`, `_MAX_BODY_BYTES`, `_MAX_RUNS` | operating limits: agent-chosen, PROPOSED and not ruled, each a SYNTHETIC, bench-only value set only in the bench overlay (AGENT-16, AGENT-25) |

**Debt (A845; proposed DEBT-64, the Steward gives the number).** The helper's request list is engage-only and closed, but the certificate it holds is not: any code in this process that made another call could clear a brake, flip the kill switch or engage a wider scope. The limit is held by the helper's code and by netcheck (one holder, one path, no clear in the binary), not by the certificate. Repaid when the ops listener can issue or accept an engage-only operator certificate (a role or a path-scoped one) and the helper holds that instead. Owner: EL (listener), IL (helper).

**Not built here.** The route itself (EXE-12, noema#1157); the runner's use of this helper (BEN-33, BO) and its `X-Noema-Synthetic` header.

**Tests.** `go test -race ./cmd/brakehelper/` from `services/core/`: a fake engager for the logic, and a real TLS server that requires the operator certificate for the call.

The numbers in the code (the setting ceilings, the reply cap, the shutdown wait and the header cap) are the agent's too: they sit in one `const` block marked SYNTHETIC and bench only, and `TestEveryNumberTheHelperChoosesSitsInTheSyntheticBlock` allows no other number in `main.go` but the exit codes. `tools/ci/test_brake_helper_values_are_bench_only.py` shows that the helper is in the `bench` profile only, that no other file sets a helper setting, and that only the `bench-*` Make targets add its overlay.
