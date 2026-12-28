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
- Red `81e73e3ef` (router): CI read it in `tests (2)`; both new tests fail there, with the messages seen locally.
- Red `3b85ba5e7` (every read of `packdoc`): pushed alone, not observed in CI within 20 minutes: queue (comment on the pull request).
- `threepacks_test.go`: one program over the first pack, a pack of another industry with no case, and hostile packs that label each governed write a handoff in four ways. The hostile packs never load.
- `platform/packdoc/handoff_test.go`: the test that said the shipped pack has no handoff now removes it first, and a new test compares what the core reads with what the file declares.
- Checked with today's pack and with the pack of noema#1740.

## Hand mutants, each caught
The router knows 3.0 alone; version 1 not decoded; the minor not checked; 3.1 forgotten; a governed write allowed as a step; the console lost from the read handoff.

## Other fixed versions in the core and the model service
A search of the non-test code (24 Dec 2026) found no other place that compares a pack's format, a pack's version or a policy's version with a fixed value.
- Pack and policy versions are compared only with each other: the version of the loaded pack, or the one a decision or grant names (`compose_plansource.go`, `understanding/gate.go`, `trust/modes/evidence.go`, `trust/recorder/inputkey.go`, the model service's `gate.py`).
- `cmd/grantdrill/drill.go` writes the policy version 3.1 into the drill's own SYNTHETIC decision. It compares nothing.
- Every other fixed version is that of another contract (grants, Record events, connectors, candidates, limits files).

## Red on release A before this change, not caused here
`TestEXE10TheRunningCoreStopsAndResumesDispatchWithTheTenantsSwitchAndNoRestart`, `TestRCV04AG2PartialFailureEndsEscalatedWithNoFurtherWrite` and `TestSTM04A5xxOnTheCreateIsUnknownAndIsNeverCreatedAgain` fail in CI at `81e73e3ef` too. They are fixed on `feat/EXE-18-console-handoff` (`d46b10e90`, `5dd9f5803`) and are not touched here.

## Pre-work for the next agent
- Exact next step: merge this into release A before release B.
- Then: `TestTheCaseSeamOfTheProcessCarriesTheWords` (noema#1742, not in this branch) refuses any handoff in the shipped pack, so noema#1740 turns it red. The exact fix is a comment on noema#1742; its owner applies it.
- Do not touch: `TestThePacksInUseKeepTheEpochTheyHaveToday`; `fix/EXE-18-statuses-of-their-own-system` owns it.
