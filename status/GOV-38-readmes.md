# Status · GOV-38 · folder README reconciliation (Repo Steward)

Updated 2026-12-06. Task GOV-38 (A968, plan v1.41, docs#296; before that ruling the work was filed under GOV-36, which is the Tushe delta, so the commits and branch names still say GOV-36 and are not rewritten). This file was `status/GOV-36-readmes.md` and was renamed by A968. Owner: Repo Steward.

## Session 2026-12-06 (Repo Steward)
- **What changed:** a `README.md` in every code or container folder of `noema`, in nine parts, each a separate pull request by area. About 330 files: roughly 160 new and 170 reconciled. Each follows one layout: what the folder is for, task and requirement IDs, what is done, what is not done, blockers and constraints, what it needs, what it works with (relative links), how to run its tests, and its sources and gaps.
- **Why:** many folders had no README or one written before the code changed (the order of 6 Dec 2026). A README says what was built; it defines nothing (AGENTS section 9).
- **How:** one agent per area read the code, the tests, `status/`, the CI workflows and `docs/poc/execution/tasks.csv`. Status text says "tasks.csv says X" and is never presented as proof. Where the code disagrees with `tasks.csv`, the README says so.
- **Checked:** every relative link resolves; every README has the required headings and a date line; only `README.md` files changed; `tools/lint/run.py`, `check_secret_refs`, `check_no_rapid_files` and the INV-14 hard-code guard pass; the tests that read a README pass (`deploy/compose/audio-store`, the stand-in route table, packs, contracts). The full CI suite was not run locally.
- **Not edited because a test reads them:** `contracts/README.md`, `contracts/schemas/README.md`, `packs/README.md`, `packs/fintech/lexicons/README.md`, `benchmark/runner/README.md`, `benchmark/policies/README.md`, `benchmark/generator/README.md`, `benchmark/compile_acceptance/boundary-a604/README.md`. They may be stale; fixing them needs the test and the text changed together.
- **Folders with no README on purpose:** data-only folders (`testdata`, `fixtures`, recorded runs, lint canary leaves), described in their parent's README.

## Contradictions found: tasks.csv against the code (for the Steward and the Architect; nothing was changed)
- **Backlog or Unassessed, but code and tests exist:** PCK-05, AMB-01, AMB-03, AMB-05, INP-01, STM-02, STM-03, EXE-06, RES-02, RES-04, RES-05, REC-07, REC-10, REC-12, EVD-04, EVD-05, UND-15, CON-09, CON-10, CON-11.
- **Status behind the code:** REC-06 (Ready; CI steps and nightly workflow exist); TRU-04, TRU-06, TRU-07, TRU-10 (In progress; code present).
- **PCK-01 is Done**, but six `packs/fintech/` subfolders hold no data; the content is still in `fintech_v1.json`.
- **An ID used for other work than its row:** UND-02 (cited by the bakeoff and model-selection code; the row is the Input Gateway); TRU-15 (status file names the ranker; the row is "Approval evidence"); EXP-05 (the code uses it for the explainer's payment facts; the row is "Operator evidence packet"); PCK-07, PCK-08 and PCK-09 (status files); GOV-34 (a re-point commit; the row is about plan v1.35); ENV-04 (compose, netcheck and init steps; the row is "Normalised adapter payloads").
- **Used in code or status, not in tasks.csv:** UND-18, STM-07, SEC-KEY-ROTATED, the DEBT-xx IDs, and a task for `synthetic/toolfacade`.

## Things the READMEs found that need a human
- **No production caller found by grep:** `outcome/verifier.New`; `execution/recovery` and `execution/limits` (imported only by tests); `receiptsig` (imported only by `adapters/outcome_e2e`). These are findings from import search, not proof.
- **A committed rapid counterexample** in `execution/controller/testdata/rapid` (two `.fail` files) and one in `understanding/testdata/rapid`. AGENTS section 15 forbids committing them without a real defect.
- **`deploy/spike/pgsodium`:** Compose and CI build the Postgres image from it, yet the open-decisions register lists OD-P-72 as PROPOSED.
- **Stale statements left in code, not edited:** the header of `deploy/compose/docker-compose.yml` says the proxy and runner do not exist; `benchmark/bakeoff/run.py` `get_decider` says it never has a key although a live run is committed; `doc.go` of `evidence/layer`, `evidence/freshness`, `trust/grants`, `trust/clocks`, `execution/controller` and `execution/signing` still say "empty" or "not built"; `services/core/trust/README-candidates.md` says the ranker is not built.
- **`workflows`:** the worker registers `EscalateCase` but not `ClarificationLapse`.
- **`tools`:** `require_docs_token.py` points to `docs/vendors/README.md`, which does not exist in this repository; `test_check_pr_conflict.py` is run by no workflow.
- **Unverified:** whether the core's candidates route (`POST /internal/v1/evidence/candidates`) is mounted; whether the Intron speech adapters are wired outside `voice/baseline_run.py`; per-mode evil-provider compose services (none found in `deploy/` or `.github/`); the migration ledger (noema#183) lives outside the repository, so which numbers are free is unconfirmed (0002, 0009 and 0022 have no file).
- **Counts carried from old READMEs, not re-measured:** suite counts, "177 of 320" (replay), "327 cases" (generator). Test counts in `services/core` come from `grep 'func Test'`, not from a run.

## Pre-work for the next agent
- Exact next step: a Founder who did not author these pull requests reviews them. Cross-folder links resolve fully only once all of them have merged.
- Open questions (owner): which task ID owns README upkeep, if any (Architect); whether the Steward should now update `tasks.csv` status against the contradictions above (Steward, with the Architect); the eight READMEs read by tests, to be reconciled with their tests (the owners of those folders).
- Files to read first: this file; `docs/architecture.md`; the README of the folder you change.
- Do not touch: the data-only folders; any README a test reads, without changing the test in the same pull request.
