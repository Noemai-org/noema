# docs/production

Date: 2026-12-22 · Status: drafts for the Founder and for counsel; Markdown only; no code · Task: GOV-41 (an Integration Owner slice id; it is not a row in `tasks.csv`) · Plan items: P11 (data, legal and provider terms) and P13 (the customer kit) of the production-first build report v5.3

## What this is for

This folder holds the documents a first customer pilot needs next to the code: what data Noema keeps and for how long, who else handles it, what the model providers have agreed, how model versions are pinned, what the customer must build, and what the proof, the service levels and the price look like. Each file is short, dated and written for an engineer or a Founder who has not seen the work before.

**These are drafts. They are not claims.** Read the rules below before using any of them with an outside party.

## The rules every file here follows

1. **No compliance or certification claim.** SoT §50.2 lists the regimes Noema is designed for. SoT §50.3 lists certifications as a roadmap [TARGET]. Nothing here says Noema complies with, or is certified to, anything.
2. **No invented number.** A price, a retention period, a service level, a notice period or a percentage appears only where the SoT, the PERD or the repository gives it, with its source. Where the Founder must choose, the blank reads `[FOUNDER VALUE]`.
3. **Legal text is a draft for counsel.** A file marked DRAFT FOR COUNSEL is not legal advice and is not for signature. A blank for counsel reads `[COUNSEL]`.
4. **Synthetic data only.** Every figure is SYNTHETIC. No real customer, partner or personal data is in this folder (AGENTS §10).
5. **Nothing here defines a requirement.** The SoT, the PERD, the plan and `/contracts` do. If a file here disagrees with them, they win (AGENTS §9).
6. **Not a readiness statement for real data.** Every default and figure named here is a synthetic POC setting, not a production control. Nothing here says Noema may receive real customer data or send it to a model or speech provider: that needs the exact provider terms, region, retention, deletion and incident obligations approved and committed first (PERD R-18, GOV-25). Voice is a demo input channel only, not a product (F-4); no customer-facing text here may offer it.
7. **Defined terms** (Record, Outcome Verdict, Operating mode, Outcome watch and the rest) are in SoT Appendix A in the `docs` repository (`docs/NOEMA_SOURCE_OF_TRUTH.md`).

## What is done (the files)

| File | What it is | Plan item |
|---|---|---|
| [`data-classes-and-retention.md`](data-classes-and-retention.md) | What Noema stores, by class, and the retention rules that exist; the blanks the Founder fills | P11; GOV-25, DATA-01, REQ-DATA-003, OD-08 |
| [`dpa-template-DRAFT-FOR-COUNSEL.md`](dpa-template-DRAFT-FOR-COUNSEL.md) | An outline of a data processing agreement: what it must cover and the facts that fill it | P11; GOV-25 |
| [`subprocessors.md`](subprocessors.md) | Every outside party that could handle customer data, with its data-terms status | P11; PERD R-18, OD-P-89 |
| [`model-provider-data-terms.md`](model-provider-data-terms.md) | The table PRE-04 asks for, with the questions to put to each provider | P11; PRE-04 |
| [`model-pinning.md`](model-pinning.md) | How a model version is pinned and checked today, and what REL-03 still lacks | P11; REL-03, UND-13 |
| [`signed-qualification-records.md`](signed-qualification-records.md) | The unsigned state of qualification records and DEBT-17's removal condition (nothing is built here) | P11; DEBT-17 |
| [`gw1-evidence-bundle.md`](gw1-evidence-bundle.md) | The two-page proof of the GW1 bench result, with n, method and the SoT §38.8 wording | P13 |
| [`integration-guide.md`](integration-guide.md) | The one listener a partner builds, `outcome.updated`, and the contracts it uses | P13; SoT §39 |
| [`sla-and-support-DRAFT.md`](sla-and-support-DRAFT.md) | The structure of a service-level and support agreement; no figure | P13 |
| [`pricing-sketch.md`](pricing-sketch.md) | Pricing per verified outcome as SoT §19.3 decides it; no amount | P13 |
| [`go-live-checklist.md`](go-live-checklist.md) | The go-live checklist and the pilot measures, with owner and evidence location | P13; build report Part 7 |

## What is not done

- No file here is approved by the Founder, reviewed by counsel or accepted by a customer.
- Nothing is built: no retention job, no signing of qualification records, no callback sender, no billing component. Each file says what is missing.
- Real-data retention, regions, hosting, the notice and price figures and every service level are blank.
- `[FOUNDER VALUE]` and `[COUNSEL]` markers must be counted and cleared before any file leaves the company. A `grep -c` for them is the quickest status check.

## Blockers and constraints

- GOV-25 (partner data schedule with counsel, Backlog) and GOV-26 (counsel's review of regulatory wording, Backlog and blocked) gate any outside use of the legal files.
- The build report v5.3 is the Founder's document of 22 Dec 2026 and counts only once the Steward commits it (AGENTS §2, item 3). SoT v1.18 and PERD v1.41 are interim until their pull requests merge.

## What it needs

The Founder's values and decisions (listed in each file's "open" section); counsel's review of the three legal files; the Benchmark Owner to confirm the evidence bundle's figures against the run's artifacts, which were not opened here.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `contracts/` | The integration guide cites its contracts | [contracts/schemas](../../contracts/schemas/README.md) |
| `benchmark/qualification/` | The qualification records and lookup | [README](../../benchmark/qualification/README.md) |
| `services/model/noema_model/providers/` | The provider adapters named in the subprocessor list | [README](../../services/model/noema_model/providers/README.md) |
| `status/GW1.md` | The record of the GW1 run | [GW1.md](../../status/GW1.md) |
| `status/GOV-41.md` | This slice's audit, overlap check, QA and open questions | [GOV-41.md](../../status/GOV-41.md) |

## How to run its tests

There is no code to test. The check is that every path, contract name, task ID, decision ID and pull request a file cites exists. `status/GOV-41.md` records how that was done on 22 Dec 2026 and what each check found.

## Sources and gaps

Read: the Founder's build report v5.3 (Parts 1, 4, 6, 7, 14); SoT v1.18 and PERD v1.41 (docs repository, interim branches); `docs/vendors/README.md`, `docs/open-decisions.md`, `docs/poc/execution/debt.md`, `tasks.csv` and the decision records named in each file; the repository files named in each file. Not read: the run's artifacts (`scorecard.json`, `replay.json`), Intron's email of 18 Nov 2026 (it is not in the repository), any provider's published terms, any real contract.
