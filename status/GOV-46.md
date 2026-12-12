# Status · GOV-46 · AGENTS.md copy re-pointed to the docs commit with A1224 and A1226 (Repo Steward)

Updated 2026-12-12. Task GOV-46 is the Steward's working ID for this copy; it is not a row in `tasks.csv` (the Steward has not checked for a row and does not claim one).

## Session 2026-12-12 (Repo Steward)
- **What changed:** `AGENTS.md` only. The copy is re-pointed from docs commit `c1ef52197cd08d8fb2a0ecc91665b75108374598` to `827c2d48610713f9dff9f8386ff9e424a0f40929` (docs `main` after docs#329). The only content difference is the "Re-read rule" sentence group in section 11 ("Review standing"): A669, A738 and A748 are replaced by A1224 as narrowed by A1226 (docs#327), and A1224 and A1226 join that paragraph's ruling list. Made with `python3 tools/vendor/repoint_docs.py --docs <docs checkout at 827c2d4>`; the other four vendored copies differ from docs only in the commit named in their header, so they are not part of this pull request (the drift guard ignores that: `--check --ignore-commit` reports all copies match).
- **Why:** the Architect's order of 12 Dec 2026 ("go ahead with the noema AGENTS.md copy now: one PR replacing the A669 review-standing text with A1224/A1226, stating the docs commit it was copied from"). The docs original wins on any difference (AGENTS section 16).
- **Risks:** A1224 and A1226 are Interim and count when their records merge (docs#325, docs#326, both merged). `AGENTS.md` is a Tier 1 path: SR reads fresh (A1226 point 1), and the Founder approves and merges from the Founder's own account.
- **Tests:** none added. `repoint_docs.py --check --ignore-commit` at docs `827c2d4` reports all vendored copies match.

## Pre-work for the next agent
- Exact next step: SR reads; the Founder approves and merges.
- Open questions (owner): none for this change.
- Files to read first: `AGENTS.md` section 11; docs `DEC-2026-12-12-rulings-a1224-a1225` and `DEC-2026-12-12-ruling-a1226`.
- Do not touch: the other vendored copies, in this pull request.
