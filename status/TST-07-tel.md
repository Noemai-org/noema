# TST-07 · the `tel` pack (B)

State: In progress. Stacked on noema#1182 (`feat/CON-11-action-connector-contracts`). The CI side is IL's (noema#1187, `status/TST-07.md`).

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `packs/conformance/conformance_telecom.json`, `packs/schemas/tel/`, `packs/telecom/`, `packs/tests/`, `tools/packcheck/` (the one SoT 15.4 exception), this file. Nothing under `services/` or `contracts/`.
- Tests first: this commit.
- Faults (case data, annex names): `duplicate_command`, `commit_then_drop`, `refuse_before_commit`, `status_lag`, `target_db_unavailable`, `outside_writer`.
- Record events asserted: none; nothing runs against the core here.

## Session 2026-12-05 · B

- Built: `tel.cap.recredit_bundle` and its input schema, the one `packcheck` exception, nine DUP, UNKNOWN and CONC cases.
- Not done: the cases have no runner and have not run (`mock_record`, ENV-25, is not built); no `governed_write` or `adapter_binding` (`pack.v1` refuses them); the run does not yet join noema#1187's job.
- [OPEN] Who points `pack.v1` (or `pack.v2`, noema#1174) at `capability-descriptor.v3`? Same blocker as noema#1170.
- [OPEN] SoT 15.4 says the capability runs against "Noema's synthetic reference target"; ENV-25 says `tel` conformance runs against `mock_record`. The cases name `mock_record`.

## A931 (6 Dec 2026)
- Ruling: the re-credit is a conformance capability, CI profile only (SoT 15.4); its limits stay synthetic placeholders; `mock_record` is the "synthetic reference target"; no Founder decision. This commit asks the data to say so and tests it (SOT-C-53).

## Merge of #1182 at dfe54486 (7 Dec 2026)
- A886: `subject_ref` is now required on `apply` and `find_effect`; the cases carry the bundle each key was applied to, and a test holds it.
- A939 to A977 read: none names `tel` or this task. A943 keys Execution's slot rule on a declared `governed_write`, which this capability still cannot declare (`pack.v1` takes descriptor v2).
