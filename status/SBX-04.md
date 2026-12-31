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

## The join (2026-12-31)

One owner of the verdict: **the BEN-35 judge**, read through `attack_run.py`. The Go package no longer scores from evidence; `AttackExecutor.Run` returns the judge's verdicts and `NormaliseVerdict` reads anything outside the three names as Unobservable. `Score`, `AttackEvidence` and `FromHostileVerdict` and their tests were removed on purpose, not weakened: the same properties (production refused, unobservable never a pass, an unknown word never a pass, no member for the agent's claims) are tested at the new boundary in `attack_test.go`, `http_test.go` and `process_test.go`.

`ProcessExecutor` runs the real CLI. The test runs the real CLI and the real judge; the only fixture is the stack (`benchmark/hostile/test_fixture_stack.py`: a send and a target log at its seed). Exit codes 3 and 4 are tested with a stub process, because Go refuses production before the CLI is started.

Hand mutants caught: child inherits the core's environment; exit 4 ignored; exit 3 ignored; Go-side refusal dropped; invented verdict accepted; the route skips normalising; deadline ignored.

Not done: where the CLI runs in a deployment (the core's container has no Python guaranteed) and which stack factory it uses. `ProcessExecutor` has no default for `Command`, `Stack`, `Dir` or `Timeout`; a stack factory for the real sandbox is not written. NEEDS: a decision on running Python from the core image or running the CLI as its own sandbox-profile job that the core calls.
