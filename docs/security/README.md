# docs/security

Date: 2026-12-22 · Status: three as-built security audit notes (6 and 7 Nov 2026), and the production-spine security pack of SEC-23 (22 Dec 2026): a threat model, data-flow diagrams, a threat-to-test map, a one-page overview and a SOC 2 evidence-collection plan

## What this is for
The audit notes below are older and narrower. The SEC-23 documents (draft, for the Security Reviewer's read) are the current security picture: what Noema protects, the actors, the trust boundaries, every threat with its test or its owner, and the honest limits. They extend the SEC-17 documents that live in the `docs` repository (`docs/security/threat-model.md`, `threat-to-test-map.md`, `trust-boundary-map.md`) and copy none of them.

These notes list the paths in the database that could let someone bypass row-level security or write to the Record, and what the Record carries for audit. Each is a checklist a Security Reviewer can follow against the migrations and the tests named in it. They are as-built notes, not authority: the SoT, the PERD and the rulings decide. All data is SYNTHETIC. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- No task ID found in tasks.csv, status/ or the notes themselves for the three notes. They cite rulings A6, A13, A20 and A40 (proposed or interim at writing) and migrations 0012 to 0014.
- SEC-23 (this folder's new documents, plan v1.54; REQ-SEC-007) extends SEC-17; the status of the five production blockers is in `status/GOV-40.md` (task GOV-40).
- Related tasks (tasks.csv): REC-01 – Record append – Done; REC-03 – Reconstruction endpoint v1 – Done; REC-05 – Chain verification – In progress; SEC-01 – Threat-to-test map – Done; SEC-02 – Isolation tests – Done.
- REQ-SEC-004 (tenant isolation tested in the database, AGENTS section 10), INV-12.

## What is done
- [`threat-model.md`](threat-model.md): assets, actors, 18 trust boundaries, STRIDE per boundary and per power, 50 production threats (`PT-01` to `PT-50`) each with its control, test, planned task or accepted residual and owner, the OWASP Agentic mapping, abuse cases for the mode segment, ASSISTED approvals, per-power Ed25519 keys and the operator console, and 17 residual risks with owners (SEC-23; no compliance claim).
- [`data-flow.md`](data-flow.md): six Mermaid diagrams (context, the core and its four powers, signing and key custody, the Record and tenancy, the voice path, the control plane and Mode 2), each arrow with its data class, authentication, what is masked and the code that makes it real; arrows that exist only in an open pull request or are not built are dashed (SEC-23).
- [`threat-to-test-map.md`](threat-to-test-map.md): one row per production threat with the tests that exist, the command that runs them and the planned task; the PERD section 42 threats and where each is covered; the abuse cases and the test each must have first; six gaps found (SEC-23). Generated from `threat-model.md`.
- [`security-overview.md`](security-overview.md): a one-page overview for a customer's risk team, claiming only what the repository shows and no certification (SEC-23).
- [`soc2-evidence-collection.md`](soc2-evidence-collection.md): a plan to start evidence collection with no tool and no claim: control families, where evidence already exists, owners, gaps (SEC-23).
- [`decision-tables-row-security-audit.md`](decision-tables-row-security-audit.md) (historical, superseded): migration 0012 (`decision_record`, `decision_grant` row-level security enabled and forced) and the catalog test `platform/db/rls_paths_test.go` that fails on any new path touching those tables; it records a real gap found in `outcome_record_verdict` (search path).
- [`decision-tables-row-security-audit-delta-exposure-release-expired-grant.md`](decision-tables-row-security-audit-delta-exposure-release-expired-grant.md): a delta note (11 Dec 2026, ruling A1160) beside the frozen audit above, listing what to check when the expiry release of an exposure reservation lands. Not as-built; the audit is not edited.
- [`schema-security-audit-0218.md`](schema-security-audit-0218.md) and its [generated inventory](schema-security-inventory-0218.md) (F-001, 27 Dec 2026): the live roles, grants, row-security state, definer functions and triggers at migration 0218, compared with the tests that claim to cover them; what was run and what could not be. [`migration-review-checklist.md`](migration-review-checklist.md) and [`schema-security-audit-deltas.md`](schema-security-audit-deltas.md) keep it current.
- [`record-paths-audit.md`](record-paths-audit.md) (historical, superseded by the audit above): which role holds what on the Record tables (ruling A20: audit reads through read functions only); checked by `platform/db/record_paths_test.go`.
- [`record-provenance-audit.md`](record-provenance-audit.md): what the stored Record carries for who, intent, evidence, policy, decision, action, verification and outcome; a reconstruction is consistent, not authenticated (ruling A40).

- [`anchor-aws-click-script.md`](anchor-aws-click-script.md) (SEC-16, 2 Jan 2027): click-by-click steps for the AWS test bucket (Object Lock at creation, default Compliance retention, the `ci-probe/` lifecycle rule) and the two IAM users, with the exact policy JSON for the put-only writer, the read-only verifier and the bucket policy, a table of what each row of `deploy/spike/anchor-store/aws_check.py` needs, and the GitHub Environment `anchor-store`. Tested as text by `deploy/spike/anchor-store/test_anchor_policies.py`; what AWS itself does stays UNVERIFIED until the first real run.

- [`authenticator-contract.md`](authenticator-contract.md) (SEC-22, 22 Dec 2026): what an adapter to the enterprise's IdP must provide behind `session.Authenticator`, and the conformance suite it must pass. Not an audit of the Record.

## What is not done
- The SEC-23 documents were read by no one but their author at the time of writing: the Security Reviewer's read is the acceptance (plan: "Documents committed and read by SR"). They describe `main` at `f60475688`; later merges (notably the BEN-39 stack, SEC-18 to SEC-21, EXE-12, EXE-13, CAP-01) change them.
- The SEC-17 documents in the `docs` repository are not edited here; their status cells ("Not started") and their HMAC wording are stale.
- The three older audit notes are dated at their migration level (0001 to 0014 for the paths audit) and are kept as historical evidence. Their successor is `schema-security-audit-0218.md` (27 Dec 2026, pinned to migration 0218), which lists what it could not run. The audit is current only to the delta log (`schema-security-audit-deltas.md`).
- Writer authentication of Record events was an open point at writing (ruling A40); its current state is not recorded in these notes.

## Blockers and constraints
- Notes are not authority. Migrations are forward-only and never edited after merge. Migration and key paths are Tier 1 (AGENTS section 11).

## What it needs
- A reviewed delta entry for every migration after 0218 that changes a role, a grant, row-security state or a SECURITY DEFINER function ([`migration-review-checklist.md`](migration-review-checklist.md)); the audit is regenerated at a new pin when the log is long.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Database tests | Enforce the two lists | [`../../services/core/platform/db`](../../services/core/platform/db) |
| Migrations | What the notes audit | [`../../services/core/migrations/README.md`](../../services/core/migrations/README.md) |
| Record | Chain and reconstruction | [`../../services/core/record`](../../services/core/record) |
| Docs overview | Parent | [`../README.md`](../README.md) |

## How to run its tests
No test command found in this folder. The tests the notes name run with `cd services/core && go test ./platform/db` (they need a Postgres test container; not run here).

## Sources and gaps
- Read: the opening lines and headings of the three notes, the test file names, tasks.csv.
- Not read: every table row; not verified against current migrations.
