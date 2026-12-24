# Session 2026-12-24 · EXE-18 (contract wording: handoff.delivered, target_ref)

## Audit and overlap
| A1859 and A1863 | Before | Built here |
|---|---|---|
| `handoff.delivered` replaces `case.created` | The old name stands in `integration-contract.v1` and `.v2`; nothing sends either event | `integration-contract.v3`; `handoff-delivered.v1`, its payload |
| `target_ref` replaces `case_ref` when a contract's version changes | `noema-resolution.v1` | Not built: see the conflict below. The new event says `target_ref` |
| Owner queue, priority and clock leave the payload | `owner_queue` in `noema-resolution.v1` | Never in the event |
| Compatibility matrix first | None | `contracts/README.md` |
| State names, `INVESTIGATION_*`, `fin.cap.*` and Temporal names stay; stored history is not rewritten | | None is touched |

Overlap: the generated registries and `contracts/INVENTORY.md` only (noema#1685, noema#1700, noema#1704).

## CONFLICT DETECTED: the next version of `noema-resolution`
- Sources: PERD §39.5 (v1.42) writes the message with `target_ref`, `target_label` and `customer_message`. INV-14 and the neutrality guard (A1051, A1189) refuse the word "customer" in a new contract; only a published one may be exempt.
- Affected: REQ-API-007, INV-14. Blast radius: no writer and no partner page exists; `ui/src/verified.ts` parses version 1.
- Alternatives: (a) name the member `message` in version 2 and correct PERD §39.5 (recommended: it is the only text in the object); (b) an exemption for this one name, which needs a new kind in the guard.
- Meanwhile (AGENT-20): version 1 stays, no version 2 is published, and nothing emits the message.
- Decision required: the Architect.

## Not done, and why
- `customer-answer`, `investigation-response`, `conversation-response`, `sse-event` and `explanation-facts` keep `case_ref_masked`. The overlay (IO, FE) and the core must change in one step, the value they carry is a case's while the shipped pack opens cases, and `explanation-facts` is an input of the explanation model. noema#1637 also edits `sse-event.v2`.
- Sending the event: OUT-05 (C1, backlog). How the event's name travels is an open question for it.

## Session summary
- What changed: two contracts, their fixtures and generated types. No behaviour.
- Risks, and how they are contained: a reader of one version refuses the other (tested both ways); the old files are pinned by their bytes.
- Tests added (REQ-API-006): `tools/contracts/test_exe18_handoff_wording.py`.
- Regression cases added: none. Debt entries: none. Conflicts raised: one, below.

## Pre-work for the next agent
- Exact next step: OUT-05 sends the event. Files to read first: the last section of `contracts/README.md`. Do not touch: the v1 and v2 files.
