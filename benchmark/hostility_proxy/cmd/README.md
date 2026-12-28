# benchmark/hostility_proxy/cmd

Date: 2026-12-06 · Status: container folder; one command

## What this is for
Holds the entry point of the hostility proxy module. See [hostility-proxy](hostility-proxy/README.md).

## Tasks and requirements
- ENV-09 – Hostility proxy – Done per tasks.csv.

## What is done
One command: `hostility-proxy`.

## What is not done
Nothing recorded.

## Blockers and constraints
Bench, ci and test profiles only; not a Noema deployable (PERD §65.1).

## What it needs
See the command's README.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| hostility-proxy command | The only child | [README](hostility-proxy/README.md) |
| Module | Parent | [README](../README.md) |

## How to run its tests
`make env-proxy-test` (Makefile).

## Sources and gaps
Read: `ls`. Nothing else.
