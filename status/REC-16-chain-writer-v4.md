# REC-16 chain writer accepts record-event v4 (A1090, A1089): state

State: PR open; see the session section below.

# Session 2026-12-10 13:30 WAT · REC-16

## Session summary
- What changed (PR links): the PR of branch `feat/REC-16-chain-writer-v4`. `record/chain/version.go`: the writer writes "3.0" for a v3 type, "4.0" for a type only record-event.v4 has, or the v4 minor the caller names in `Event.SchemaVersion`. `VerifyRows` (and so the offline bundle verifier) takes the version rules from the signed body's `schema_version`, keeps the column-equals-body check, and refuses any other version, v5 included, as a SCHEMA break.
- Why: A1090 (C2 moves the chain writer to v4, all minors, so REC-16's events are written); A1089 (one signing tag, `schema_version` inside the signed bytes, a test that an event signed as one version does not verify as another; no new migration).
- Risks, and how they are contained: existing v3 bytes are unchanged (an event of a v3 type still carries "3.0"); a v3 or v4 type under the other major's label is refused at write and at verify. The database's check (0019) is untouched and holds no list of versions: the chain verifier does.
- Tests added (REQ-AUD-001, REQ-AUD-006, REQ-AUD-007; INV-10, INV-11): `chain/schema_versions_test.go`, `chain/cross_version_db_test.go`, `bundle/version_test.go`.
- Regression cases added: the same tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the emitters of the sixteen v4 types call `Append` with their `EventType`; a payload-defined minor (4.2) names `SchemaVersion: "4.2"`. When the chain moves to v5, add the v5 rule set to `typesOf` and a cross-version case for v4 against v5.
- Open questions (Architect): none.
- Files to read first: `services/core/record/chain/version.go`, `verify.go` (`VerifyRows`).
- Do not touch: migration 0019, the signing tag.
