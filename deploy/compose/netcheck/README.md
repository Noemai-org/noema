# deploy/compose/netcheck

Date: 2026-12-06 · Status: built; the connection-test matrix, a static profile check and probes (about 2,300 lines of Python)

## What this is for

Netcheck proves the network rules of PERD §65.1: each service reaches exactly the targets it shares a network with, the oracle side is unreachable from the core and model, the model has no route out except `provider_egress`, and only the UI and the relay publish ports. `profiles.py` reads `docker compose config` for every profile (no daemon needed); `matrix.py` probes a running stack. Anyone changing a Compose file runs this.

## Tasks and requirements

- PLT-04 – Docker Compose with the six networks of PERD §65.1 and the profiles dev, ci, bench and demo – Done (tasks.csv)
- SEC-11 – Network policy check across the six networks – Done (tasks.csv)
- SEC-02 – Isolation tests – Done
- ENV-14 – G0-N (TEN-01 line printed by `matrix.py`) – In progress, blocked true
- ENV-04 – tasks.csv title is 'Normalised adapter payloads'; `status/ENV-04.md` also records this folder's bench wiring (Compose and credentials side) under that ID – In review, blocked true (tasks.csv)
- PERD REQs: REQ-OPS-001, REQ-SEC-002, REQ-ENV-002; PERD §65.1; SoT: INV-22, INV-29

## What is done

- `profiles.py` (static check of every profile, `--self-test` with a mutation table), `matrix.py` (live matrix, roles, egress, TEN-01 line), `probe.py`, `standin_probe.py`.
- `channel_egress.py` (TRU-25): the `channel_egress` network has the core only, is closed, and its host list fails closed. `test_channel_egress.py` is loaded by `test_profiles.py`, so `make net-matrix` runs it.
- `notices.py`: the rule of the notices overlay (BEN-12), its mutants and `test_notices.py`, which needs no Docker.
- `memory_recorder.py`: the same for the memory writer's overlay (MEM-01), with `test_memory_recorder.py`.
- Tests: `test_profiles.py` (20 test functions), `test_ten01.py` (7).

## What is not done

- `docker-compose.yml`'s header says the proxy and runner do not exist yet; netcheck itself already covers them (not changed here).

## Blockers and constraints

- The expected-network table is written out in the script, independently of the Compose file, on purpose; a new service must be added to it deliberately.
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.

## What it needs

- A running stack (`make up`) for the live matrix; Docker for `docker compose config`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | defines what it checks | [deploy/compose](..) |
| compose workflow | runs `profiles.py --self-test` | [.github/workflows/compose.yml](../../../.github/workflows/compose.yml) |
| bench-g1-stack workflow | runs `profiles.py` on the bench profile | [.github/workflows/bench-g1-stack.yml](../../../.github/workflows/bench-g1-stack.yml) |
| Makefile | `net-matrix` | [Makefile](../../../Makefile) |

## How to run its tests

`make net-matrix` (runs `profiles.py --self-test`, `test_ten01.py`, `test_profiles.py`, then the live `matrix.py`). Self-test alone: `python3 -I deploy/compose/netcheck/profiles.py --self-test` (as in `compose.yml`).

## Sources and gaps

- Read: docstrings of `matrix.py`, `profiles.py`, probes and tests, `Makefile`, `compose.yml`.
- No test was run.
