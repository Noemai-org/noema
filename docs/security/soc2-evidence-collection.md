# SOC 2 evidence collection: a plan to start, claiming nothing

Date: 2026-12-22 · Task: SEC-23 (P12: "SOC 2 Type I evidence collection started") · Status: draft for the Founders. Derived and non-normative.

## What this document is, and is not

- It is a **starting inventory**: for each control family, what Noema already does, where the evidence for it already sits in the repository or in CI, who owns it, and what is missing. It lets the Founders and, later, an auditor see how much of a Type I evidence set can be assembled from what exists.
- The Founder's build report v5.3 is not in the repository; where this file cites it, the citation is to the copy the Founder gave the Integration Owner on 22 December 2026.
- It is **not a claim**. Noema has no SOC 2 report, no attestation, no readiness assessment and no auditor. Nothing here says a control "meets" a criterion; the criteria are applied by an auditor, not by this file. The build report says the same: "No certification is claimed" (report v5.3, Part 4, P12), and SOC 2 Type II and the ISO certifications are listed as not pulled forward (Part 4, last paragraph).
- It **buys and installs nothing**. A compliance tool is a new tool and needs approval first (AGENT-14; report v5.3 P12). Every collection step below is a file in the repository, a CI log or a screenshot-free export that exists today.
- It is **synthetic-environment evidence**. Everything Noema runs today is a proof of concept on synthetic data, locally. A Type I report describes a system's design at a date in an environment that is in scope; the first production shape (a dedicated single-tenant deployment in a customer-approved region, P14, OPS-05) does not exist yet. What can be collected now is design and CI evidence, not operating evidence from production.

## Decisions that are the Founders', not this file's

| Question | Why it matters | Owner |
|---|---|---|
| Which trust-services categories are in scope: Security (the common criteria) only, or also Availability, Confidentiality, Processing Integrity, Privacy | Scope sets the control list and the evidence; this file lists the Security families and marks where the others would add controls | Founders |
| Which system boundary: the core and model services, the operator control plane, the CI pipeline, the deployment host | The boundary decides whether CI and the repository are "in the system" | Founders |
| Whether and when to engage an auditor, and Type I or Type II first | Cost, timing and the point at which evidence must start to be dated | Founders |
| Any evidence-collection tool | A new tool needs an [OPEN] entry and approval (AGENT-14) | Founders |
| Who is the control owner for each family | The plan's roles are named below as proposals | Founders |

## How evidence is collected without a tool

1. **One folder, one index.** Evidence is the repository itself plus dated exports. The index is the table below; each row names a path or a CI workflow. When a control's evidence is a CI run, the evidence is the run URL and the head commit, recorded in the control's status file at the time (never edited later).
2. **Dated snapshots, not claims.** For each family, the owner records, in `status/<task>.md`, the date, the commit, the command run and what it showed. This follows the existing rule that a claim counts only with a check-run link on the pull request at its final head (`status/README.md`, rule 3).
3. **Cadence.** Per change: the PR gates. Nightly: the record verification, the leak scanners, the benchmark nightly. Weekly: the anchor check. Per release candidate: a snapshot of every row below (REL-01).
4. **No secrets, no real data.** An export contains no key, no token and no personal data (AGENTS section 10); the synthetic label stays on every fixture.

## Control families and where the evidence already is

Families are the AICPA Trust Services Criteria common-criteria groups (CC1 to CC9) plus the optional categories (A1, C1, PI1, P). "Owner" names the plan role that would own the control (proposed; the Founders confirm). "Exists" is evidence on `main` at the base of this branch; "Planned" is a task in plan v1.54; "Gap" is something no task or file covers.

| Family | What Noema does | Evidence that exists (path or workflow) | Planned or gap | Proposed owner |
|---|---|---|---|---|
| CC1 Control environment | Roles and an operating contract every agent and person follows; protected paths require both Founders; no one approves their own work | `AGENTS.md`, `CLAUDE.md`, `.github/CODEOWNERS`, `.github/pull_request_template.md` | Gap: no written code of conduct or background-check evidence (company, not repository) | Founders |
| CC2 Communication and information | Status of every task in a file, decisions recorded with date and owner, runbooks | `status/README.md` and the `status/` files; the decision records and runbook scaffolds in the `docs` repository | Planned: OPS-06 (runbooks written against the real system) | Steward, EL |
| CC3 Risk assessment | A threat model, a threat-to-test map, a debt register with owner and removal condition, an open-decisions register | `docs/security/threat-model.md`, `docs/security/threat-to-test-map.md`, `docs/security/data-flow.md`; the debt register (`docs/poc/execution/debt.md`) and `docs/open-decisions.md` in the `docs` repository | Planned: SEC-17 to SEC-23; a periodic review date is not set (Gap) | SR, IO |
| CC4 Monitoring activities | The Record is verified every night and a break stops the tenant; scanners run over logs, traces, API output, explanations and the Record; the main-branch audit | `.github/workflows/record-verify-nightly.yml`, `services/core/cmd/record-verify`, `.github/workflows/sec07-nightly.yml`, `tools/ci/sec07_nightly.py`, `.github/workflows/main-merge-audit.yml`, `.github/workflows/anchor-aws.yml` | Planned: OBS-01, OBS-04 (alerts on the must-be-zero gates). Gap: a human is not yet alerted when a receipt signature fails (DEBT-02) | EL, SR |
| CC5 Control activities | Boundary rules enforced by a lint and proved by canaries; a policy that thresholds live in data, not code | `tools/lint/README.md` (28 rule ids and their canaries), `.github/workflows/arch-lint.yml`, `tools/ci/run_canaries.py` | - | EL |
| CC6 Logical and physical access | Signed session tokens; a role gate on every route; per-power database roles and forced row-level security; a separate operator authority over mutual TLS; secrets only as files with mode and owner checks; least-privilege workflow permissions; no admin credential in a workflow | `services/core/edge/session`, `services/core/platform/db/tenant_isolation_test.go`, `services/core/platform/db/record_paths_test.go`, `services/core/cmd/ops/opslistener`, `services/core/trust/grants/keyfiles`, `tools/ci/check_workflow_permissions.py`, `tools/ci/check_no_admin_in_workflows.py`, `tools/ci/check_checkout_credentials.py`, `tools/ci/check_secret_refs.py` | Planned: PLT-11 (close DEBT-06), SEC-22 (Authenticator), SEC-21 (key custody). Gap: MFA on admin and clearing credentials (DEBT-25, DEBT-50); physical access is the hosting provider's and does not exist yet | EL, SR, IL |
| CC7 System operations | Redaction on every log; the kill switch and scoped brakes; named failure tests; scheduled verification; incident playbook planned | `services/core/platform/redaction`, `services/core/execution/controlplane`, `services/core/cmd/ops` | Planned: PLT-12 (restore and failure tests), OPS-03 (drills), OPS-06 (runbooks). Gap: no incident-response runbook exercised; no vulnerability management process (RR-7 in the threat model) | EL, SR |
| CC8 Change management | Every change by pull request with a trace to a requirement, tiered reviews and one Founder approval; forward-only checksummed migrations; contracts versioned with a codegen diff in CI; a base-branch guard; a regression-link check | `AGENTS.md` section 11, `.github/workflows/pr-base-guard.yml`, `.github/workflows/safeguards.yml`, `.github/workflows/contracts.yml`, `.github/workflows/core-frozen-diff.yml`, `.github/workflows/regression-link.yml`, `tools/ci/check_pr_trace.py`, `services/core/platform/db/db.go` | Planned: REL-01, REL-03 (release candidate and attestation). Gap: migration numbers are not checked for uniqueness (`status/GOV-40.md` item b) | IL, EL |
| CC9 Risk mitigation (including vendors) | Provider data terms asked for before any partner data; a single-provider dependence is refused by design | AGENTS section 6 (providers behind one interface); `services/model/noema_model/providers` | Planned: PRE-04 (provider terms), GOV-25 (partner data schedule and sub-processors). P11 documents (a data-processing agreement template, a sub-processor list) are listed in the report and are not in the repository (Gap) | Founders |
| A1 Availability (optional) | Health and readiness checks; recovery objective for the Record stated with its failure model | `services/core/cmd/core/main.go` (`/healthz`, `/readyz`); report v5.3 P5 | Planned: PLT-12, OBS-05. The recovery time is open (D-19) | EL |
| C1 Confidentiality (optional) | Masking at every outward surface; tenant isolation in the database; no real data in the POC | `services/core/platform/redaction`, `services/core/record/payloadguard`, `services/core/platform/db/tenant_isolation_test.go` | Planned: DATA-01 (retention and deletion). Gap: no deletion job yet | C1, SR |
| PI1 Processing integrity (optional) | One effect per grant, the record first, independent read-back, no HTTP 200 as outcome | `services/core/execution/ledger/spend.go`, `services/core/outcome/verifier`, `services/core/record/chain` | Planned: TST suites; the full adversarial benchmark (F-8) | EL, B |
| P Privacy (optional) | Not addressed in a customer-facing way | - | Gap: no privacy notice, no data-subject process; depends on the first customer's data schedule (GOV-25) | Founders |

## What can be captured now (first collection, no purchase)

For the Security families, one dated snapshot, taken once the owners confirm:

1. The commit, the CI run list for the commit, and the protected-path list (`.github/CODEOWNERS`) at that commit: CC1, CC8.
2. The output of `python3 -I tools/lint/run.py` and `python3 -I tools/lint/run.py --canaries`: CC5.
3. The list of tests named in `docs/security/threat-to-test-map.md` with their last green run on `main`: CC3, CC6, PI1.
4. The nightly record-verification and leak-scan run history and the anchor check history: CC4.
5. The CycloneDX software bill of materials artifact of each image (`safeguards.yml`): CC8, CC9.
6. The pins check, the workflow-permission check and the secret-reference check outputs: CC6, CC8.
7. The debt register and open-decisions register at that commit: CC3.

## Gaps this inventory found

These are controls a Type I scope would expect that no file or task covers today. None is a finding against a criterion; each is a missing piece the Founders may decide to schedule.

| Gap | Where it shows | Proposed owner (Founders confirm) |
|---|---|---|
| No scheduled dependency vulnerability scan (REQ-SEC-007 asks for one) | No scanner in `.github/workflows` or `tools/ci` | IL |
| No exercised incident-response, key-compromise or data-deletion runbook | OPS-06 and SEC-21 are planned; none is written | EL, IO |
| No penetration test booked | Report v5.3 P12 | Founder |
| No data-processing agreement template or sub-processor list in the repository | Report v5.3 P11 | Founders |
| No employee-side controls (onboarding, background checks, security training, device management) | Outside the repository | Founders |
| Physical and environmental controls | Depend on the hosting provider; none exists yet | Founders (OPS-05) |
| A written review date for the threat model and the registers | None set | SR |

## Sequence

1. Founders decide the scope and the boundary (the table near the top). Until then nothing below is scheduled.
2. Owners confirm their rows and record, in their `status/` file, the date and the commit of the first snapshot.
3. The gaps above are filed as tasks or accepted with an owner, through the usual change request (plan section 19).
4. Re-snapshot at each release candidate (REL-01).
5. An auditor, a tool, or a readiness assessment is a separate decision with its own approval; it is not started by this file.
