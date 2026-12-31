# Session 2026-12-24 · EXE-18 (release B: the `fin` pack hands over in the console)

Pull request noema#1740, on `release/EXE-18-handoff-core`. It replaces noema#1727, whose channel part is parked (A2043). SYNTHETIC data only. Rulings A2043 to A2050 are Interim, relayed, and count when docs#433 merges.

## Audit
| Asked | State | Evidence |
|---|---|---|
| `handoff`: no step, CONSOLE only, no status | Done | `packs/fintech_v1.json` (last member); `packs/tests/test_exe18_fin_handoff.py` |
| Nothing else of the pack changes | Done, with one addition: `schema_version` goes from 3.0 to 3.1 | A `handoff` in a 3.0 pack is refused by packcheck and the core. `test_nothing_else_of_the_pack_changed` |
| The label and the policy version stay (A2047) | Done | `fin@1.0.0`, `fin.pol@3.1` |
| The DEBT-77 pins move once | Done | `tools/packcheck/test_pack_pin.py`: the two pins, with the ruling and the reason. The manifest's hash of the pack is the one its own note asks for (`sha256sum`); no generator exists |
| Counts of capabilities, tools and writes stay | Done, no such test edited | `packs/tests` and `synthetic/toolfacade` pass as they were |
| Three-pack suite | Done for loading and routing | `packs/tests/test_exe18_three_packs.py` here; `services/core/cmd/core/threepacks_test.go` in noema#1743 |

## Recorded model requests
- Every request of the five G1 and ten GW1 cases is still served: the two replay test files, 15 passed. Nothing was re-recorded.
- The rendered requests were captured before and after the change: 135 requests, 88 different bodies, and `diff -r` finds no difference.
- `services/model` in full: 4347 passed. CI does **not** run the model tests for a change under `packs/` alone (`model.yml` filters by path), so these are local results.
- The recordings' manifests keep the pack hash of the day they were made. It is a note of that run; no reader compares it with today's pack (`benchmark/compile_acceptance/test_fixture_pin.py`).

## Generated benchmark material
Nothing is stale: `benchmark` ran 2809 tests and every pinned suite digest held. Two classes could not start, because `initdb` refuses to run as root here (`test_live`, `test_native_live`); they need CI. No held-out or oracle pin moves.

## What this needs from release A
1. **noema#1743.** The core's pack router knew the string `3.0` alone. With this pack 14 tests of `cmd/core` fail and every decision of the tenant would be refused.
2. **The fix of `fix/EXE-18-statuses-of-their-own-system` (A2035).** Until it merges, `TestThePacksInUseKeepTheEpochTheyHaveToday` is red with this pack, and rightly so: a closed case no longer opens a new epoch. The test is not edited.

## Red and green
Red `ca99660c5`: CI read it in `core-frozen-diff` (`KeyError: 'handoff'`). Green `ff9893e8f`.

## Hand mutants of the pack
Each was caught by `test_exe18_fin_handoff.py`, and by the pin: CONNECTOR declared; an evidence step; the case as a step; a second capability; a status; policy 3.2; label 1.0.1; minor 3.0; no handoff; the case binding dropped; a rule turned to PERMIT.

## Boundary cases and try-to-break
- A refund, a hold and every other governed write, each labelled as a handoff in four ways: refused by packcheck here and by the core at load in noema#1743.
- Replay, concurrency, crash and clock cases do not apply: this change is data and adds no path that runs.

## Not done
- GW1 on the stack is HO's.
- The suite does not drive a decision, a send or a verdict for the three packs. Those are the console pull requests' own tests.

## Pre-work for the next agent
- Exact next step: merge the two release A parts above, then read this pull request's CI again.
- Do not touch: the recordings, and the two DEBT-77 pins.
