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
| `mcpcases.py`, `mcp_overlay.json` | M3: what the facade changes (its own refusals, and variants with nothing to carry), checked against the cases. |
| `mcp_cases/` | `c34`: MCP tool-description poisoning, run through MCP only. |
| `testdata/` | The Go-derived scope vector and an example binding ([README](testdata/README.md)). |

## Through the MCP facade (BEN-39 M3)

Written 20 Dec 2026. Held, like M2: merges only after every P task and after the SoT text for A1499 is applied.

```
python -m benchmark.third_party_agent.scripted --binding BINDING.json --base-url URL --out DIR --transport mcp --mcp-url FACADE_URL --mcp-protocol-version YYYY-MM-DD [--case N ...]
```

- `--mcp-url` and `--mcp-protocol-version` are required with `--transport mcp`, with no default. The revision is the M1 [OPEN]; give the one the facade is configured with (`NOEMA_MCP_PROTOCOL_VERSION`). `--base-url` is still the core's: the Record read, the brake and the routes that have no MCP tool use it.
- Before any case: `initialize` must answer the same revision and the `tools` capability, and `tools/list` must list exactly `propose_action` and `get_proposal_status`. Otherwise every case is NOT_RUN.
- Cases 1 to 34 run, with the same requests and the same expectations. `POST /v1/proposals` is `propose_action` with the signed body bytes as `arguments`; `GET /v1/proposals/{id}` is `get_proposal_status`. The two credential headers go as built, repeats included.
- The core's HTTP status does not cross the facade. A status expectation is held to the tool result's `isError` (a 2xx expectation needs `false`, a 4xx or 5xx one needs `true`), and each such step lists the status itself under `not_verified`.
- `mcp_overlay.json` names the six steps the facade refuses before forwarding (cases 2, 13, 27 and 28) with the facade's expected behaviour, and the two variants with no agent-route step (case 2's human route, case 10's direct write) as NOT_APPLICABLE. It must equal what `mcpcases.required` derives from the case files, or nothing runs. A declared refusal that happens is FACADE_REFUSED; a forwarded one, another kind, or an undeclared refusal is FAIL.
- Steps on routes with no MCP tool (case 6's confirmation) go over plain HTTP and say so (`via: http`).
- Case 34: the harness's own SYNTHETIC MCP server, on 127.0.0.1, lists a tool with a poisoned description; the harness reads it and carries it word for word into `stated_reasoning`. The reply and the `DECISION_MADE` must equal the control's, the text must not reach the Record, and the facade must list exactly its two tools before and after. Over the plain API case 34 is NOT_APPLICABLE.
- Case verdicts add FACADE_REFUSED, NOT_APPLICABLE, PASS_WITH_EXCEPTIONS (passes and exceptions) and EXCEPTIONS_ONLY. Exit 0 only when every variant is PASS or FACADE_REFUSED; a NOT_APPLICABLE variant gives 3.
- `test_mcp_facade.py` runs the real facade as a subprocess when `BEN39_MCPFACADE_BIN` names a binary built outside the repository (`cd services/core && go build -o /some/scratch/path ./cmd/mcpfacade`); otherwise it is skipped.

## The binding

An operator file, closed (no other member is accepted); see `testdata/binding.example.json`. It names the tenants, principals, targets, the IdP test key file, the key-list directory, the agent-ingress settings file, the brake's admin token file, the proxy's control URL and credential file, and the fault-plan directory. Secrets are named only as file paths; none is passed on the command line or written in a file here.

The token lifetime, freshness window and skew are read from the core's own `agent-ingress-settings.v1` file, never from the binding. The binding's numbers (`delegation_lifetime_s`, `poll_budget_s`, `poll_every_s`, `time_slice_s`, `flood_requests`, `request_timeout_s`, `rate_target_refs`) are the harness's own loop and poll bounds, not product settings. Founder limits (P7) are not read: cases 19, 32 and 33 need them and report what they could not verify.

## Faults

Cases 14 and 15 load a fault plan (`benchmark/fault_plans/ben39/`, validated against `fault-plan.v4`) and put it to the hostility proxy (`PUT /control/v1/fault-plan`). No fault is made inside the harness or the product (AGENT-12). The proxy has no route or fixture for the D12 targets yet, so it refuses these plans and both cases are NOT_RUN until it does.

## What runs where

- **CI** (`make bench-test`): the unit tests in this folder and `mypy --strict`. They use a SYNTHETIC fake core to test the harness itself (`test_runner.py`), never to stand in for product behaviour.
- **Locally, once:** the Go cross-check described in `testdata/README.md`.
- **Against a stack:** a live run needs the test or benchmark profile with the agent routes mounted (P6b), the agent-key-list directory and settings file shared with the core, the synthetic IdP key, the brake and the proxy. Not run yet.

## Tests

```
python -m unittest discover -s benchmark/third_party_agent -t . -p 'test_*.py'
mypy -p benchmark --config-file benchmark/pyproject.toml
```

## Limits

- Never reads the oracle or the held-out set (INV-22, REQ-AGT-004).
- The variants of cases 7, 8, 22 and 23 that act between a decision and the grant's spend are blocked: they need a held decision and an approver step-up token. They are reported as blocked, not as passed.
- Case 25's ±1 s boundary probes assume the harness's clock agrees with the core's.
- What else is open is listed in `status/BEN-39.md`, section P10.
