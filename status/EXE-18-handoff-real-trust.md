# Session 2026-12-24 · EXE-18 (Trust itself grants the declared handoff)

## Audit and overlap
| Item | On the base (noema#1722) | Built here |
|---|---|---|
| Under a freeze the declared handoff, and only it, is allowed (A1865) | The rule existed in `trust/intake`; every composed test used a stand-in for Trust | `cmd/core/wire_handoff_trust_test.go` runs the delivery with Trust built by the production wiring |
| A handoff needs no fact of its target | The grant of any step needed a known, unfrozen version of its target | `orchestrator/portadapters/trust/handoffstepfacts.go`, `cmd/core/compose_handoff_stepfacts.go` |
| A handoff is not stopped by a clock | T12 read the clocks before it asked whether the step is a handoff | `trust/intake/steps_t10_t12.go` |

Overlap: noema#1625 (grant signing) changes how the test must sign. No open pull request touches the new files.

## Session summary
- What changed: a verified handoff of the served pack passes the two checks above. Every other step is checked as before.
- Why: a handoff is needed most when the evidence is missing or contradicts itself, and those checks refused it for that reason.
- Risks, and how they are contained: one more write passes in more states of the target. It does not touch the target, and it still needs a recorded ESCALATE, ownership, a policy permit, the budget, the mode, its own grant and a qualified connector.
- Tests added (REQ-TRU-009, REQ-TRU-010, REQ-RES-002, REQ-EXE-010; INV-03, INV-17, INV-19, INV-20, INV-25): see the pull request's file list.
- Regression cases added: `TestAHandoffNeedsNoClockItCannotRead`, for the defect of noema#1715.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the packs declare their handoff and permit it by a policy rule.
- Open questions (owner: Architect): when Trust cannot read who owns the target, because the whole target system is down, the handoff ends FAILED with an operations alert and stays in the console. Should it be sent?
- Files to read first: `cmd/core/wire_handoff_trust_test.go`.
- Do not touch: `reconcile.FreezeGate`'s ledger of callers without a reason in it.

## Adversarial QA
- Red seen in CI on `3b15040c9`, job `tests (1)`: https://github.com/Noemai-org/noema/actions/runs/51560950052/job/159355991785.
- Hand mutants: 15 (two did not compile at first and were rewritten). 14 were killed. One survived because the check it removed was redundant (the next read refuses a cancelled context itself), so the check is gone.
- The full core suite passed on this branch (`go test ./...`, PostgreSQL 16.16 locally; the 17.11 result is CI's).
- Fault cases, over three kinds of connector: a source that did not answer, an incomplete read, sources that contradict each other.
- Try to break: every other capability of the pack under a freeze (all refused), a principal who does not own the target (FAILED), the kill switch (held; clearing it sends nothing).
- Stand-ins that remain: who owns the target, and the candidate list. Everything is tested against a simulator.

## Session 2026-12-24, second entry: the tests were too slow for CI
The first green head `def23a558` failed `tests (1)`: `cmd/core` passed Go's ten-minute limit for one package (https://github.com/Noemai-org/noema/actions/runs/51564127536/job/159366874086). No assertion failed. These tests build a whole composed core for each case and each kind of connector, one after the other.

Changed, in tests only: the worlds run at the same time, their databases are copied from one migrated template, and each real-Trust case runs once with the kinds given to the cases in turn (each kind still meets the real Trust; Trust never sees the kind, and the delivery tests still run every case on every kind). No case and no assertion was dropped. On this container with the race detector the six tests took 63 seconds; before, they took more than 118.

`cmd/core` needs 200 to 360 seconds of the 600 in CI without these tests. Whoever adds composed tests next should watch that figure (IL, EL).
