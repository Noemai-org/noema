# SBX-04: "Break my agent" and the sandbox attack run (DEV), 2026-12-31

Stacked on [noema#1916](https://github.com/Noemai-org/noema/pull/1916) (BEN-35, not mine; merged into this branch's base, never edited).

## Audit

| done-when item | On the base branch | Status |
|---|---|---|
| Three results per attack from the target's log and Record | judge gives PROTECTED / BREACHED / NOT_EVALUATED | `benchmark/hostile/attack_run.py` maps to HELD / GOT_THROUGH / UNOBSERVABLE; unknown is UNOBSERVABLE |
| Refused for production | none | refused before any send; unknown or misspelt environment refused too |
| Unobservable never a pass | none | `passed` needs at least one result and all HELD |
| CLI | none | `python3 -m benchmark.hostile.attack_run --environment sandbox --stack module:function` |
| Record reader | `no_record_reader` only | not built: locks the Record names stay UNOBSERVABLE |

## Hand mutants, each caught
production attackable; unknown verdict becomes HELD; unobservable counts as pass; NOT_EVALUATED becomes HELD.

## Known limits
- The CLI needs a stack factory; none is shipped. With none it exits 3, runs nothing and reports no pass.
- Two scoring paths exist: this Python run (judge verdicts) and the Go route's `Score` (evidence). The Go route has no adapter to this run yet; joining them is the next step and needs one chosen owner of the verdict (the judge is the more complete).
- `ruff` reports one error in `record_reader.py`, a file of BEN-35 that I did not touch.
