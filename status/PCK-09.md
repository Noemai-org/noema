# Status · PCK-09

State: green locally, not pushed. Authored By: Engineering Lead (EL).

# Session 2026-11-24 · priority routing pack member (A644)

## Session summary
- What changed: a new pack member `packs/fintech/routing/priority_routing.v1.json` (SLA phase to `{priority, owner_queue}`, SYNTHETIC) with its schema `packs/schemas/priority_routing.v1.json`; the manifest kind `priority_routing` (at most one; `manifest.v1.json` enum, additive); `tools/packcheck` checks it (schema, phases are the pack's `sla_phase`, queues are in `routing_allowlist`, every `sla_phase` has an entry, A660); `platform/packload` verifies it and returns `Pack.PriorityRouting`; new package `platform/priorityrouting` (`Parse`, `Table.Lookup`, `Table.Phases`). The fintech manifest pins the file; the kind is additive and carries no version gate (the manifest is version 4 on main since A645).
- Why: ruling A644 (interim, relayed, not yet committed), with A640: EL supplies only the priority routing as a separate member; C1 builds the evaluator that reads it.
- Risks, and how they are contained: the manifest pin and version lines are also touched by noema#897, #902, #916 and #910 (merge conflict expected); values are SYNTHETIC placeholders, not a policy (AGENT-16); the loader does not parse (the reader does), so a malformed member is refused at wiring, not at load.
- Tests added (REQ-CAP-001; INV-14, INV-21; A551, A616): `platform/priorityrouting/priorityrouting_test.go`, `platform/packload/packload_priority_test.go`, `tools/packcheck/test_priority_routing.py`, changes to `test_manifest.py` and `packs/tests/test_manifest_schema.py`.
- Regression cases added: none (new feature).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: C1's evaluator calls `priorityrouting.Parse(verified.PriorityRouting)` once at wiring and `Lookup(phase)` per case. An unlisted phase gives the zero Entry and false (A660, fail-closed); treat it as a fault. packcheck guarantees every clock status has an entry.
- Files to read first: `services/core/platform/priorityrouting/priorityrouting.go`, `packs/fintech/routing/README.md`.
- Open question (Architect): the vocabulary for "every phase" is `predicate_variables.sla_phase`, tied to the `trust/clocks` `Phase` constants by a test; EL's reading of A660, pending confirmation.
- Do not touch: the manifest `expected` ids, `fintech_v1.json`.

# Session 2026-11-26 · parser refuses `note: null` (A678)

## Session summary
- What changed: `platform/priorityrouting.Parse` read `note` as `*string`, so `"note": null` decoded to nil and was accepted. `note` is now read raw and must be a JSON string of 1 to 4000 bytes when present. main was merged: the manifest keeps its version 4 and gains the `priority_routing` kind beside `limits` and `injection_patterns` (no new version; the pin of the routing file is unchanged).
- Why: A678 (interim, relayed, not yet committed): the parser refuses `note: null`, because the schema requires a string when present.
- packcheck: already refused `note: null` (the schema says `"type": "string"`); `test_a_null_member_fails` now pins that, for `note` and for every other member.
- Other optional members with the same hole: none. `note` is the only optional member. Every other member is required and a null in it was already refused (table id, label, version, phases, entry, priority, owner queue); tests now cover each.
- Tests added (REQ-CAP-001; INV-21; A678): `TestAMemberThatIsNotExactlyItsShapeIsRefused` (null and non-string note, empty and over-long note, nulls in each required member), `TestTheNoteIsOptionalAndBounded`; `test_a_null_member_fails` in `tools/packcheck/test_priority_routing.py`.
- Regression cases: the `note null` case. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: push the red, read its job, push the green (EL).
- Do not touch: the manifest pin of the routing file.

# Session 2026-12-05 WAT · PCK-09 `acct` pack v1 (A859, A860)

## Session summary
- What changed: `packs/acct_v1.json` (one capability, `acct.cap.update_contact_channel`, a guarded update; email and phone only; a rule refuses a contact substitution), `packs/schemas/acct/update_contact_channel.v1.json`, `packs/tests/test_acct_pack.py`. This branch is stacked on #1174 (`pack.v2`, C2's); the diff against it is these three files and this status file.
- Why: A860 (`acct` pack v1, the second pack in one tenant beside `fin`, TRU-19).
- Risks, and how they are contained: every number in the pack (limits, timeouts, freshness) is a SYNTHETIC placeholder, not a policy (AGENT-16, AGENT-18); the pack name says so. The substitution rule is `PROHIBITION` class with effect `REJECT`, the effect names `pack.v1` uses.
- Tests added (REQ-CAP-001, REQ-CAP-006, REQ-TRU-016; INV-14, INV-05): `packs/tests/test_acct_pack.py` (six tests; red at 492d2a5d).
- Regression cases added: none (new feature). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when TRU-19 lands, load `acct` beside `fin` in one tenant and check the two packs' identifiers never meet; read the descriptor's `governed_write` members through `pack.v2` once the loader accepts it.
- Open questions (Architect): none.
- Files to read first: `packs/acct_v1.json`, `contracts/schemas/pack.v2.json`.
- Do not touch: the priority-routing member and the manifest pin of the `fintech` pack.

# Session 2026-12-10 WAT · PCK-09 (A1095, IL as co-author, A771)

## Session summary
- What changed (noema#1170): merged `main` (#1174 has merged; one conflict, `status/TRU-19.md`, both sides kept) and bound both policy variables. `new_channel_kind` is now a required `Reference` slot of the intent (`EMAIL`, `PHONE`). `current_channel_kind` is now a field of the `profile` evidence descriptor (`acct.src.profile_system`), no longer a free variable. The substitution rule is `not exists(profile where profile.id == subject_resource and profile.current_channel_kind == new_channel_kind)`: no row, no field or another kind all refuse.
- Why: A1095 and SR's NOT READY. With neither variable bound, `null != null` was false and `permit_update` permitted every update.
- The engine half (refuse a variable nobody gave; bind a `Reference` slot's value) is noema#1475, separate because A1053 bars a pack pull request from touching `services/core`. #1475 merges first.
- Not done: nothing yet supplies `profile` rows to the policy engine for `acct` (no `acct` connector or evidence list source on `main`). Until one does, the fact source refuses, so no contact update is permitted (fail closed).
- Tests added (INV-16, INV-14): four in `packs/tests/test_acct_pack.py`, red at `ce212a04`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: an `acct` evidence source that gives `profile.id` and `profile.current_channel_kind`.
- Do not touch: the equal ranking weights (A981 interim).

# Session 2026-12-11 · PCK-09 (A1165)

## Session summary
- What changed (PR links): #1498. `packs/acct/` gets its own manifest, evidence mapping and reconciliation rules.
- Why: A1165, so C1's real-manifest test and TST-07 can run.
- Risks: only a confirmed update resolves; every other state stays INSUFFICIENT_EVIDENCE.
- Tests added: `packs/tests/test_acct_evidence.py`.

## Pre-work for the next agent
- Exact next step: C1 loads it in the real-manifest test (A1161); TST-07 uses its hash once #1477 merges.
- Open questions: the pack-set loader takes one manifest path for every pack (C1).
