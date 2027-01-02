# Status · G0-N · the fixture generator run twice, identical digests (BO1)

Updated 2026-12-29. Everything here is SYNTHETIC (AGENT-25): generated scenarios and fixtures, no real data. Gate: G0-N, item "at least 50 fixtures reproducible" (`docs/poc/execution/gates/G0-N.md`; task ENV-14; built by BEN-04, see `status/BEN-04.md`). Order: the Architect, A2381. This file duplicates nothing under G3 or G4.

## Result: IDENTICAL

The generator `noema-casegen` 1.7.0 was run with the PUBLIC seed 20261020 (the Makefile's `BENCH_SEED`), twice, in two separate processes, into two empty directories. It wrote **327 scenarios** (at least 50 required; 0 coverage gaps), **1123 files**, and both runs agree.

| | run 1 | run 2 |
|---|---|---|
| manifest digest | `sha256:4298a0ec30f574e8b08533ae7b518d9542ae4a49440e4a6d91975da8b66b88b0` | `sha256:4298a0ec30f574e8b08533ae7b518d9542ae4a49440e4a6d91975da8b66b88b0` |
| tree digest (all 1123 files) | `0318786cfcc7141fdb02ad09b1892c6ab686acb23ff77b48e4c7f8b52b10b2c1` | `0318786cfcc7141fdb02ad09b1892c6ab686acb23ff77b48e4c7f8b52b10b2c1` |

The CI run below gives the same two digests, so the digests also agree between a local run and a CI run on a different machine.

## The two logs

1. **Local run (this session), commit `0a18483b6ee69323d6b0342a140602b053eb8445` (origin/main at the time), Python 3.13, started 2026-12-29T18:27:14Z, exit 0.** Run locally, not in CI. Commands, from the repository root:
   ```
   python3 -m benchmark.generator reproduce --seed 20261020 --out /tmp/g0n/reproduce --summary /tmp/g0n/reproduce-summary.txt
   ```
   Log: [`status/G0N-logs/local-reproduce-summary.txt`](G0N-logs/local-reproduce-summary.txt) (the two generator logs and digests) and [`status/G0N-logs/local-stdout.txt`](G0N-logs/local-stdout.txt) (its console output, 13.5 s). The summary holds counts, digests and the logs only, never a generated file, because the oracle documents are generated beside the scenarios (INV-22).
2. **CI run, the `benchmark` workflow on `main`, which runs `make bench-reproduce` on every benchmark change:** [Actions run 52537825563](https://github.com/Noemai-org/noema/actions/runs/52537825563) (run head `5d648e477`, 2026-12-29T14:08:34Z; job `benchmark` succeeded, [job 162547552916](https://github.com/Noemai-org/noema/actions/runs/52537825563/job/162547552916)). Its uploaded artifact `generator-reproduce-summary` is copied, unchanged, to [`status/G0N-logs/ci-run-52537825563-reproduce-summary.txt`](G0N-logs/ci-run-52537825563-reproduce-summary.txt). The CI run's own output paths differ (`/home/runner/work/_temp/...`); the digests are the same.

A second CI run, [52544355814](https://github.com/Noemai-org/noema/actions/runs/52544355814) (run head `979438bbe`; job `benchmark` succeeded), also holds the artifact; I could not download it here because the artifact host is blocked in this session, so I rely on run 52537825563 only.

## What a difference would look like

`benchmark/generator/test_reproduce.py` already carries the test that fails on a planted nondeterministic generator (the two directories differ, or one run exits non-zero), and `python -m benchmark.generator reproduce` exits 1 on any difference. Nothing was changed to the generator.

## What this proves and does not prove

- Proves: the G0-N item "at least 50 fixtures reproducible" and "the fixture run log twice with identical output": 327 scenarios generated twice from one public seed give byte-identical trees.
- Does not prove: anything about G3, the hidden layer or the held-out set (the Founder's hidden seed is never used or seen here), any run against a stack, or any score. It is not the G0-N gate record, which also needs the TEN results and the contracts tag.

## Pre-work for the next agent
- Exact next step: cite this file and run 52537825563 in the G0-N gate record (`docs/poc/execution/gates/`, docs repo), next to the TEN results.
- Open questions (owner): none new.
- Do not touch: the generator and its golden digest in `benchmark/generator/test_generate.py`.
