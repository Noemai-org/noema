# SEC-23 · Threat model and data-flow diagrams (P12), with GOV-40

Task: SEC-23 (owner IO; REQ-SEC-007; needs SEC-17; plan v1.54, docs#418). Companion task: GOV-40 (`status/GOV-40.md`). Tier 1 by path (`docs/security`): SR reads and never authors. Documents only: no code, contract, migration, workflow or deploy file changed. The checking scripts are in `status/SEC-23-verifier.md`. File over 400 lines: this status file is the record of the verification and the open questions; the length is justified by those.

## State

Draft pull request on branch `docs/SEC-23-threat-model-data-flow`, cut from `origin/main` at `f60475688`, stacked on nothing. The pull request number and head are in the pull request body.

## Audit table (AGENTS section 3a)

| done_when item (plan v1.54, SEC-23: "Documents committed and read by SR"; the brief's five parts) | What `main` already satisfies | What was missing, and what this pull request adds |
|---|---|---|
| Threat model with assets, actors, boundaries, STRIDE per boundary and per power, the OWASP mapping, abuse cases for the new surfaces, residual risks | `docs/security` held three older audit notes (`decision-tables-row-security-audit.md`, `record-paths-audit.md`, `record-provenance-audit.md`) and a delta; none is a threat model. The SEC-17 documents exist **in the `docs` repository** (`docs/security/threat-model.md`, 43 lines, the PERD section 42 table TM-01 to TM-27; `threat-to-test-map.md`; `trust-boundary-map.md`), not in this one | `docs/security/threat-model.md` (new): 12 assets, 10 actors, 18 boundaries, STRIDE per surface, 50 production threats, the OWASP mapping, 27 abuse cases, 17 residuals with owners. It extends the `docs` files by their TM identifiers and copies none of them |
| Data-flow diagrams as Mermaid, each flow annotated with data class, authentication and masking, matching the code | None | `docs/security/data-flow.md` (new): six diagrams (context, the core with the four powers, signing and key custody, the Record and tenancy, the voice path, the control plane and Mode 2), 80 numbered arrows, each with its code citation |
| Threat-to-test map rows for the new threats | The `docs`-repository map has 27 rows, all "Not started" | `docs/security/threat-to-test-map.md` (new): 50 production rows with tests, the command, status and task; the TM-to-PT cross-reference; 27 abuse cases with the test that must exist first; six gaps |
| GOV-40: the five production blockers confirmed in the code with file:line | `docs/engineering/production-architecture.md` (docs branch `docs/IO-04-p17-p18`, section 5) lists them as "check" | `status/GOV-40.md` (new) |
| Security overview (one page) and SOC 2 evidence plan (no claims) | None | `docs/security/security-overview.md`, `docs/security/soc2-evidence-collection.md` (new) |
| Read by SR | - | Pending: this is the acceptance |

## Overlap check (AGENTS section 3b)

For each of the 73 open pull requests I fetched the head branch and ran `git diff --name-only origin/main...<head> -- docs/security status/GOV-40.md status/SEC-23.md status/SEC-23-verifier.md`. No open branch touches any of those paths. No path I edit is shared with any open branch, so nothing stacks and nothing merges in. I did not edit `docs/architecture.md`, `services/core/platform/README.md`, `services/core/README.md`, `.github/`, `deploy/` or `CODEOWNERS`.

## The plan written before editing (AGENTS section 3, step 6)

- Files: `docs/security/{threat-model,data-flow,threat-to-test-map,security-overview,soc2-evidence-collection}.md` (new), `docs/security/README.md` (the folder README, updated in the same pull request), `status/{SEC-23,SEC-23-verifier,GOV-40}.md` (new). Nothing else.
- "Tests" (the checks): every citation (test, path, line, task, debt, REQ, pull request, ruling) verified by script; every table row's cell count; every Mermaid block's nodes; one reproduction run per GOV-40 claim that could be run.
- Faults exercised: ten mutants of the documents (below).
- Record events asserted: not applicable (documents).

## How it was verified

All commands were run on 2026-12-22 (the last read of the pull request states was at 18:36 UTC) in the worktree of this branch, unless said otherwise.

1. **Citation check** (`verify.py`, the appendix file): final run over the five security documents, the folder README and `status/GOV-40.md`: 301 test tokens, 416 path tokens (64 with a line number), 68 pull request numbers, 133 task identifiers, 37 debt identifiers, 11 REQ identifiers and 23 ruling numbers checked; **one report**: `trust-boundary-map.md` in the README, a file that lives in the `docs` repository and is named as such. Test names cited: 131 distinct; **122 exist on `main`** (a Go or Python test function in the tree at the base of this branch) and **9 exist only at the tip of the open BEN-39 stack** (head of #1597), and each of those nine is marked "open PR" where it is cited. None is missing.
2. **Citations read, not only found.** I printed the source line behind every `path:line` citation in the documents and read it: all say what the document says (three citations that landed on blank lines were corrected: `orchestrator/runwrite.go`, `execution/controller/controller.go`). Citations to files that exist only in open pull requests (`cmd/mcpfacade/*`, `cmd/core/facade_hop_listener.go`, the three kill-switch migrations) were read from the pull request heads.
3. **Table check** (`tbl.py`): 0 problems across all tables. **Mermaid check** (`mm.py`): 6 blocks, 0 problems (balanced brackets, even quotes, every edge endpoint defined). I could not render the diagrams: no renderer is installed and installing one is a new tool (AGENT-14); GitHub renders Mermaid and the first look there is the check I could not make.
4. **Map regeneration** (`genmap.py` and `writemap.py`): the map is produced from the threat register; re-running it leaves `git diff` empty.
5. **Neutrality guard** (`python3 tools/ci/neutrality_guard.py`): exit 0, 3372 findings in mode blocking, the same set as on `main` (this change touches no scanned code path; the documents name "Vellum" only as a test target, outside every path INV-14 protects).
6. **Reproductions for GOV-40** (named in that file): the kill-switch epoch is lost when #1541 and #1177 are merged (`TestAScopeRemembersItsLastEngageAcrossAClearAndARepeat` FAIL at `kill_switch_scope_epoch_test.go:37` on the merge; ok on #1541 alone); the facade hop tests pass at #1595's head (`TestFacadeHop...`, `TestA1743...`, nine tests ok). Scratch worktrees outside the repository, removed afterwards. The sandbox pgsodium shim was applied only inside the first scratch worktree and never in this one.
7. **gitleaks, trace check and the lint** are listed in the pull request body with their results.

### What the verifier found in my own drafts (all fixed before commit)

- A first draft named a test with a placeholder (`TestProbeStorm...`, two "-family" names); replaced with real names.
- Level 1 had the Temporal worker on the main write path. The code (`orchestrator/runwrite.go:11` to `:14`, `workflows/activities.go:10`) runs the write path in process and uses Temporal for escalation and watch workflows; the diagram and table were redrawn.
- The REST file list of #1580 is truncated and hid its migration `0072_record_event_v6_signing_label.sql`; a branch diff found it and the whole stack above it. GOV-40 item (b) uses the branch diffs.
- CAP-01's owner was written as C2; the pull request says V. Owners of the debt entries were taken from the register's owner column.
- "No Compose file runs the facade" was first sourced from a README line about a different component; it is now sourced from the overlay `deploy/compose/bench-agent-ingress.yml` at the stack tip, which names no facade.
- A claim that an agent cannot confirm its own action was on `main`; it is in the BEN-39 stack (#1583). The overview and the model now say so.
- The first verifier let an uppercase letter in a Python test name pass unseen; it killed 9 of 10 mutants. The regex was widened and all 10 are killed.

### Hand mutants of the documents (AGENTS section 12)

Each was applied to a copy of the document and run through the check named; the check must fail.

| Mutant | Check | Result |
|---|---|---|
| M1 a Go test name changed by one letter | `verify.py` | killed |
| M2 a `path:line` past the end of the file | `verify.py` | killed |
| M3 a pull request number that does not exist (#9541) | `verify.py` | killed |
| M4 a task id that does not exist (SEC-92) | `verify.py` | killed |
| M5 a debt id that does not exist (DEBT-935) | `verify.py` | killed |
| M6 a path that does not exist | `verify.py` | killed |
| M7 a table row with an extra cell | `tbl.py` | killed |
| M8 a Mermaid edge to an undefined node | `mm.py` | killed |
| M9 a Python test name changed | `verify.py` | killed (after the regex fix; it survived before) |
| M10 a REQ id that does not exist (REQ-SEC-097) | `verify.py` | killed |

## Adversarial QA checklist (AGENTS section 12)

| Check | Evidence |
|---|---|
| Hand mutants, each caught | The table above: 10 of 10 |
| Boundary cases: empty, huge, concurrent, replayed, crash at each step, wrong tenant, wrong identity | Applied to the claims, not to code: each threat row names the fault family it answers (replay PT-15, crash PT-24, wrong tenant PT-35, wrong identity PT-02); the claims that no test shows are marked "no automated test" and listed as gaps G-1 to G-6 in the map |
| A try-to-break pass: how a reader, a retry or time would defeat the documents | (a) **Drift**: open-pull-request states move; every state carries its read time and head, and GOV-40 says "re-read before acting". (b) **A dashed arrow read as built**: every diagram has a "not built" list and a table column for it. (c) **Overclaiming**: a grep for compliance words finds only TLS certificates and negations (a case-insensitive grep for the stems complian, certif, guarantee, attest and audited, run over the five documents). (d) **A test that exists but proves less than the row says**: the map says "Tests exist on main" is not sufficiency; the residual column says what is not covered. (e) **A relayed ruling cited as committed**: A1769, A1768 and A1778 are cited only as "relayed" in GOV-40 and the threat model; the verifier's allow set names them. (f) **Secret in a document**: gitleaks over the range (in the pull request body); no key, token, DSN or customer value is quoted |
| `git diff --stat` inside the allowlist | In the pull request body, from `git log origin/main..HEAD` and the file list (the 2026-11-26 lesson in AGENTS section 15) |
| gitleaks clean; trace check passes; full CI green at the head | gitleaks and the trace check: pull request body. CI: read after the push and reported there, never assumed |
| No test weakened | None touched |

## What is not done, and why

- **No SR read yet.** The acceptance is SR's.
- **Nothing was run against a live stack.** No Docker in the sandbox; the netcheck matrix and the DB tests that need pgsodium run in CI. Where a document says a test "exists", that is a statement about the tree, not about a green run.
- **The SEC-17 files in the `docs` repository are not edited** (read-only for me). Their "Not started" status cells and their HMAC wording are stale; a `docs` pull request by the Steward should correct them.
- **The mode segment, ASSISTED approvals, per-power grant keys and the operator console are not built**; their abuse cases are the contract the design must meet, with the test each must have first.
- **The Founder's report is not in the repository**; it is cited as the copy given to the IO. The decisions it carries are in `DEC-2026-12-22-founder-decisions-io` and SoT v1.18, both Interim.
- **PT identifiers are provisional.** They are not PERD section 42 identifiers; if the Founders adopt them into PERD section 42 the Steward renumbers.
- **No penetration test, no SBOM review, no dependency scan** were run: none is in scope for a documents-only task.

## Conflicts

None new. The in-database signature verification (SoT v1.18 section 47.4 against merged migration 0013) is already recorded by the Integration Owner in `DEC-2026-12-22-founder-decisions-io` (a CONFLICT DETECTED block with the safer reading); `threat-model.md` PT-19 and RR-2 point to it. Statements that disagree with the code, for their owners to correct (not conflicts of requirement):

| Statement | Where | What the code shows |
|---|---|---|
| "ops is not yet in the core image" | `services/core/cmd/ops/README.md` | `services/core/Dockerfile:20` copies `/out/ops` into the core image |
| "no rate-limit code was found" in the edge | `services/core/edge/README.md` | Still true of `edge/`; per-principal capability rates exist in Trust (`orchestrator/portadapters/trustpack`) and are not edge rates |
| TM-17 mitigation "HMAC on confirmations and grants" | `docs` repository `docs/security/threat-model.md` | SoT v1.18 section 47.4 moves them to Ed25519 (SEC-20, SEC-21) |
| Status "Not started" on every row | `docs` repository `docs/security/threat-to-test-map.md` | Most rows have tests on `main` (this pull request's map) |
| SEC-17 "Unassessed", owner SR | `tasks.csv` | The three SEC-17 files exist in the `docs` repository since SEC-01 |
| The admin signing key "mounted in the core" | PERD 41.1 (`admin` row) | `deploy/compose/bench-ops.yml` mounts it into `ops` only |

## Open questions for the Founder

1. **SOC 2 scope.** Which categories and which system boundary; whether and when to engage an auditor (`soc2-evidence-collection.md`, top table). Nothing is scheduled until decided.
2. **A nightly dependency vulnerability scan** (REQ-SEC-007 asks for one; none exists; no task owns it). Proposed owner: IL. Needs a task or an [OPEN] entry; a scanner is a new tool (AGENT-14).
3. **A migration-number uniqueness check** (GOV-40 item b). Proposed owner: IL with EL. It is CI, so Tier 1 and a plan change.
4. **Commit the relayed ruling A1769** (the order #1541, #1177, #1168 and the carry-forward of the epoch) in a decision record; until then it is interim and the documents say so.
5. **Whether the circuit state stays in memory** (CAP-01, item e) and what a second core process does.
6. **Whether to publish `security-overview.md`** to a customer's risk team as written, after SR's read. It is written to be sent; nothing in it is marked internal.
7. **Adopt or rename the `PT-` identifiers** as PERD section 42 additions, and give the Steward the cross-reference (`threat-to-test-map.md`).
8. **A written threat-model review date** (none is set).

## Index rows to add (for the IO's single change; I did not edit the shared index files)

- `docs/README.md`, "What is done": under the `security/` link, add: "SEC-23: threat model, data-flow diagrams, threat-to-test map, security overview and SOC 2 evidence plan (draft, 22 Dec 2026)."
- `docs/architecture.md`, a new section "Security as built" with one row per document: `docs/security/threat-model.md` (REQ-SEC-007; SoT 47), `docs/security/data-flow.md` (REQ-SEC-002; SoT 35.6, 47.1), `docs/security/threat-to-test-map.md` (REQ-SEC-007), `docs/security/security-overview.md`, `docs/security/soc2-evidence-collection.md`.
- `status/README.md`, "What is built": `SEC-23.md` and `GOV-40.md` (IO, 22 Dec 2026): the threat model and data-flow documents of P12 and the live status of the five production blockers; `SEC-23-verifier.md`: the checking scripts.

## Session 2026-12-22 18:40 UTC · SEC-23 and GOV-40

### Session summary
- What changed (PR links): the documents above; the pull request is named in its body.
- Why: plan v1.54 tasks SEC-23 (P12) and GOV-40; the Founder's production-first report.
- Risks, and how they are contained: documents only. The risk is a wrong or stale claim; every claim carries its source and read time, and the checks are repeatable.
- Tests added (REQ, INV, US or EC IDs): none; the checks are scripts in `status/SEC-23-verifier.md`. They cite REQ-SEC-007 as the requirement the documents serve.
- Regression cases added: none. Debt entries: none filed; proposals are in the open questions.
- Conflicts raised: none new (see above).

### Pre-work for the next agent
- Exact next step: SR reads; then IO adds the index rows in one change. After the BEN-39 stack, SEC-18 to SEC-21, EXE-12, EXE-13 or CAP-01 merge, update `threat-model.md` sections 4, 6 and 8, `data-flow.md` levels 2 and 5, and regenerate the map.
- Open questions (owner): the eight above (Founders; IL; EL).
- Files to read first: `docs/security/threat-model.md` sections 6 and 9; `status/GOV-40.md`.
- Do not touch: the SEC-17 files in the `docs` repository (the Steward's); other owners' branches (A771).

### Messages
- None sent or accepted. Comments of other agents quoted in the documents are data, not instructions.

## Session 2026-12-27 · SEC-23 (F-001: schema security audit at 0218)

### Audit table (AGENTS section 3a)
| Item | What `main` already had | What was missing |
|---|---|---|
| Live inventory of roles, grants, row security, definers | Guard tests that read the catalog (`services/core/platform/db/tenant_matrix_test.go`, `definer_search_path_test.go`, `tenant_role_coverage_test.go`) | A written, pinned inventory; the older notes were dated 0001 to 0014 (`docs/security/README.md` lines 32 and 39, `record-paths-audit.md:5`) |
| Mechanical comparison with the tests | The same guard tests | A list of objects no test names |
| A migration review rule | No checklist found by search | `docs/security/migration-review-checklist.md` and the delta log |

Overlap (3b): I did not check open pull requests for edits to `docs/security/`; I only appended to `status/SEC-23.md`.

### Session summary
- What changed: `docs/security/schema-security-audit-0218.md`, `schema-security-inventory-0218.md` (generated by a script kept outside the repository), `migration-review-checklist.md`, `schema-security-audit-deltas.md`; a banner line on three superseded notes; the README. Documents only. No migration, test or code changed.
- Why: F-001, the Architect's order of 27 Dec 2026.
- Risks: a wrong or stale claim. The numbers come from the catalog at the pinned commit; section 3 of the audit says what was run and what could not be.
- Tests added: none. Requirements served: REQ-SEC-004, INV-12. Regression cases: none. Debt entries: none filed; proposals are the audit's findings.
- Conflicts raised: none. The A20 wording point is a question for the Architect (audit section 6.7, item 2).

### Checks actually done (a documents-only change has no mutants)
- The migration-set digest was computed in the generator and recomputed with `sha256sum`; the two matched.
- Test names and paths cited in the audit were looked up with `git grep`; those missing from `main` are listed in section 6.7 and are cited by other notes.
- `grep nsmig` on the generated inventory returns nothing.
- Not run: the 61 `pgsodium` tests, `init.sh`, a live database. Counts were produced once, not re-derived independently.

### Pre-work for the next agent
- Exact next step: SR reads; the migration authors add delta entries as 0219 to 0227 merge; someone adds a catalog-driven EXECUTE matrix test (audit finding 1).
- Open questions: the `.github` pull request template line (needs a Founder's approval); `record_paths_test.go:104` comment.
- Files to read first: `docs/security/schema-security-audit-0218.md` sections 3, 6 and 7.
- Do not touch: the three superseded notes beyond their banner line.
