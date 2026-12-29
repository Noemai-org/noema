# Session 2026-12-29 · BEN-12 (held states: a map of worlds that never loaded)

## Audit (AGENTS §3a)
| done_when item | main already satisfies | missing |
|---|---|---|
| held-states.json records a scenario's held faults only after its world loaded | `benchmark/runner/run.py` records after `env.fixtures.load` (about :578); pinned by `benchmark/runner/test_held_states_file.py::test_a_world_that_was_never_loaded_holds_nothing` | the file alone cannot tell "never loaded" from "loaded, holds nothing" (EL finding 2 on [noema#1735](https://github.com/Noemai-org/noema/pull/1735)) |
| a failed load cannot pass or hide a held state | the load error becomes an ERROR result `FIXTURE_UNAVAILABLE` with no gates (`run.py` `_error_code`; `test_run.py::test_no_fixture_loader_is_an_error`) | nothing; residual risk is interpretive only |

Ruling A2387 (the Architect's, relayed by the Founder; the decision record is the Steward's): keep main's reading and add a separate map with its own test.

## Reader/writer audit (`git grep "held-states\|held_states" -- benchmark tools .github deploy`)
Writer: `runner/run.py` (the file), `runner/env.py` (the field). Readers: `suites/passes.py` (`BY_CASE`: requires and merges the file per pass), tests `suites/test_passes.py`, `suites/test_g2_run_script.py`, `runner/test_held_states_file.py`. Nothing under `.github`, `deploy` or `tools` names it. A new key inside held-states.json would be read as a scenario id by `passes.join`, so a second artifact was chosen.

## Overlap (§3b)
Paths touched: `benchmark/runner/{run,env}.py`, `benchmark/suites/passes.py`. Open PRs touching them were not enumerated beyond this grep (no `.github`/manifest path is involved); stacking not needed, cut from origin/main.

## Built
- `unloaded-worlds.json`: `{scenario id: error code}`, always written, written beside held-states.json. Only `EnvironmentUnavailable` from `fixtures.load` is recorded; the value is the code from `_error_code`, never the message (AGENT-13).
- `passes.join` merges it when a pass has it (optional, NOT in `BY_CASE`, so a pass of an older runner still joins); a scenario the pass did not run is refused; nothing is written when no pass has it.
- No `.github`, manifest or schema path edited. No pinned test changed.

## Tests, red then green
Red commits: `test_unloaded_worlds_file.py` (first failing assertion: `{'BEN-STATE-0002': 'FIXTURE_UNAVAILABLE'} != None`) and three join tests in `test_passes.py` (PassError not raised / missing file). red not observed in CI: queue. Green: test_passes, test_g2_run_script, test_unloaded_worlds_file, test_held_states_file: 60 tests OK; mypy --strict clean on the new test and passes.py.

## Hand mutants (each caught)
1. record into held-states before the load: caught by 2 new tests and 3 old held-states tests (including the pinned one).
2. list a loaded scenario as unloaded: caught by the "loads and holds nothing / holds a state" tests.
3. write the exception text: caught by the code-only and no-text tests.

## Boundary / try-to-break
- A governed `prepare` failure (before the load) is not in the map: that error is a `GovernedError` result, the world was never prepared either. Left as is; say if it should be listed.
- Non-fixture `EnvironmentUnavailable` components cannot occur in `fixtures.load`; a different exception from `load` propagates unrecorded (unchanged behaviour).
- The map is keyed by scenario id; variant runs reuse the id, so a repeated failure overwrites with the same code.

## Not done
No manifest, workflow or scorer change; the scorer and evidence probes still do not read either file.
