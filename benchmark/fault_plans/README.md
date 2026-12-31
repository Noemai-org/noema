# benchmark/fault_plans

Date: 2026-12-06, updated 2026-12-20 · Status: holds the BEN-39 P10 plans in `ben39/`; other fault plans are built elsewhere

## What this is for
A fault plan is a deterministic script of what goes wrong in a run (a dropped response, a timeout, a duplicate event), reproducible from scenario plus seed. This folder was reserved for them. In practice the plans are generated and translated by `benchmark/generator/faultplans.py` and carried inside each case, so nothing is stored here.

## Tasks and requirements
- REQ-ENV-004, REQ-ENV-005 (the old README). BEN-02 – fixtures, oracles and fault plans for US-01 and US-06 – Done per tasks.csv. BEN-09 – integration-hostility and duplicate cases – Done per tasks.csv.

## What is done
`ben39/` (BEN-39 P10): four SYNTHETIC `fault-plan.v4` plans for scored cases 14 (`TIMEOUT_AFTER_COMMIT`) and 15 (`IMPOSSIBLE_STATE`), one per D12 target, applied by the hostility proxy. The scripted harness ([scripted](../third_party_agent/scripted/README.md)) validates them and puts them to the proxy. The proxy has no route or fixture for the D12 targets yet (`target_a_write`, `ben39_target_a_impossible` and the others), so it refuses them until it does. The generator's fault-plan code and its tests are in [../generator](../generator/README.md).

## What is not done
Outside `ben39/`, no file of its own. Whether this folder will ever hold anything is not recorded.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
Nothing held out is read (INV-22). Fault effects come from a target's own bench faults or the hostility proxy, never mocked in tests (AGENT-12, REQ-TST-004).

## What it needs
A decision to keep or retire the folder; not recorded.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/generator | Builds and translates fault plans | [README](../generator/README.md) |
| benchmark/hostility_proxy | Applies transport faults | [README](../hostility_proxy/README.md) |
| synthetic/mock_ledger | The faults of a write | [mock_ledger](../../synthetic/mock_ledger) |
| CI | Benchmark tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
No test command found for this folder. `make bench-test` covers the generator's fault-plan tests.

## Sources and gaps
Read: the old README, `ls`, `generator/faultplans.py` header, tasks.csv. Not recorded: why the folder was kept.

**Fault families (A1056).** `fault-plan.v4` names a fault by a neutral family; the mapping from the v1 to v3 kinds is in [FAMILIES.md](FAMILIES.md). v1 to v3 stay frozen.
