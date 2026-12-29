# BEN-runner · runner decoupling from the oracle client (A2395)

## Session 2026-12-29 · BO1

### Audit table
| Item | What main satisfies | Missing |
|---|---|---|
| Runner has its own transport types | No. 12 runner modules import `HttpError`, `JsonClient`, `TransportError`, `note_refusal`, `read_secret`, `collect_refusals` from `benchmark.oracle_client.transport` (e.g. `benchmark/runner/api.py:9`, `adversary.py:21`, `evidence.py:28`, `policy.py:9`, `memory.py:11`, `reconcile.py:21`, `edge.py:8`, `run.py:28`). `env.py:10` and `__main__.py:18-22` import the client, counters, proxy log, target snapshots and access metric. | all of it |
| Contract defining the shape | Searched `benchmark/runner` and `contracts/` only. `contracts/` holds fault, error-envelope and result schemas; none defines the runner's HTTP client, its error types, secret reading, refusal collection or counters. | a contract |
| Import ban test | none | blocked by the above: it would be red with no fix that does not invent a shape |

### OPEN: runner transport shape has no contract
OPEN: no contract defines the shape of the runner's HTTP helpers (`JsonClient`, `HttpError`, `TransportError`, `read_secret`, `note_refusal`, `collect_refusals`) or of the counters, proxy log and target-state types `__main__.py` and `run.py` import. The shape lives only in `benchmark/oracle_client`, which I may not open (INV-22, A2328), so I cannot write the types "from the contract" without inventing them (AGENT-02).
- Why it matters: the runner cannot run, and its tests cannot import, without the package named for the oracle.
- Smallest safe default: the Architect names a contract (or a reviewer who may read the oracle path moves the HTTP helpers, error types and secret reader into a neutral package, e.g. `benchmark/transport`, in a PR of their own); the runner then imports from there, and the AST import-ban test lands in the same PR.
- Would invalidate it: a finding that the helpers carry oracle logic and cannot be neutral.
- `docs/open-decisions.md` does not exist in this repository, so the entry is here.

### Attack pass
Nothing was built, so nothing can regress. No file under `benchmark/oracle_client/` was opened, read, grepped or listed; only runner import lines were seen.

### Not done
Transport types, the runner edits and the import-ban test. All are stopped on the OPEN entry above.
