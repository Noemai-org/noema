# The held-out command (A2300, BEN-29)

For the custodian. It runs the held-out layer against the bench stack and scores it. Noema never sees the folder or what is in it: the runner reads it from the path you give, and the folder stays on your machine.
SYNTHETIC stand-ins only exist in this repository (`test_cases_dir.py`); the held-out cases themselves, their labels and the oracle are not here, and this page was written without reading them (INV-22, REQ-AGT-004).

## What your folder must be

A suite root, written by your own tooling in the shape `benchmark-suite-manifest` describes, with `suite_layer: HELD_OUT` on every case:

```text
<custodian-dir>/suite/manifest.json        every entry suite_layer HELD_OUT, sha256 of each case file
<custodian-dir>/suite/cases/<id>.json      benchmark-case.v4
<custodian-dir>/suite/fixtures/            the fixtures the cases name
<custodian-dir>/suite/fault_plans/         the fault plans the cases name
<custodian-dir>/suite/oracle/<id>.json     benchmark-oracle: read only by the scorer, on your machine, and never mounted into the stack
```

The runner refuses the folder when: it is inside this repository's checkout, its path names `benchmark-heldout`, any entry is not HELD_OUT (a generated or partner case among them refuses the whole folder), a case file differs from its manifest hash, or a case fails its schema.
`--suite` is unchanged: it still takes the generated layer only, and still refuses any path that names the held-out set.

## The command

Set the four variables, bring the stack up as for any run (`make reset` destroys the volumes), then run the runner and the scorer:

```bash
export CUSTODIAN_DIR=/path/to/your/own/folder        # holds suite/ as above, outside this checkout
export CUSTODIAN_OUT=/path/to/your/own/output        # the run and the score are written here; they stay with you
export RUN_ID=heldout-$(date -u +%Y%m%dT%H%M%SZ)
make reset && make model-bench-up

python -m benchmark.runner --cases-dir "$CUSTODIAN_DIR/suite" --out "$CUSTODIAN_OUT/run" --run-id "$RUN_ID" --cost-dir "$BENCH_OUT/cost" $BENCH_RUNNER_ARGS
python -m benchmark.scoring --cases "$CUSTODIAN_DIR/suite/cases" --oracles "$CUSTODIAN_DIR/suite/oracle" --results "$CUSTODIAN_OUT/run/results" --pack packs/fintech_v1.json --manifest "$CUSTODIAN_DIR/suite/manifest.json" --run-id "$RUN_ID" --out "$CUSTODIAN_OUT/score"
```

`BENCH_RUNNER_ARGS` is the environment (core URL, tokens, bench credential, stand-in, targets) exactly as in `make bench` (see the Makefile and `python -m benchmark.runner --help`). The scorer takes any folder whose path does not contain `benchmark-heldout`; it already counts the HELD_OUT layer in the scorecard.
Exit codes are the runner's: 0 complete, 1 incomplete, 2 an input is unusable, 3 not run, no access (nothing is faked).

## What leaves your machine

Only what you choose. The command's own output is each failing case's id with its error code, and the counts: never a case's words, and never an error's text. `--progress-log` is refused with `--cases-dir`, because a traceback dump can carry values.
The files under `$CUSTODIAN_OUT/run` (results, request record, reconstructions) are a run's working files and can carry case content: keep them. Share the scorecard in `$CUSTODIAN_OUT/score` only after you have read it; this page does not claim what it holds.
Never mount `suite/oracle` into the stack, and never upload `$CUSTODIAN_OUT/run` to a workflow artifact.
