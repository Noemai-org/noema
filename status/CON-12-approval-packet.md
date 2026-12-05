# Session 2026-12-05 06:50 WAT · CON-12

## Session summary
- What changed (PR noema#1179, stacked on noema#1163): slice 1 of CON-12, the contract `approval-packet.v1` (additive; edits no existing contract), its fixtures (3 valid, 16 invalid), the inventory row, the README section and the regenerated Go and Pydantic models. In the green the money member was renamed `amount` to `value` in the fixtures and the schema (the validator reads a member named `amount*` as a money field, M4); the red commit was fixtures only and failed on "no schema of that name".
- Why: REQ-TRU-015; the approver must be shown a packet whose hash is inside the binding hash.
- Risks, and how they are contained: PROVISIONAL member list (plan revision 3 section 4.7 is not in the repository; read from REQ-TRU-015's text); `slot_status` and `connector_tier` tighten when CON-10 and CON-11 merge. The packet carries no binding hash on purpose (the hash would depend on itself).
- Tests added (REQ-TRU-015, AGENT-13): the 19 fixtures; 16 of 16 hand mutants of the schema killed.
- Regression cases added: the 16 invalid fixtures, each naming its keyword.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: assembly in Trust (from the Record and the evidence only; masked) with the packet hash taken over its JCS, then `0053_approval_packet.sql` (forward-only, `tenant_id`, the packet stored beside the confirmation request, single row per request, immutability trigger), then TRU-17 puts the packet hash inside the binding hash. Needs CON-10 (enums.v2, pack.v2) and TRU-15 merged or stacked.
- Open questions (Founders, Architect): the member list; whether `derivation` parts need a role (fee, tax, principal); the approval time bound lives in the pack.
- Files to read first: `contracts/README.md` (the section), `schemas/approval-packet.v1.json`, REQ-TRU-015.
- Do not touch: `common.v1.json` (hash-pinned) and `confirmation-request.v1.json`.

# Session 2026-12-05 21:58 WAT · CON-12 (restack, A889)

## Session summary
- What changed (PR noema#1179): merged noema#1163's branch (no rebase). `approval-packet.v1` now references `enums.v2` `ActorKind` and `common.v2` `DelegationId`, because #1163 no longer edits the v1 files. The schema is unmerged, so it is edited in place. Models regenerated.
- Risks: none for merged contracts. Tests: `tools/contracts` (434) and `go test ./internal/contracts` pass.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: #1200, #1201 and #1225 merge this branch in turn.
- Do not touch: `enums.v1`, `common.v1`.
