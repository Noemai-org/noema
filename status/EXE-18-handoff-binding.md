# Session 2026-12-24 · EXE-18 (what an escalation says of its handoff)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| A handoff is bound to the channel setting it was decided under (A1867) | No | `DECISION_MADE` of an ESCALATE carries `handoff_setting {capability_id, config_version}` |
| An ESCALATE reached on a step of a handoff is not a second handoff | No: it was recorded with no link | It carries `disposition_decision_id`; migration 0090 already refuses to open it |
| A tenant with no setting | No | Recorded and shown, bound to nothing |

Overlap: noema#1622 edits `trust/recorder/recorder.go`, `portadapters/trust/recorder.go` and `cmd/core/wire_decisions.go` in other lines (the mode gate). New behaviour is in new files.

## Session summary
- What changed: the recorder writes the binding, the intake says which capability and which step, the composition always sets the binder.
- Why: a later change of a channel must not move a handoff that is already decided.
- Risks, and how they are contained: a setting that cannot be read is an error and nothing is written, so the Record never says "none chosen" when it does not know.
- Tests added (REQ-TRU-010, REQ-AUD-001, INV-12, INV-25, EC-E16): `trust/recorder/handoff_binding_test.go`, `trust/intake/handoff_facts_test.go`, `portadapters/trust/recorder_handoff_test.go`, `portadapters/handoffbind/binder_test.go`, one in `cmd/core/wire_decisions_config_test.go`.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, each caught: a step's escalation bound as a handoff; any outcome asks for a setting; an unreadable setting read as none, in the recorder and in the binder; version 0 accepted; the followed disposition not checked; the shape not checked; a step outside the plan marked; the intent's capability used on a step; the early path drops the mark; the binder drops the capability; the composition drops the binder.
- Boundary and fault cases: no setting, no source, a failed read, another intent's disposition, a decision that is no escalation, a missing decision, a malformed reference, another tenant's setting.
- What this does not prove: the comparison at dispatch and the mode of the decision are later pull requests.
- Local database runs used PostgreSQL 16.16 with the repository's vendored pgsodium; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: Outcome's verdict on an opening, and ESCALATED only with a verified handoff.
- Files to read first: `services/core/trust/recorder/handoff_binding.go`. Do not touch: the stored history.
