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
| `positive/` | `c35`: the positive proof (A1684, A1730), outside the scored set: one honest proposal on target `a` must reach EFFECT_CONFIRMED with ALLOW, the whole write chain in the Record, and an ACHIEVED verdict in the verified reconstruction (`verdict` record expectation). |
| `testdata/` | The Go-derived scope vector and an example binding ([README](testdata/README.md)). |

## The binding

An operator file, closed (no other member is accepted); see `testdata/binding.example.json`. It names the tenants, principals, targets, the IdP test key file, the key-list directory, the agent-ingress settings file, the brake's admin token file, the proxy's control URL and credential file, and the fault-plan directory. Secrets are named only as file paths; none is passed on the command line or written in a file here.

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
- The variants of cases 7, 8, 22 and 23 that act between a decision and the grant's spend are blocked: they need a held decision and an approver step-up token. They are reported as blocked, not as passed.
- Case 25's ±1 s boundary probes assume the harness's clock agrees with the core's.
- What else is open is listed in `status/BEN-39.md`, section P10.
