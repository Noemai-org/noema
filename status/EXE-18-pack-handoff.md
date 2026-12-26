# EXE-18, the pack's handoff declaration (HO)

State: in review, pull request 1 of 3 (pack.v3 minor 3.1). Rulings A1857, A1858, A1868, A1883, A1884, A1890 (DEC-2026-12-24-rulings-a1850-a1876).

## Audit (main at `78a91b241`)

| Item | On `main` | Missing, built here |
|---|---|---|
| The archetype `DELIVER_HANDOFF` | no: `archetype_bindings` had four words | the fifth word, minor 3.1 |
| A pack says how it hands off | no | `handoff` in `contracts/schemas/pack.v3.json` |
| A handoff step binds only to three archetypes (A1884) | no | `tools/packcheck/checks.py` `check_handoff`; `services/core/platform/packdoc/handoff.go` |
| A `DELIVER_HANDOFF` capability is a plain new record (A1890) | no | the same two places |
| The core checks bindings itself | no: `packdoc` dropped `archetype_bindings` unread | every pack.v3 read goes through `strictV3` |
| The exemption from the signed record | no | not here: `status/EXE-18-qualification.md` |

## Overlaps (open pull requests, 24 Dec 2026)

- `services/core/platform/packdoc/packdoc.go`: noema#1682 (`control_refs`). Other lines; `git merge-tree` is clean. No shared meaning.
- `tools/packcheck/checks.py`: noema#1583, noema#1610. `git merge-tree` with #1610 merges the file.
- `contracts/README.md`: noema#1464, #1594, #1607, #1637, #1668, #1677, #1688, #1696. Each appends a section.
- noema#1689 (channel guard): no shared file. No channel product is named here.

## Does changing pack data alter a recorded model request?

Measured on a scratch copy; nothing was re-recorded and no pack is changed here.

| Change to `fintech_v1.json` and `fintech_g1_compile.json` | Recorded G1 and GW1 compile requests | Canonical inputs, written again by `TestWriteG1Fixture` |
|---|---|---|
| none | all served | byte for byte the committed `g1` and `gw1` files |
| `handoff`, the new binding, `schema_version` 3.1 | all served | the same bytes |
| one more capability | all served | the same bytes |
| control: one intent's display name | 12 of 15 tests fail | not run |

Why: a request is built from `intent_nodes`, `understanding` and the lexicons. **One path reads the capability list:** when a customer explicitly asks for a remedy, the second question of the `requested_remedy` slot lists every capability id of the pack (`understanding/pipeline/steps.py` `pick_gated`, `catalogue.py` `vocabulary_for`). None of the committed G1 or GW1 cases reaches that question from a pack file changed here, so they are safe. A new or renamed capability changes that question for any other recording and for a live call.

So: adding `handoff` or a binding is free. Adding, removing or renaming a capability is safe for the committed recordings and must be tested again if a recording of a remedy pick is added. `fintech_g1_compile.json` needs no edit at all.

Tests run on each variant: the two stack replay tests (15), every model-service test that names compile, replay, catalogue, record or pack (802), and four `benchmark.compile_acceptance` modules (169).

# Session 2026-12-24 08:00 WAT · EXE-18

## Session summary
- What changed (PR links): the pull request of `feat/EXE-18-pack-handoff`.
- Why: a pack must say where a handoff goes and when it is finished, and must not be able to call a refund a handoff.
- Risks, and how they are contained: a pack that lies in every field (a plain new record, no money, no access, not governed) loads. That is closed in Execution by the signed qualification record, never by the pack.
- Tests added (REQ, INV, US or EC IDs): `tools/contracts/test_exe18_pack_v3_handoff.py`, `tools/packcheck/test_exe18_handoff.py`, `services/core/platform/packdoc/handoff_test.go` (REQ-TRU-010, REQ-EXE-010, INV-05, INV-14).
- Regression cases added: none; no bug is fixed.
- Debt entries: none.
- Conflicts raised: none.

## QA
- Red: commit `865baef9b`. First failing assertions: `a sound handoff was refused: packdoc: the pack does not decode: contracts: PackV3: member "handoff" is not allowed` (Go); `'DELIVER_HANDOFF' is not one of [...]` (Python).
- Hand mutants: 27 (7 in packcheck, 20 in the core), each built, each killed by a named test.
- Boundaries: no binding at all, an empty step list, an empty or repeated status, a repeated destination, a capability declared twice with a harmless second copy, a missing side effect or consequence (a refusal, never a NONE), a 3.0 pack with 3.1 members, a version 1 or 2 pack, an unknown version.
- Try to break: a refund as a step, as the delivery, as an evidence step, and with its governed write removed; a hold; a second binding for one capability. All refused.
- Not applicable: concurrency, replay, a crash, wrong tenant (a pure read of one document).

## Choices made (safer reading, AGENT-20), for HO
- The `financial` and `access` rule and the governed-write rule hold for every handoff step, not only for `DELIVER_HANDOFF`: a refund bound to `APPEND_EVIDENCE` would otherwise pass A1884.
- A `DELIVER_HANDOFF` step with no `CONNECTOR` destination is refused. A console-only handoff may have no steps (A1868).
- 3.1 members in a 3.0 pack are refused.

## Pre-work for the next agent
- Exact next step: the shipped packs declare `handoff` (their own pull request: `schema_version` 3.1, manifest pins).
- Open questions (owner): none.
- Files to read first: `services/core/platform/packdoc/handoff.go`.
- Do not touch: the recordings, `packs/fintech_g1_compile.json`.
