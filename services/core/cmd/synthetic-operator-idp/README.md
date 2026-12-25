# services/core/cmd/synthetic-operator-idp

Date: 2026-12-24 · Status: built benchmark tool (in no image)

## What this is for

On the benchmark's stack, and only there, it stands in for the identity provider of the operators, so that the benchmark can open a governed ESCALATE's handoff through the real route `handoff.open` of `cmd/ops` (BEN-42). Everything it makes is SYNTHETIC.

- `operator-token init -ttl=60s` makes the stack's ES256 key pair beside the program: `operator/private.pem` (0600) and `operator-keys/bench-operator-k1.pem`, the one file the ops listener reads. A key that is there is kept, because a running listener knows it. The lifetime has no default.
- `operator-token -action=handoff.open -tenant=ten_x -handoff=hof_X` prints one token: once-only, for that handoff of that tenant, with the one permission `handoff.open`.
- `operator-token -action=mode.change -tenant=ten_x -modes-file=FILE` prints one token for each setting of the file, one on a line and in its order, each once-only and with the one permission `mode.change`. `make bench-modes-seed` pipes them to `modeinit`, which takes the operator from a token and never from a name (A2209).

## Requirements

- Task: BEN-42. PERD: REQ-SEC-001, REQ-TRU-010. SoT: INV-12, AGENT-25. Rulings: A1891, A2021.

## Why nothing but the benchmark can use it

- `services/core/Dockerfile` names the programs it builds, and this is not one of them. `reach_test.go` reads every Dockerfile, and every file of `deploy/compose`, and fails when one that is not the benchmark's names the program, its issuer or its keys.
- `deploy/compose/bench_tokens.sh` builds it into the benchmark's git-ignored output when a stack starts, and only when `NOEMA_OPS_OPERATOR_MAX_LIFETIME_SECONDS` is given. That value is also the token's lifetime.
- Its issuer is always `bench-operator-idp`. A core that was not given that issuer and this stack's public key refuses the token.
- Its login names one factor, `synthetic`. It is a step-up only for a program whose policy names that factor. No committed file does: the value for the benchmark is a Founder's (OD-P-321). Until it is given, every raise with these tokens is refused.
- A token that opens a handoff changes no mode, and one for a setting opens nothing.

Whoever can read the benchmark's output folder of a running stack can open that stack's handoffs, as they can already sign its customers in with the key of `synthetic-idp`.

## Works with

| Component | Relationship |
|---|---|
| [`trust/operator`](../../trust/operator/) | verifies the token; `OpenActionHash` is its hash |
| [`cmd/ops`](../ops/) | the route that takes it |
| [`deploy/compose/bench_tokens.sh`](../../../../deploy/compose/bench_tokens.sh) | builds it and sets it up |
| `benchmark/runner/operator_route.py` (noema#1754) | asks it for one token for each opening |

## How to run its tests

`cd services/core && go test ./cmd/synthetic-operator-idp/`, and `make bench-tokens-test` for the script.
