# benchmark/hostility_proxy/internal

Date: 2026-12-06 · Status: container folder; eight Go packages of the hostility proxy

## What this is for
The private packages of the proxy module. They cannot be imported from outside the module. The proxy is described in the [module README](../README.md).

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv (REQ-ENV-005, REQ-ENV-004, REQ-ENV-006).

## What is done
| Package | What it does |
|---|---|
| [clock](clock/README.md) | Time source: host or simulated |
| [config](config/README.md) | Settings from environment and files, profile guard |
| [jsonx](jsonx/README.md) | JSON tree edits: drift, skew, injection, event-feed |
| [listen](listen/README.md) | Control listener on the bench network only |
| [numbers](numbers/README.md) | Test account number rewriting |
| [plan](plan/README.md) | Fault plan parsing and decisions |
| [proxy](proxy/README.md) | Data plane, control API, effects, request log |
| [routes](routes/README.md) | Route allowlist |

## What is not done
See the module README's "What is not done".

## Blockers and constraints
Go standard library only (AGENT-14). Bench, ci and test profiles only (PERD §65.1). `/benchmark/` is protected in `.github/CODEOWNERS`.

## What it needs
See the module README.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Module | Parent | [README](../README.md) |
| Entry point | Wires the packages | [cmd/hostility-proxy](../cmd/hostility-proxy/README.md) |
| CI | Build and tests | [hostility-proxy.yml](../../../.github/workflows/hostility-proxy.yml) |

## How to run its tests
`make env-proxy-test` (Makefile).

## Sources and gaps
Read: package comments and file lists. Not recorded: test counts.
