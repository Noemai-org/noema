# benchmark/cases

Date: 2026-12-06 · Status: intentionally empty folder; holds only an authoring guide

## What this is for
A benchmark case is one fully specified situation (a customer request, the facts, the events, the fault plan and what must happen). This folder is where cases would live, but generated cases are not committed: the generator writes them to `benchmark/out/` (git-ignored) on each run. The one real file here is the guide for people writing cases by hand, mainly the held-out batch, which is written by the benchmark owner alone in a separate private repository.

## Tasks and requirements
- BEN-01 – Benchmark case schema and validator – Done (tasks.csv). REQ-BEN-001.
- BEN-10 – Case generator with four mutation kinds – Done (tasks.csv).
- BEN-11 – First held-out batch (at least 40 cases), written by B only – Backlog, blocked = true.
- BEN-19 – Held-out set complete – Backlog, blocked = true. REQ-BEN-003.
- BEN-16 – Assemble the full suite – In progress, blocked = true.
- PERD §48.2 (case shape). INV-22 and REQ-AGT-004 (held-out unreachable).

## What is done
`AUTHORING-GUIDE.md`: the case and oracle formats, the twenty-one required case fields, the rules each case must obey, a skeleton with placeholders, and the checks an author can run. It contains no held-out content.

## What is not done
No committed cases. `status/BEN-04.md` records that this is by design: the generated set is reproducible from a version and a seed and would duplicate the generator if committed. The held-out cases are not in this repository and are not read here.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
- Held-out material is unreachable from this repository; nobody here reads, requests or infers it (INV-22, REQ-AGT-004).
- Cases hold expectations, never ground truth; the true target belongs in the oracle only (AUTHORING-GUIDE §1).
- Contract changes follow AGENT-15. `/benchmark/` is a protected path in `.github/CODEOWNERS`.

## What it needs
The benchmark owner (a founder) for the held-out batch; the private `benchmark-heldout` repository and its permissions (BEN-28, GOV-03 are Backlog per tasks.csv).

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/generator | Produces the generated cases | [README](../generator/README.md) |
| benchmark/scoring | Reads cases and oracles | [README](../scoring/README.md) |
| benchmark/runner | Runs cases | [README](../runner/README.md) |
| case contracts | Case and oracle schemas | [contracts/schemas](../../contracts/schemas) |
| Authoring guide | How to write a case | [AUTHORING-GUIDE.md](AUTHORING-GUIDE.md) |
| CI | Benchmark tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
No test command found for this folder alone. `make bench-test` covers the benchmark package; the guide's section 7 lists checks an author can run.

## Sources and gaps
Read: the old README, AUTHORING-GUIDE headings, status/BEN-04.md, tasks.csv. Not recorded: how many cases the generator makes at the current version (see the generator README).
