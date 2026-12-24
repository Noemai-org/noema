# Session 2026-12-24 · EXE-18 (release A: the core reads the pack's minor and content)

Pull request noema#1743, on `release/EXE-18-handoff-core`. It lets release B (noema#1740) change the `fin` pack and touch no core file (A2040). SYNTHETIC data only.

## What was wrong
`services/core/cmd/core/compose_packroute.go` compared the pack's `schema_version` with the string `3.0`. A pack that declares a handoff is of minor 3.1, so it was routed without a `trustpack.Pack` and Trust refused every decision of its tenant. Fourteen tests of `cmd/core` showed it once the pack changed.

## Every place that reads a pack's schema version
| Place | State |
|---|---|
| `cmd/core/compose_packroute.go` | Fixed: any `3.` pack goes to the one check below. An unknown minor stops the start |
| `platform/packdoc/minor.go`, called by `strictV3` in `packdoc.go` | New: reads 3.0 and 3.1, refuses any other. Before, `packdoc` accepted 3.9 when its members were known |
| `trustpack` load, `execution/registry`, `evidence/epochport/forpack.go`, `compose_trustinputs.go` | Safe: they read through `packdoc` |
| `trustpack/accessors.go` (`DescriptorsV3`) | Safe: takes any `3.`, and only for a pack already loaded through `packdoc` |
| `platform/packdoc/handoff.go` | Safe: compares with 3.0 to refuse a handoff in it |
| `understanding/packview.go` | Not a fixed string: it reads only whether the major is 2 or more |
| `cmd/policypublish/pack.go`, `outcome/predicate/pack.go`, `trust/intakeadapters`, `portadapters/trust/intents.go`, `platform/packload`, `trust/packset` | Do not read the pack's schema version, so they do not refuse an unknown minor themselves. The running core refuses it at start through the router; the publisher is a separate command and would not |
| `services/model` (`packconfig.py`, `lexicon.py`, `catalogue.py`) | Do not read it either. Their own members are checked at load. Not changed here |

## Tests
- Red `81e73e3ef` (router) and `3b85ba5e7` (every read of `packdoc`), each pushed alone. Not observed in CI within 20 minutes: queue (comment on the pull request).
- `threepacks_test.go`: one program over the first pack, a pack of another industry with no case, and hostile packs that label each governed write a handoff in four ways. The hostile packs never load.
- `platform/packdoc/handoff_test.go`: the test that said the shipped pack has no handoff now removes it first, and a new test compares what the core reads with what the file declares.
- Checked with today's pack and with the pack of noema#1740.

## Hand mutants, each caught
The router knows 3.0 alone; version 1 not decoded; the minor not checked; 3.1 forgotten; a governed write allowed as a step; the console lost from the read handoff.

## Red on release A before this change, not caused here
`TestEXE10TheRunningCoreStopsAndResumesDispatchWithTheTenantsSwitchAndNoRestart` (a database role is created twice), `TestRCV04AG2PartialFailureEndsEscalatedWithNoFurtherWrite` and `TestSTM04A5xxOnTheCreateIsUnknownAndIsNeverCreatedAgain` (`BINDING_MISMATCH`: the fixture gives the grant no mode binding; the parked `feat/EXE-18-fintech-handoff` line has that fix in `rcv04_g2_partial_test.go`).

## Pre-work for the next agent
- Exact next step: merge this into release A before release B.
- Do not touch: `TestThePacksInUseKeepTheEpochTheyHaveToday`; `fix/EXE-18-statuses-of-their-own-system` owns it.
