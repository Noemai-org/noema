# Session 2026-12-24 · EXE-18 (a delivery is bound to its setting, its connector and its key)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| The tenant's setting picks the connector (A1900) | No; a plan step takes the pack's `connector_ref` | The connector of the setting version the handoff was bound to (A1867) |
| One handoff per investigation and reason where the destination has no status (A1883) | No | The key's last field is the investigation, else the pack's epoch as today |
| Trust and the Recorder know which capability delivers | No | The packs' `DELIVER_HANDOFF` steps, read from the served packs |
| The send names the connector whose qualification was read (A1890) | No | `DispatchRequest.ConnectorRef`, set at E9 |

Overlap: noema#1622 and noema#1628 edit the same composition files; they are already joined under this branch (noema#1712).

## Session summary
- What changed: `cmd/core/compose_plansource_handoff.go`, `cmd/core/compose_handoff_steps.go`, migration `0094_handoff_step.sql`, one field at E9, `EscalationSet.With`, `Handoff.Deliveries`.
- Why: Execution forms the plan step again before it sends. It must not trust anything but the Record for where a handoff goes.
- Risks, and how they are contained: `handoff_step_t` is a definer function. It returns five columns, for the login's own tenant, for an ALLOW written by Trust that names a recorded ESCALATE of the same correlation. The Execution login still cannot read the investigations.
- Design choice: a setting that changed since the handoff was decided stops the send. It never sends the handoff somewhere else (A1867). A new decision is needed.
- Tests added (REQ-EXE-001, REQ-EXE-010, REQ-TRU-010, REQ-SEC-004; INV-03, INV-12, INV-14): `compose_plansource_handoff_test.go` (one test on a real PostgreSQL), `compose_handoff_steps_test.go`, `TestTheSendNamesTheConnectorWhoseRecordWasRead`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Red: eight tests failed for the missing behaviour.
- 28 hand mutants. 26 killed. Two are a filter and a row policy that guard the same tenant boundary: each alone changes nothing, and removing both is caught.
- Boundary and fault cases: a setting changed later, a handoff made in SHADOW, a console-only handoff, no investigation, two investigations, another tenant's investigation with the same correlation, another correlation's step, no deadline, no login.
- Try to break: an ALLOW written by another identity; a refund labelled as the delivery; a governed write labelled as one. All refused.
- Local database runs used PostgreSQL 16.16; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: the delivery itself: Trust's decision, the grant, the send and the read-back (`feat/EXE-18-handoff-delivery`).
- Migration 0094 needs one independent read (A685).
- No shipped pack declares a handoff yet, so nothing changes at run time in this pull request.
- Files to read first: `compose_plansource_handoff.go`. Do not touch: the key fields of any other write.
