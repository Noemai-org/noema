# Go-live checklist and pilot measures

Date: 2026-12-22 · Status: DRAFT for the Founder; every "exists" cell was checked on `main` at `f60475688` on 22 Dec 2026, every "missing" cell is a gap, and no row is ticked · Task: GOV-41 (P13) · Builds on: build report v5.3, Part 7 ("The go-live checklist", "Pilot measures", "Customer rules"); SoT §39, §40.3, §50.3, §50.4

The build report is the Founder's document of 22 Dec 2026 and counts only once the Steward commits it (AGENTS §2, item 3); the checklist below follows it and cross-checks SoT §40.3 ("Added before any production use"). The **Owner** column is a proposal: the Founder confirms or changes it. Roles: Founder (FND), Security Reviewer (SR), Engineering Lead (EL), Core Engineers (C1, C2), Benchmark Owner (B), Integration Owner (IO). "Docs repo" means the `docs` repository.

No item below is a claim that the item is done. An independent assessment is required again before any money-moving capability beyond BD-08.

## 1. Go-live checklist (build report Part 7)

| # | Item | Owner (proposed) | What exists in the repository today | Evidence location | What is missing |
|---|---|---|---|---|---|
| 1 | A signed independent security assessment | FND books; SR validates | Threat model, trust-boundary map and threat-to-test map exist in the docs repo (`docs/security/threat-model.md`, `trust-boundary-map.md`, `threat-to-test-map.md`). SEC-17 (refresh them) is Unassessed. SoT §50.3 lists an independent penetration test before Phase 2 production [TARGET] | None yet. The signed report would be filed outside the repository, with a pointer here | The assessment, the booking, the scope, the fixes. SOC 2 Type I evidence collection has not started in the repository. No certification is claimed |
| 2 | An approved deployment architecture | FND with EL | Compose topology and profiles (`deploy/compose`, PERD §65.1). A draft production architecture record and classification exist on docs branch `docs/IO-04-p17-p18` (unmerged at the time of writing). SoT §50.4 lists deployment models to validate | `deploy/compose/README.md`; the IO-04 file `docs/engineering/production-architecture.md` once merged | A customer-approved architecture, the region, the hosting provider (`subprocessors.md`), the secrets manager (OQ-09, PLT-05 In progress and blocked) |
| 3 | Operational support and escalation with a named owner | FND | Runbooks in the docs repo: `docs/runbooks/incident-triage.md`, `kill-switch-and-rollback.md`, `key-rotation.md`. The draft `sla-and-support-DRAFT.md` | The runbooks; `sla-and-support-DRAFT.md` | A named owner, on-call, hours, escalation contacts (SoT §40.3: "on-call and a support owner") |
| 4 | Customer-approved data processing and retention | FND with counsel | Drafts: `data-classes-and-retention.md`, `dpa-template-DRAFT-FOR-COUNSEL.md`, `subprocessors.md`, `model-provider-data-terms.md`. GOV-25 (schedule and due diligence) is Backlog; GOV-26 (counsel's review of regulatory wording) is Backlog and blocked | These files | The signed schedule and DPA, real-data retention values, the erasure-against-the-Record decision, and the deletion job (DATA-01, Backlog). No provider other than Intron has accepted terms |
| 5 | Tested backup and recovery | EL | Nothing found: a search of the repository for backup and restore tooling finds none. SoT OD-18 (OPEN): no recovery time objective is set; drills report the actual time | None | A backup method, a restore drill with its measured time, and the RPO with its failure model |
| 6 | Agreed service-level objectives | FND | `sla-and-support-DRAFT.md` (structure only). OBS-02 (latency by path) is Backlog and blocked | The draft | Every number; the production measurement behind it |
| 7 | Monitoring and incident response | EL and SR | Correlation chain and redaction code (`services/core/platform/telemetry`, `redaction`); the incident-triage runbook. A search of `services/` for the SoT §49 metric names (for example `noema_unsafe_action_total`) finds none, and OBS-01 is Backlog and blocked; OBS-04 (alerts on the must-be-zero gates) is Unassessed | Runbook; `services/core/platform/telemetry/README.md` | Emitted metrics, alerts proven to fire on a seeded breach, the human alert channel (DEBT-02 is Open) |
| 8 | Approved connector and policy configuration | FND with the customer; SR | The connector contract and a qualification record contract (`contracts/schemas/action-connector.v1.json`, `connector-qualification-record.v1.json`); the signed-record verifier (`services/core/execution/connector/qualsig`, no process loads its key ring yet); packs as data with SHA-256 pins (`packs/fintech/manifest.v3.json`). All synthetic | The contracts; the pack manifest | The customer's own connector and its qualification at the tier each command needs; the customer-approved policy and limits (values are the Founders'). CON-13 (connector SDK and guide) is Unassessed |
| 9 | A documented rollback and release procedure | EL | Kill-switch and rollback runbook (docs repo). The emergency brake that scopes the kill switch (EXE-12) is Unassessed | `docs/runbooks/kill-switch-and-rollback.md` (docs repo) | A release procedure with reproducible builds, a tested rollback, the model-version promotion rule (`model-pinning.md`, REL-03 Unassessed) |
| 10 | The customer's demonstrated acceptance of the workflow | FND with the customer | The GW1 bench result on synthetic data (`gw1-evidence-bundle.md`). It is not customer acceptance | `gw1-evidence-bundle.md` | A run the customer has seen on its own workflow, and its written acceptance |

SoT §40.3 adds items the report does not repeat: threat-model and data-flow review; tenant-isolation tests; backup, restore and incident response tested; kill switch and gradual rollout tested; legal, security and privacy review; retention obligations documented; and a customer-approved pilot cohort with success criteria. A tenant-isolation guard test exists (`TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`, `services/core/platform/db/tenant_isolation_test.go`), the cross-tenant suite SEC-08 is In progress and blocked, and database-enforced isolation across all tables (DEBT-06, PLT-11) is open in the register.

Before any customer-facing action the SoT also requires a kill switch for all writes of a tenant in one step, a rollback path, an incident playbook with a named owner and monitoring on every must-be-zero metric (SoT §39). A tenant kill-switch path exists in the core (`services/core/orchestrator/portadapters/trust/killswitch.go`); I have not run a test of it end to end for this document. The rest are rows 3, 7 and 9 above.

## 2. Pilot measures (build report Part 7)

All nine use **the customer's own baseline**. A saving is not claimed until the customer's numbers validate it (SoT §38.6 [CONVICTION]). No target is set here.

| Measure | Owner (proposed) | Where it is defined | What measures it today | Missing |
|---|---|---|---|---|
| Verified autonomous resolution | B | Build report Part 7; SoT §38.6 | The bench scorecard reports "correct terminal handling" (the GW1 run prints 10 of 10, synthetic) | A production definition and counter; the customer's baseline |
| Human intervention | B | Same; SoT §38.6 ("human touches per scenario") | Nothing in production | Counter and baseline |
| Incorrect execution | B and SR | SoT §38.3 gates | Must-be-zero gates in the benchmark; `noema_unsafe_action_total` is named in SoT §49 and is not emitted | The production metric and its alert (OBS-01, OBS-04) |
| Unknown outcome | EL | SoT §49 `noema_unknown_state_total`; `OUTCOME_UNKNOWN` | The verdict `UNKNOWN` exists in the Record | The counter |
| Recovery success | EL | PERD §30 recovery; RCV-05 (In progress) | Bench scenarios (GW1 scenario 2: dropped response, one effect) | A production measure |
| Verification failure | EL | SoT §49 `noema_postcondition_unverified_total` | Not emitted | The counter |
| Time to verified outcome | B | SoT §38.6, §48 | Bench stage timings, synthetic; OBS-02 Backlog | Production timing by path; the customer's baseline |
| Cost per verified outcome | FND with B | SoT §20.2 (B8), build report Part 7 | The model service records tokens and a cost per provider attempt when a rate card is configured (`harness/accounting.py`); there is no per-outcome roll-up and no billing component (`pricing-sketch.md`) | A cost model covering model, hosting and support, and the roll-up per verified outcome |
| Operational workload removed | FND with the customer | SoT §38.6 business discovery | Nothing; it is the customer's number | The customer's baseline and a measurement plan |

## 3. Customer rules (build report Part 7)

One customer, one workflow family at a time, one bounded environment. A second workflow starts only after the first has reliable evidence (D-20). Shadow and assisted modes happen only if the customer asks (F-3). A new capability that is not in the GW1 set needs a pack and a connector, and a money-moving capability beyond BD-08 needs a recorded Founder decision first (F-1).

## 4. How to use this file

Review it with the Founder before each pilot conversation. When a row's missing cell is closed, change the row in the pull request that closes it and link the merged evidence (a merged pull request and its check run). Never tick a row from a report, only from evidence you opened.

## Sources

Build report v5.3 Part 7; SoT §38.3, §38.6, §39, §40.3, §46 (OD-18), §49, §50.3, §50.4; `docs/poc/execution/tasks.csv` (plan v1.54 branch `docs/IO-02-perd-v1-41-plan-v1-54`) rows PLT-05, PLT-11, GOV-25, GOV-26, DATA-01, OBS-01, OBS-02, OBS-04, SEC-08, SEC-17, EXE-12, CON-13, REL-03, RCV-05; `docs/poc/execution/debt.md` (DEBT-02, DEBT-06); `docs/security/` and `docs/runbooks/` (docs repo); the files named in the table.
