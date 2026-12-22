# Status · GOV-47 · vendored docs copies re-pointed to docs 5e3672f (Repo Steward)

Updated 2026-12-20. Task GOV-47 is the Steward's working ID for this re-point; it is not a row in `tasks.csv` (the Steward has not checked for a row and does not claim one). It repeats GOV-34 and GOV-46.

## Session 2026-12-20 (Repo Steward)
- **What changed:** the five vendored copies (`AGENTS.md`, `CLAUDE.md`, `contracts/state-registry.md`, `contracts/perd-32-2-event-types.md`, `services/core/orchestrator/perd-28-2-state-machine.md`) are re-pointed with `python3 -I tools/vendor/repoint_docs.py --docs <docs checkout at 5e3672f>`. Only `AGENTS.md` differed in content (the docs original gained the section 3a and 3b audit and overlap steps, the PR plain-English block, the draft rule, the A1046 line and the pre-PR QA list); the other four change only the docs commit named in the header.
- **Why:** the scheduled `docs-drift` run on `main` failed with "AGENTS.md: differs from docs 0d38c4f" (run 50485420754). The founder asked for the red checks on `main` to be fixed.
- **Risks:** `AGENTS.md` and `CLAUDE.md` are Tier 1 paths (SR reads fresh, A1226). The change is generated, not hand-edited.
- **Tests:** none added. Locally: `repoint_docs.py --check` reports all copies match docs `5e3672f`; `python3 -m unittest tools.vendor.test_repoint_docs tools.vendor.test_drift_guard` ran 19 tests, OK. Local runs are not CI evidence.
- **Not fixed here:** the `compose`/`grantdrill` failure on `main` head `5848e8d` was a checkout network error on 18 Dec (`unable to access github.com`, exit 128), not a code failure; it needs one re-run, not a change.

## Pre-work for the next agent
- Exact next step: SR reads; the Founder approves and merges; re-run `docs-drift` after merge.
- Open questions (owner): none.
- Files to read first: `tools/vendor/README.md`; docs `AGENTS.md`.
- Do not touch: `integ/gw1`, #1516, other agents' branches.
