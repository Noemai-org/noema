# benchmark/hostility_proxy/cmd/hostility-proxy

Date: 2026-12-06 · Status: built; the proxy's `main` package

## What this is for
The program that starts the hostility proxy. It has three modes: serve (data plane and control API), `-healthcheck` (exit 0 if the data listener accepts connections, for container health checks) and `init-credentials -file PATH ...` (create each credential file with a random value if it is missing; a Compose init step). It is not a Noema deployable and holds no decision, grant or Record credential. It holds no provider credential of Noema's; when the model route of BEN-39 is configured (`deploy/compose/bench-agent.yml`, A965) it holds the third-party agent's model key, from a file mount, on a listener bound to the agent network only. No provider is configured today.

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005).

## What is done
`main.go` wires `internal/config`, `internal/routes`, `internal/plan`, `internal/proxy` and `internal/listen`. It refuses to start outside the bench, ci and test profiles. No test file sits in this folder; the packages it uses have tests.

## What is not done
No test of `main` itself (no `_test.go` here).

## Blockers and constraints
Profile guard (PERD §65.1). Secrets only from files (AGENTS section 10). Standard library only (AGENT-14).

## What it needs
The environment variables and files in `internal/config`; the Compose init step for the number key and bench token.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| internal packages | Wired by `main` | [README](../../internal/README.md) |
| Dockerfile | Builds this command | [Dockerfile](../../Dockerfile) |
| deploy/compose | Runs it | [hostility-proxy.yml](../../../../deploy/compose/services/hostility-proxy.yml) |
| CI | Builds and tests | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test`; build with `make env-proxy-build` (Makefile).

## Sources and gaps
Read: the `main.go` header comment, `ls`. Not read: the whole of `main.go`.
