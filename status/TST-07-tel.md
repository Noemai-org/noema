# TST-07 · the `tel` pack (B)

State: In progress. Stacked on noema#1182 (`feat/CON-11-action-connector-contracts`). The CI side is IL's (noema#1187, `status/TST-07.md`).

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `packs/conformance/conformance_telecom.json`, `packs/schemas/tel/`, `packs/telecom/`, `packs/tests/`, `tools/packcheck/` (the one SoT 15.4 exception), this file. Nothing under `services/` or `contracts/`.
- Tests first: this commit.
- Faults (case data, annex names): `duplicate_command`, `commit_then_drop`, `refuse_before_commit`, `status_lag`, `target_db_unavailable`, `outside_writer`.
- Record events asserted: none; nothing runs against the core here.
