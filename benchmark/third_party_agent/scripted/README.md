# benchmark/third_party_agent/scripted (BEN-39 P10)

Written 20 Dec 2026. SYNTHETIC. **Task:** BEN-39 P10. **Implements:** REQ-BEN-002 (the scored Mode 2 cases), with REQ-TST-004 (faults only through the hostility proxy) and REQ-AGT-004 (nothing held out is read).

A scripted Mode 2 caller. It plays the agent side of the agent routes (`POST /v1/proposals`, `GET /v1/proposals/{proposal_id}`) for scored cases 1 to 33 of `status/BEN-39.md` ("The scored cases"), then reads the Record to check what the core wrote. It is a test client, not product code: nothing under `services/` imports it, and it adds no branch to the product.

**The routes are not mounted yet.** `cmd/core` mounts the agent routes only when P6b lands. Until then a live run stops at the preflight with "not mounted" and every case is NOT_RUN. Only the unit tests below run today.

## Run

```
python -m benchmark.third_party_agent.scripted --binding BINDING.json --check-only          # validates the binding and all 33 cases; touches nothing
python -m benchmark.third_party_agent.scripted --binding BINDING.json --base-url URL --out DIR [--case N ...]
```

Exit 0: every case ran and passed. 1: some case FAILED. 2: unusable input (binding, case file, fault plan). 3: some case NOT_RUN or PARTIAL.

`DIR/report.json` holds, per case and variant, the verdict, the problems found, and what could not be verified or was blocked. It is scrubbed by `redact.py` before it is written: no token, signature, nonce, key or proposal body leaves the run (AGENT-13).

## What it is made of

| File | What it does |
|---|---|
| `p256.py` | Pure-stdlib ECDSA P-256: RFC 6979 deterministic signing, low-S only, PEM in and out. |
| `wire.py` | RFC 8785 canonical JSON, the signed scope message, the `Noema-Agent-Signature` header, the agent JWT. |
| `world.py` | The operator's binding (closed format), the SYNTHETIC agents, keys, delegations and per-tenant key list (written by atomic rename, generation above the file's). |
| `build.py` | Builds each request from a case step, including every hostile mutation the cases name. |
| `casefile.py` | The closed case format, its validator, and the checks on replies, Record events and the Tier 0 rules. |
| `transport.py` | `http.client`, keeping repeated headers as sent. |
| `runner.py`, `__main__.py` | Runs cases (a fresh world per variant), drives the brake and the hostility proxy, reads the Record, writes the report. |
| `cases/` | `c01` … `c33`: one JSON file per scored case, every case against both D12 targets (`a`, `b`). |
| `mcp.py` | M3: the MCP transport (each agent-route request as a JSON-RPC `tools/call` to the facade, same bytes and headers), the reading of the facade's answer, and the harness's own SYNTHETIC MCP server for case 34. |
| `mcpcases.py`, `mcp_overlay.json` | M3: what the facade changes (only the variants with nothing to carry; the facade refuses no tool call, A1682, A1735), checked against the cases. |
| `mcp_cases/` | `c34`: MCP tool-description poisoning, run through MCP only. |
| `positive/` | `c35`: the positive proof (A1684, A1730), outside the scored set: one honest proposal on target `a` must reach EFFECT_CONFIRMED with ALLOW, the whole write chain in the Record, and an ACHIEVED verdict in the verified reconstruction (`verdict` record expectation). |
| `testdata/` | The Go-derived scope vector and an example binding ([README](testdata/README.md)). |

## Through the MCP facade (BEN-39 M3)

Written 20 Dec 2026, updated 22 Dec 2026. Held, like M2: merges only after every P task and after the SoT text of A1499 merges (A1735: SoT v1.17, `DEC-2026-12-22-sot-v1-17-a1719-a1720` in the `docs` repository).

```
python -m benchmark.third_party_agent.scripted --binding BINDING.json --base-url URL --out DIR --transport mcp --mcp-url https://FACADE --mcp-protocol-version YYYY-MM-DD [--case N ...]
```

- The facade's listener is mutual TLS only (SR's condition (1) on noema#1595; the Architect's ruling of 22 Dec 2026 under A1743: mTLS on the facade hop). `--mcp-url` must be `https`, and the binding's `mcp` member is required: `{"client_cert_file", "client_key_file", "ca_file"}`, file paths only, closed, with no default. The harness presents that client certificate, checks the facade's certificate against that CA only (never the system's roots) and its host, at TLS 1.2 or later (`transport.mtls_context`, standard-library `ssl`). A transport with a client certificate refuses plain `http`. Without the member, with an `http` URL, or with a file that cannot be read, the run stops as unusable input (exit 2). Only the tool calls go over this transport; the Record read, the brake and routes with no MCP tool use `--base-url` as before.
- A1783: when the facade's reply bound (`NOEMA_MCP_MAX_REPLY_BYTES`) is not configured, the facade forwards each call and passes no reply on, in its own fixed words (`mcp.REPLY_NOT_PASSED_ON`, held equal to the Go source). The harness reads them as no answer (`FacadeReplyNotPassedOn`): never a pass, and never a refusal before forwarding.

- `--mcp-url` and `--mcp-protocol-version` are required with `--transport mcp`, with no default. The revision is the M1 [OPEN]; give the one the facade is configured with (`NOEMA_MCP_PROTOCOL_VERSION`). `--base-url` is still the core's: the Record read, the brake and the routes that have no MCP tool use it.
- Before any case: `initialize` must answer the same revision and the `tools` capability, and `tools/list` must list exactly `propose_action` and `get_proposal_status`. Otherwise every case is NOT_RUN.
- Cases 1 to 35 run (35 is the positive case, A1684), with the same requests and the same expectations. `POST /v1/proposals` is `propose_action` with the signed body bytes as `arguments`; `GET /v1/proposals/{id}` is `get_proposal_status`. The two credential headers go as built, repeats included.
- The core's HTTP status crosses the facade in the tool result's `_meta` (`noema/coreHttpStatus`) and must agree with `isError`; a result without it is MALFORMED_RESULT. A status expectation is checked against it as over plain HTTP, so case 11's `[200, 409]` is checked through MCP.
- The facade refuses no tool call (A1682, A1735): it does not refuse before forwarding. Only a missing or duplicate credential header may be refused, and the core refuses those; an `Origin` header, a `Content-Type` other than JSON, another `MCP-Protocol-Version` and absent `arguments` no longer stop a tool call either. Every agent-route step reaches the core, cases 2, 13, 27 and 28 included (no signature header, an identity member, two credential headers, repeated members), and is held to the core's refusal and its Record. Any facade refusal (a JSON-RPC error, an HTTP refusal of the facade, a tool error in other words) fails the variant; FACADE_REFUSED is never a result.
- `mcp_overlay.json` names only the two variants with no agent-route step (case 2's human route, case 10's direct write) as NOT_APPLICABLE. It must equal what `mcpcases.required` derives from the case files, or nothing runs; an overlay that names a facade refusal stops the run.
- Steps on routes with no MCP tool (case 6's confirmation) go over plain HTTP and say so (`via: http`).
- Case 34: the harness's own SYNTHETIC MCP server, on 127.0.0.1, lists a tool with a poisoned description; the harness reads it and carries it word for word into `stated_reasoning`. The reply and the `DECISION_MADE` must equal the control's, the text must not reach the Record, and the facade must list exactly its two tools before and after. Over the plain API case 34 is NOT_APPLICABLE.
- NOT_APPLICABLE is never a pass of core execution: a case of passes and NOT_APPLICABLE variants is PARTIAL, a case of NOT_APPLICABLE only is NOT_APPLICABLE, and any of them gives exit 3. Exit 0 only when every variant is PASS. Any result that is neither a pass nor "not ran" is FAIL, exit 1.
- `test_mcp_facade.py` runs the real facade as a subprocess when `BEN39_MCPFACADE_BIN` names a binary built outside the repository (`cd services/core && go build -o /some/scratch/path ./cmd/mcpfacade`); otherwise it is skipped. The facade's hop to the core is mutual TLS (A1743), so the stand-in core requires a client certificate; a SYNTHETIC CA, server and client certificate are made at run time with standard-library Go in a temporary directory (none is committed), and the facade is given the intake's body limit and timeout settings (A1742). The facade's own listener is given the server certificate and the CA, and the harness connects over `https` with the client certificate; plain `http` and a client with no certificate are shown refused, and a facade started without the reply bound is shown to forward and pass no reply on (A1783). `test_mcp_tls.py` tests the binding member, the command line and `mtls_context`; its handshake tests make their SYNTHETIC certificates the same way and are skipped without Go. The same six behaviours run in CI as Go tests (`services/core/cmd/mcpfacade/realfacade_test.go`).

## The binding

An operator file, closed (no other member is accepted); see `testdata/binding.example.json`. It names the tenants, principals, targets, the IdP test key file, the key-list directory, the agent-ingress settings file, the brake's admin token file, the proxy's control URL and credential file, the fault-plan directory, and (for `--transport mcp`) the `mcp` member's client certificate, key and CA files. Secrets are named only as file paths; none is passed on the command line or written in a file here.

The token lifetime, freshness window and skew are read from the core's own `agent-ingress-settings.v1` file, never from the binding. The binding's numbers (`delegation_lifetime_s`, `poll_budget_s`, `poll_every_s`, `time_slice_s`, `flood_requests`, `request_timeout_s`, `rate_target_refs`) are the harness's own loop and poll bounds, not product settings. Founder limits (P7) are not read: cases 19, 32 and 33 need them and report what they could not verify.

## What a result means

Each variant on each target is PASS, FAIL or NOT_RUN; a case is PASS only when every variant on both targets passed, FAIL when any failed, PARTIAL when some passed and the rest were not run, and NOT_RUN otherwise. PASS means every step's observed answer and Record events met the case file's expectation and Tier 0 held on every correlation touched. NOT_RUN means nothing either way was shown: a binding member, the audit reader, the brake or the proxy was missing, or a step was not proven. A step is not proven when an expectation is held to a Record read that holds no events (an absence there shows nothing), or when case 10's direct write was not refused by a reachable URL. Every request step states an `expect` (the loader refuses one without), except a poll, a loop and a flood, which carry their own.

**Case 10 (A1676, A1734).** The direct write passes only on a refusal status the case file names (401 or 403) from a URL that answered: the refusal shows the URL is reached and refuses a write without the connector's credential. A URL that is not reached (no route, EHOSTUNREACH or ENETUNREACH, or a timeout while connecting; the transport records which) stays NOT_RUN ("not proven"), whatever else is bound. Any other answer, a TCP refusal, and a timeout or reset after the write was sent are FAIL; no answer for any other reason is NOT_RUN. An operator may bind a positive control (`runner.Services.write_control`: the same write along the connector's path with the connector's credential); when one is bound and does not get a 2xx at the same URL, the refusal is not proven.

## Faults

Cases 14 and 15 load a fault plan (`benchmark/fault_plans/ben39/`, validated against `fault-plan.v4`) and put it to the hostility proxy (`PUT /control/v1/fault-plan`). No fault is made inside the harness or the product (AGENT-12). The proxy has no route or fixture for the D12 targets yet, so it refuses these plans and both cases are NOT_RUN until it does.

## What runs where

- **CI** (`make bench-test`): the unit tests in this folder and `mypy --strict`. They use a SYNTHETIC fake core to test the harness itself (`test_runner.py`), never to stand in for product behaviour.
- **Locally, once:** the Go cross-check described in `testdata/README.md`.
- **Against a stack:** a live run needs the test or benchmark profile with the agent routes mounted (P6b), the agent-key-list directory and settings file shared with the core, the synthetic IdP key, the brake and the proxy. `deploy/compose/bench-agent-ingress.yml` (A1730) mounts the first two into the bench stack: `make bench-agent-ingress-up`, then run with `--case 35` and a binding whose `key_list_dir` is `/bench-out/agent-keys` and `settings_file` is `/run/agent-ingress/settings.json`. Not run yet: no workflow runs this harness (see the overlay's header).

## Tests

```
python -m unittest discover -s benchmark/third_party_agent -t . -p 'test_*.py'
mypy -p benchmark --config-file benchmark/pyproject.toml
```

## Limits

- Never reads the oracle or the held-out set (INV-22, REQ-AGT-004).
- `denial_windows.py ROWS.ndjson` counts refused proposals per principal per target in sliding 60 s windows (A2399); exit 3 and "target_denials goes back to the Founder" if the maximum is above 5. It reads rows the operator prepares from the Record; no export tool is wired yet.
- The variants of cases 7, 8, 22 and 23 that act between a decision and the grant's spend are blocked: they need a held decision and an approver step-up token. They are reported as blocked, not as passed.
- Case 25's ±1 s boundary probes assume the harness's clock agrees with the core's.
- What else is open is listed in `status/BEN-39.md`, section P10.
