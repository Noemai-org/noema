# Status · TRU-07: the pack's texts of a confirmed write (A1967)

# Session 2026-12-24 17:45 WAT · TRU-07 (packet labels, version 3)

## Audit (AGENTS 3a) and overlaps (3b)

| Item | On `main` | Added here |
|---|---|---|
| A pack can hold the texts of a write a rule asks a person about (`confirmed`) | no: `packet_labels.v2` refuses the member | `packs/schemas/packet_labels.v3.json` and its packcheck rules |
| The core reads them | on `fix/TRU-07-late-confirmation` (`trust/approvalpacket/labels.go`), not merged | nothing: no core file changes |

Overlaps: `feat/RES-03-template-keys` (noema#1747) edits `tools/packcheck/checks.py` in another function. No branch had a version 3 of this schema (`git log --all` and a search of every ref).

## Session summary
- What changed (PR links): none open yet. The schema, `check_confirmed_texts` in `tools/packcheck/checks.py`, the entry in `contracts/legacy-versions.json` and `LEGACY.md` that keeps version 2 unmarked, and `tools/packcheck/README.md`.
- Why: without the texts the core refuses the confirmation of such a write, because nobody was shown what they approve (US-18, A1967).
- Risks, and how they are contained: a 2.0 file is still checked against version 2, so both shipped packs pass unchanged; no pack value is in this change.
- Tests added (REQ-TRU-009, REQ-TRU-015, INV-14, AGENT-13, AGENT-15): `TheTextsOfAConfirmedWrite` in `tools/packcheck/test_packet_labels.py`.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.

## QA
- Red: `be53d5269`, "schema_version: '2.0' was expected" and no version 3 file.
- Hand mutants, twelve, each killed: the undeclared, prohibited, governed, reason and tier rules dropped; each half of the plain-language rule dropped; the check not called; version 2 not read; a required member dropped, an open entry and a longer text in the schema. The mutant without the all-capitals half survived at first; the green commit adds the case "DONE" to the red test, which kills it.
- Boundary cases: an empty map, null, a missing member, an extra member, 300 and 301 characters, a blank text, five digits joined, an unknown version, a version that is a list.
- Not checked here: the core also refuses at start an entry for a capability no confirmation rule names, and one for a write with a financial consequence. packcheck does not say so.

## Pre-work for the next agent
- Exact next step: a pack change, on its own, sets `schema_version` to 3.0 and adds `confirmed`; the wording needs an owner. Merge the core reader first.
- Open questions (owner): should packcheck repeat the core's two start-up refusals (Architect).
- Files to read first: `tools/packcheck/README.md`, "The texts of a confirmed write".
- Do not touch: `packet_labels.v2.json`.
