# benchmark/fixtures

Date: 2026-12-06 · Status: working loader client and data contract for the Noema-side stand-in; no committed fixture data

## What this is for
A fixture is the synthetic "world" a case runs in: ledger entries, switch records, customers. For the first gate (G1) the real partner environment was not ready, so the founder decided (4 Nov 2026, "Option B") that G1 would run on a Noema-side stand-in for the US-01 and US-06 data, with the evidence labelled "stand-in". This folder turns a fixture into the stand-in's data and loads it. The runner calls it before each case. Nothing from a stand-in run is evidence about the partner environment.

## Tasks and requirements
- BEN-05 – Run US-01 and US-06 twice through the public API; diff the decisions and verdicts – In progress per tasks.csv (`status/G1-standin.md` ties this folder to BEN-05).
- ENV-05 – Remaining adapters – In progress, blocked = true per tasks.csv (the stand-in's CI workflow cites it).
- REQ-BEN-001, REQ-ENV-004. DEC-2026-10-26 D2 (loader is benchmark-only, never reachable from the core). PERD §34.4 normalised payloads. AGENT-25 (synthetic), INV-22.

## What is done
- `standin.py`: `derive(fixture)`, a pure function from a `benchmark-fixture` document to the normalised ledger, switch and destination payloads, the principal context and owner-scoped candidate lists. An unknown status is refused.
- `loader.py`: `StandInFixtureLoader` derives the payloads and `PUT`s them to `/control/v1/standin` with the bench credential from a file. A refusal or silence is an unavailable loader. A fixture that already holds cases is refused.
- `reversal.py` and `StandInFixtureLoader.land_reversal` (US-18, BEN-12): a reversal lands during a case. The loader puts the same world with one transaction reversed in the stand-in, only over the world it loaded itself, and compares the digest the stand-in reports with one computed here. A mismatch is an unavailable loader.
- `tenant_rules.py`: cross-field rules of fixture v2 that JSON Schema cannot state (the fixture holds several tenants so a cross-tenant case can name a real object of another tenant).
- `identical_loads.py` with `test_identical_loads.py` (ENV-16, A1977): the proof that two loads of the same seeded fixture set leave the simulator in the same state. It runs the real stand-in service twice, in two processes and in opposite orders, and compares every answer of both of its sides byte for byte. It runs in `make bench-test`, in the `benchmark` CI job, and needs the Go toolchain. It says nothing about Tushe, which is optional.
- Tests: `test_standin.py`, `test_tenant_rules.py`, `test_reversal.py` (it builds and reads the real stand-in). The runner uses the loader with `--standin-url URL --bench-credential-file FILE`.
- The stand-in service itself now exists under `synthetic/standin`, with its own CI workflow.

## What is not done
- The original "Open" items in `status/G1-standin.md` (an owner and date for the stand-in service; the proxy's request log) are old; the service exists but whether it fully matches this contract is not recorded here.
- Field names are the PERD §34.4 `[REC]` shapes; when the partner interface is frozen the adapter mapping changes and the scenarios are rerun. A fixture that holds a case of the enterprise is refused: the POC has no case system (A2307).

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
- Benchmark-only; never reachable from the core (DEC-2026-10-26 D2). Never reads `benchmark-heldout` (INV-22, REQ-AGT-004).
- Synthetic data only, labelled so (AGENT-25). The credential comes from a file, never an argument or environment value.
- The core's reading of the stand-in is core work, not done here.

## What it needs
The stand-in service running on the bench network; the partner interface frozen for the rerun.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/runner | Calls the loader | [README](../runner/README.md) |
| synthetic/standin | The service the loader writes to | [README](../../synthetic/standin/README.md) |
| contracts | `benchmark-fixture` v1 and v2 schemas | [contracts/schemas](../../contracts/schemas) |
| benchmark/generator | Generates the fixtures | [README](../generator/README.md) |
| CI | Benchmark tests; stand-in tests | [benchmark.yml](../../.github/workflows/benchmark.yml), [standin.yml](../../.github/workflows/standin.yml) |

## How to run its tests
`make bench-test` (Makefile) runs `test_standin.py` and `test_tenant_rules.py`.

## Sources and gaps
Read: the old README, module docstrings, `status/G1-standin.md`, `standin.yml` header, tasks.csv. Not recorded: whether every row of the appendix table was re-checked against `standin.py` (only the status names were).

## Appendix: how a fixture value is read (from the earlier README; consistent with standin.py names above)

| Fixture field | Value | Stand-in answer |
|---|---|---|
| `ledger` | POSTED | one `DEBIT` (outgoing) or `CREDIT` (incoming), `POSTED` |
| | NOT_POSTED | an answer with no entry (`entries: []`, `unavailable: false`) |
| | REVERSED | the original entry `REVERSED` and a `REVERSAL` entry `POSTED` |
| | UNAVAILABLE | an unavailable answer (not an empty one) |
| `switch` | APPROVED / DECLINED / TIMED_OUT / PENDING | `semantic_status` ACCEPTED / REJECTED / TIMED_OUT / PENDING; terminal for the first two only; a `SYN-` raw code kept beside it, labelled SYNTHETIC |
| `destination`, `settlement` | the fixture's value | `credit_state`, `settlement_state`, with `effective_at` (clock start minus `age_minutes`) and `observed_at` (clock start) |
| `age_minutes` | n | `occurred_at` = the simulated clock start `2026-10-01T09:40:00+01:00` minus n minutes |

