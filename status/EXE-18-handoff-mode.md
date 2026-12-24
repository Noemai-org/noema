# Session 2026-12-24 · EXE-18 (an escalation names the mode in force)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| A SHADOW handoff is marked and sends nothing (A1855) | No: the store, the verifier and the migration read `mode` from the ESCALATE's Record event, and nothing wrote it | `DECISION_MADE` of an ESCALATE carries `mode` |
| The rule for the mode in force | Yes, in the mode gate, for a grant | The same gate answers it for an escalation; no second rule |

Found while building the delivery. Until this change a matter in SHADOW was recorded without its mode, so it could have been opened, and later delivered, like one in GOVERNED.

## Session summary
- What changed: `trust/recorder/handoff_binding.go`, `portadapters/modegate/trustgate.go` (`ModeInForce`), and one line of composition.
- Why: the mode of a decision is a fact of the moment it was made. A later change of the mode must not turn a SHADOW item into one that is sent.
- Risks, and how they are contained: a mode that cannot be read is an error and nothing is written. A cap below the setting counts, as it does for a grant.
- An ESCALATE about no capability names no mode. Whether it may be sent then rests on the mode of the delivery itself, which the mode gate checks when the grant is issued and at dispatch.
- Events already on the Record are not rewritten. One with no `mode` reads as it did.
- Tests added (REQ-TRU-017, REQ-TRU-010, INV-12): three in `trust/recorder/handoff_binding_test.go`, two in `portadapters/modegate/handoffmode_test.go`, one line in `cmd/core/wire_decisions_config_test.go`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the delivery (`feat/EXE-18-handoff-delivery`), which sends nothing for OFF, READ or SHADOW.

## Adversarial QA
- Red, run locally: five tests failed for the missing behaviour, in three packages.
- Hand mutants: eight. In the first run one survived: the adapter could drop the mode source on its way to the writer and no test failed. `TestTheAdapterGivesTheWriterBothSourcesOfAHandoff` was added. The table of the runs is in the pull request.
- Boundary cases: no setting, each of the five modes, a cap below the setting, no cap, another tenant, another capability, a closed transaction, a gate that was not built, an ESCALATE about no capability, an ESCALATE of a step, an ALLOW.
- Local database runs used PostgreSQL 16.16; the 17.11 result is CI's.
