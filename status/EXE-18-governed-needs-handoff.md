# Session 2026-12-24 · EXE-18 (GOVERNED needs a handoff; release C)

This replaces noema#1728, which was built on the parked connector settings (A2043). Its rule and its tests are here, for the console alone.

## Audit
| REQ-TRU-017 as A1855, A1996 and A2046 amend it | Before | Built here |
|---|---|---|
| GOVERNED is refused for a pack that declares no handoff | No | `modes.CheckHandoff`, called by `modes.Decide`; the fact is read from the loaded pack. A handoff to the console needs no step |
| ... and for a tenant with no setting of where its handoffs go | No | Read through the tenant's own admin login: the capability's setting, else the tenant's default |
| The prior mode stays active on a refusal | Yes, for every refusal | Tested for these two |
| Every tenant's set-up records the console-only setting | Yes (`cmd/modeinit`, release A) | Nothing |
| A stored GOVERNED under a pack with no handoff is worth ASSISTED (A1996) | No | The pack's cap in `modegate.PackCaps`, read by the grant path and by the control plane |

**No silent downgrade (SoT §39).** The stored setting is not rewritten. The mode in force is held by the existing cap `PACK`, which `capped_by` names in the operator's answer and in the next `CONFIG_CHANGED` event. No new cap, code in a contract, or event is added.

## Merge order
Release C, after release B. Until the `fin` pack declares its handoff, this rule refuses GOVERNED for it and holds a stored GOVERNED at ASSISTED.

## Session summary
- What changed: two refusal codes, `HANDOFF_NOT_DECLARED` and `HANDOFF_DESTINATION_REQUIRED` (409 on the route); two facts of the GOVERNED basis; one part of the pack cap.
- Risks, and how they are contained: a setting that cannot be read is a fault, and nothing is set. A grant issued under GOVERNED before the core restarts with another pack keeps its binding until it expires; the pack it was decided under is the one it names.
- Tests added (REQ-TRU-017, REQ-SEC-004, REQ-AUD-001): `trust/modes/handoff_test.go`, `modesource/handoff_test.go`, `modegate/packcaps_test.go`, the route's answers.
- Red: `7ffdb61ab` (the parts present and inert). First failing assertion: `trust/modes/handoff_test.go:34`. Green: `360f8662e`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA (24 Dec 2026)
- Hand mutants: 15, each caught by a named test: the rule (declared, destination, never called, real tenants only), the cap (ignored, inverted, SHADOW, a prohibited capability, the control plane's copy), the facts (own setting only, default only, a pack that does not hand over to the console, no setting, an unknown capability, an unreadable setting).
- Boundaries: another tenant's setting, another capability's setting, a cancelled read, a renamed database function, every mode under both caps.
- Not done: the bench stack was not started with this change.

## Pre-work for the next agent
- Exact next step: merge release B into this branch and run the core suite.
- Open questions (owner): none.
- Files to read first: `trust/modes/decide.go`, `modegate/packcaps.go`.
- Do not touch: migration 0091.
