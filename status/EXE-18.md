# Session 2026-12-24 · EXE-18 (the console-only handoff in the core)

## Audit
| Item (order of 24 Dec; A2043 to A2049) | On the release branch before | Built here |
|---|---|---|
| Two proofs that a handoff arrived: opened in the console, or its own step verified | A delivery through a connector, or an opening | `STEP_VERIFIED` whatever the setting, `OPENED` for a console one: migration 0092, `outcome/handoff/handoff.go`. SHADOW never |
| The console's list | No | Migration 0094, `orchestrator/handoff/list/list.go` (from noema#1723, without its delivery parts) |
| How many wait, and the age of each | No | `list.Waiting` and `Row`'s one definition `handoff_item.waiting`; `list.Age`, never negative |
| An unclear target or an outage says "not confirmed" and names nothing (A2044) | No | `trust/intake/handoff_matter.go`, `trust/recorder/handoff_binding.go`; the list hides it a second time |
| An hourly limit never blocks nor counts a handoff (A2037) | No | `ratedCapabilities` in `trust/intake/steps_t10_t12.go`, `portadapters/trust/rates.go` |
| An operator opens a handoff (A1891, A2021) | The store only | `POST /v1/ops/tenants/{tenant}/handoffs/{handoff_ref}/open`: `cmd/ops/handoffs.go`, `cmd/ops/opslistener/handoffs.go`, `operator.VerifyOpen` |
| The decision names its `mode` (A2026) | Yes, `mode` | Nothing: unchanged |

Overlap: `trust/intake/steps_t10_t12.go` is also changed by noema#1671, in the same function (three lines); the later to merge resolves it. Moved from noema#1723: the list and the matter of a handoff. From noema#1726: `forAction`.

## Session summary
- What changed: noema#1738, on `release/EXE-18-handoff-core`.
- Red and green:

| Part | Red | Green |
|---|---|---|
| Two proofs | `19c26965a` | `d46b10e90` |
| The list, the count, the age | `769db6f78` | `05750b758` |
| Not confirmed | `68f4acf6e` | `f541dade7` |
| The hourly limit | `540919013` | `1fbb6e7cc` |
| The open route | `c58842730` | `ac08cb646` |

- Risks, and how they are contained: an opening nobody made would move an investigation. The route needs the client certificate and a token for that one handoff, used once in the opening's own transaction, and the database holds the row to its Record event.
- One behaviour differs from `main` (A1869): a case whose create was not achieved leaves its investigation `ESCALATING` until an operator opens the handoff. `main` said `ESCALATED` with nothing verified. `cmd/core/stm04_create_5xx_test.go` states the new rule. A case that was created and verified still ends `ESCALATED` with nobody opening it.
- Regression cases: three tests of `cmd/core` (RCV-04 A.G2, STM-04, EXE-10) failed on the release branch at `03665efbd` before this change: the mode gate of noema#1628 refuses a grant with no mode binding, and the EXE-10 rig made the `admin` login twice. `d46b10e90` and `5dd9f5803` correct the rigs. No assertion was dropped; the one expected value that changed is STM-04's, for the A1869 reason above.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, 42: 39 caught, one was in a guard that did nothing and is removed, two are equal to the code: the tenant condition in the list and in the count, because row security holds the same rule; both are kept as a second door. Three gaps the first run showed now have a test: a decision with no target called it confirmed, the limit's filter could change the policy's own list, and the route relied on the TLS layer for a long-lived certificate. A second flag that repeated the ownership answer was removed as well.
- Wrong tenant: a token of another tenant, a reference of another tenant (the same 404 as a missing one), another tenant's login on the list and the count.
- Wrong role: no permission, `mode.change` or `approve` instead, a look-alike with a space, an approver's token, a mode token on this route and the reverse.
- Replay: a used token is refused; a new token reads the first opening.
- Two operators at once: one `HANDOFF_OPENED`, the same facts for both.
- A crash at each step: the Record refuses the event (no opening, and the token is still good); a stop after the opening, after the verdict and after the move (`TestA1891AStopBetweenTheStepsOfAnArrivalDoublesNothing`).
- A clock that jumps: ahead or back, the token is refused; an age is never below zero; the verdict is written once.
- The kill switch: an opening goes on.
- Try to break: a target of four characters or fewer would be shown whole by a mask of four, so it is not shown at all; an ESCALATE at a new place with no row in the table fails `TestEveryPlaceThatEscalatesHasARow`.

## Not done
- The hourly limit still refuses a write that is over it before the policy is asked, so a matter the policy would have escalated is rejected as `RATE_LIMITED`. The write is not a handoff yet, and the order (limit first) is REQ-TRU-012's.
- No issuer in the repository makes an operator token, for a mode or for an opening. The benchmark runner needs one with `handoff.open`.
- The G1 and GW1 replays were not run here. CI had not finished on any commit when this was written.
- `create_escalation_case` as the one declared step (`handoffDeliverers`) stays until the generic dispatch of EXE-16.

## Pre-work for the next agent
- Exact next step: the operator token issuer of the benchmark, then the runner opens a handoff through the route.
- Open questions (HO): should a write over its hourly limit be handed off when the policy would escalate it?
- Files to read first: `services/core/orchestrator/handoff/README.md`, `services/core/cmd/ops/opslistener/README.md`.
- Do not touch: `record-event.v3.json`.
