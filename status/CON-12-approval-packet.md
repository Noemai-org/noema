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

# Session 2026-12-05 09:20 WAT · CON-12 (slice 2)

## Session summary
- What changed (PR noema#1200, split out of noema#1179): `trust/approvalpacket` (`Build`, `Hash`), README. The red (`20c5e952`) was the test file alone and failed to build (no non-test Go file); the green adds the package, plus two cases (fractional expiry, too many risk signals) found by the hand mutants.
- Why: REQ-TRU-015; Trust must assemble the packet from verified values only, masked, and hash its JCS before TRU-17 puts the hash inside the binding hash.
- Risks, and how they are contained: the derivation arithmetic is not checked (the contract does not define sum or difference and my slice 1 fixture is a difference); Build checks currency, integers and bounds only, and says so in its doc comment and README. The bounds mirror the contract by patterns in the package because the generated model checks no patterns; a contract change must change them (the next slice adds a test that reads the schema).
- Tests added (REQ-TRU-015, AGENT-13, INV-01, REQ-SEC-003): 10 tests, the tenth runs every vector of the shared `digit_run_vectors.json` (A259) through `Build` and expects the guard's verdict; 15 of 15 hand mutants of `approvalpacket.go` killed.
- Regression cases added: the masking, digit-run, derivation and malformed-member tables.
- Debt entries: none. Conflicts raised: none (the stale 30 Dec dates in the noema copy of AGENTS.md are reported in the PR; the docs original wins).

## Pre-work for the next agent
- Exact next step: `0053_approval_packet.sql` (forward-only, `tenant_id`, the packet and its hash stored beside `confirmation_request`, one row per request, immutability trigger, hash recomputed by the database as in 0032); the reader that builds `Input` from the Record and the evidence; a test that reads the schema's patterns against the package's.
- Open questions (Founders): sum or difference of the derivation; whether parts need a role.
- Files to read first: `trust/approvalpacket/README.md`, `migrations/0032_confirmation_request_answer.sql`.
- Do not touch: `common.v1.json`.

# Session 2026-12-05 09:40 WAT · CON-12 (slice 3)

## Session summary
- What changed (PR noema#1201, split out of noema#1179): `0053_approval_packet.sql` (the `approval_packet` table), `platform/db/approval_packet_test.go`, a paragraph in `migrations/README.md`. Red `004c5b1b` is the test file alone and failed: the relation does not exist (seen locally; the CI run is read at the green push).
- Why: REQ-TRU-015; the packet the approver is shown must be stored beside its request, hashed, and agree with the request's bound values (INV-25).
- Risks, and how they are contained: forward-only, additive, no role created, no existing table touched. Three layers refuse a cross-tenant write (the tenant guard of 0028, the row-security write policy, and the request lookup under row security); each is redundant against the other two (the mutant that removes one survives, a double mutant survives; the third layer holds), as in 0032. The explicit "request exists" and "is an object" refusals are likewise redundant with the comparison that follows and kept for a clear error.
- Tests added (REQ-TRU-015, REQ-AUD-001, REQ-SEC-004, INV-11, INV-25): 6 tests; 16 of 20 hand mutants of the SQL killed (the 4 survivors are the redundant layers above: the explicit request and object refusals, the write policy, the tenant guard; the double mutant of the last two also survives).
- Regression cases added: the hash, ten disagreement cases and the non-object cases.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the reader that builds `approvalpacket.Input` from the Record and the evidence and writes the row; TRU-17 puts the packet hash inside the binding hash and carries it in `confirmation_request`.
- Open questions (Founders): derivation arithmetic; whether the packet is required for every CONFIRM.
- Files to read first: `migrations/0053_approval_packet.sql`, `trust/approvalpacket/README.md`.
- Do not touch: `0032_confirmation_request_answer.sql` (merged migrations are never edited).

# Session 2026-12-05 21:00 WAT · CON-12 slice 3 (SR finding: expires_at skipped by a NULL comparison)

## Session summary
- What changed (PR noema#1201): red `f165cae7` (`TestAPacketWithoutAValidDeadlineIsRefused`: a number, then a missing member, null, empty, malformed and zone-less string were not refused as integrity violations); the green makes the 0053 trigger require `expires_at` to be a JSON string of the contract's Timestamp form before the later-deadline comparison.
- Why: a comparison with a missing member is NULL, so a packet without a deadline passed the check that no packet shows a later deadline than its request (INV-25).
- Risks, and how they are contained: 0053 is unmerged, so it is edited in place; the request's own `expires_at` was already NOT NULL (0032).
- Tests added: REQ-TRU-015, INV-25. Debt: none. Conflicts raised: none.

# Session 2026-12-05 22:25 WAT · CON-12 slice 4 round 1 (A900)

## Session summary
- What changed (PR noema#1225): `contracts/schemas/approval-packet-view.v1.json`, its fixtures (2 valid, 14 invalid), the inventory row and the README section, and the generated Go and Pydantic models. Round 2 (the read handler) follows.
- Why: A900 (the approver's read route needs a contract). The view is a projection of `approval-packet.v1` with a pack label for every code.
- Risks, and how they are contained: additive, edits no existing contract. The member list is C1's reading of A900 and is marked PROVISIONAL.
- Tests added (REQ-TRU-015, REQ-UI-001, AGENT-13): the fixtures; seven hand mutants of the schema are all killed by them. One fixture edit after the red: the synthetic currency token is the one the money contract allows (the red used a token the schema refuses); no expectation is weakened.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: round 2, the read handler for one packet by confirmation request ID (session identity, approver role, tenant from the session only, the labels from the pack, the hash recomputed from the stored text before anything is shown).
- Open questions (Architect): what "packet ID" is (read here as the confirmation request ID), and where the pack declares labels for slot status, connector tier, risk signals and actor kind.
- Files to read first: `contracts/schemas/approval-packet-view.v1.json`, `services/core/record/reconstruct/handler.go` (the pattern of a session-gated read).
- Do not touch: the packet contract and the 0053 table.


# Session 2026-12-05 21:58 WAT · CON-12 (restack, A889)

## Session summary
- What changed (PR noema#1179): merged noema#1163's branch (no rebase). `approval-packet.v1` now references `enums.v2` `ActorKind` and `common.v2` `DelegationId`, because #1163 no longer edits the v1 files. The schema is unmerged, so it is edited in place. Models regenerated.
- Risks: none for merged contracts. Tests: `tools/contracts` (434) and `go test ./internal/contracts` pass.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: #1200, #1201 and #1225 merge this branch in turn.
- Do not touch: `enums.v1`, `common.v1`.

- Restack on noema#1163 (this PR, #1200): `trust/approvalpacket` now names `contracts.EnumsV2ActorKind` and `contracts.CommonV2DelegationId` (the generated types of `enums.v2` and `common.v2`); no assertion and no behaviour changed.

- Restack on noema#1163 (A889; PR #1225): `approval-packet-view.v1` references `enums.v2` `ActorKind` and `common.v2` `DelegationId` (unmerged schema, edited in place); models regenerated. No assertion changed.

# Session 2026-12-05 22:00 WAT · CON-12 slice 4 round 2 (the read route, A900)

## Session summary
- What changed (PR noema#1225): `GET /v1/confirmations/{confirmation_request_id}/packet` (`cmd/core/approval_packet_route.go`) serves the approver the view of the stored packet: the approver role only; another tenant's, a missing and a malformed id are one not-found; the stored hash must be the SHA-256 of the stored text and the text must decode as `approval-packet.v1`; every code carries a label from the pack (a code with no label, an empty one or an unmasked one refuses the answer, 500 INTERNAL_SAFETY_BLOCK); the text members are masked; `Cache-Control: no-store`.
- Why: A900 (FE stacks #1189 on it). REQ-TRU-015.
- Risks: nothing writes the packet table yet from a live decision (Trust assembly, #1200, is not wired), so the route serves nothing in the running stack until the CONFIRM slice; the route is not mounted in the composition (A883 wiring slice).
- Tests added: `cmd/core/approval_packet_route_test.go` (red `1539a150`), plus an empty-label case added with the green after a hand mutant survived.
- Not done: mounting the route; the pack's labels for slot status, connector tier, risk signals and actor kind (the pack has none; a label source is a port).

# Session 2026-12-06 06:20 WAT · CON-12 (slice 4)

## Session summary
- What changed (PR links): noema#1225, A955. The route refuses a label longer than the contract's 80 characters (counted in characters) with INTERNAL_SAFETY_BLOCK; it never truncates one.
- Why: A955 (an over-long label fails closed). Packcheck's own bound on the pack's labels is C2's noema#1293.
- Risks, and how they are contained: a pack whose label is over 80 characters makes every packet that shows it refuse; that is the intended fail-closed result, and packcheck is where it is caught first.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-015, REQ-SEC-003, AGENT-13: `TestAnOverLongLabelRefusesTheAnswerAndIsNeverTruncated` (81 and 99 characters per code kind; exactly 80 characters of two bytes each is shown whole). Three hand mutants (`>=`, byte length, `+1`) killed.
- Regression cases added: the test above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Postgres-backed `ApprovalPacketRows` and the pack-backed `PacketLabels` (later slices); the route is not mounted in the composition yet.
- Open questions (owner): none.
- Files to read first: `services/core/cmd/core/approval_packet_route.go`.
- Do not touch: `contracts/schemas/approval-packet-view.v1.json`.

# Session 2026-12-07 13:30 WAT · CON-12 (A982: each part's sign)

## Session summary
- What changed (PR noema#1200; the view and route of #1225 were merged into this branch): `approval-packet.v1` and `approval-packet-view.v1` carry `value.derivation[].op` (`add` or `subtract`, required); `Build` writes the pack's declared operation into it; the route copies it into the view. The view and route of #1225 reach this stack through the merge of `feat/CON-12-approval-packet-table`. Both contracts are unmerged and edited in place; models regenerated; every fixture of both contracts gained an `op` on each part.
- Why: A982 (add-or-subtract per part is accepted; each part's sign comes from the pack and the packet view shows it). REQ-TRU-015.
- Risks, and how they are contained: a packet stored before this change has no `op` and is refused when read (fail closed). Nothing writes the packet table from a live decision yet, so none exists in a running stack.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-015, INV-25: `TestBuildStatesEachPartsSignFromThePack`, `TestTheViewShowsEachPartsSignAndAPacketWithoutOneIsNeverShown` (shown, and refused with no sign or an unknown one), fixtures `derivation_op_missing` (required) and `derivation_op_unknown` (enum) for both contracts. Red `7786ebda`. Two hand mutants (Build drops the sign; route drops the sign) killed.
- Regression cases added: the above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the writer of the packet from a live decision (CONFIRM slice) sets each part's `op` from the pack's declared operation; the pack has no derivation graph yet (open point for the Architect, in the PR body).
- Open questions (owner): where the pack declares the operation per part (Architect).
- Files to read first: `services/core/trust/approvalpacket/approvalpacket.go`, `services/core/cmd/core/approval_packet_route.go`.
- Do not touch: `contracts/schemas/approval-packet*.v1.json` except by a contract change request once merged.
