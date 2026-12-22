# Data processing agreement: template outline

**DRAFT FOR COUNSEL. NOT LEGAL ADVICE. NOT FOR SIGNATURE.**

Date: 2026-12-22 · Status: a plain-language outline that lists what the agreement must cover and the facts about Noema that fill it · Task: GOV-41 (P11) · Builds on: GOV-25, SoT §50.1, §50.2, §50.4, OD-08, PERD R-18

This outline makes no claim that Noema or any party complies with any law, standard or certification. SoT §50.2 lists the regimes Noema is designed for and says applicability depends on Noema's role, the sector and current law, and is confirmed with qualified counsel per jurisdiction. Counsel decides which regime applies, which role Noema holds, and the wording. No clause below is final. Where a value is the Founder's, the blank is marked `[FOUNDER VALUE]`; where counsel must write or choose, it is marked `[COUNSEL]`.

Per the Founder's decision of 19 Nov 2026 (A377), a DPA is not a precondition for work with Intron; the Intron DPA follows the commercial agreement. That decision covers Intron for the POC only. For a customer's real data, GOV-25 requires the data schedule and provider due diligence, approved with counsel's review, before any data flows.

## 1. Parties and roles

- Customer (the enterprise): `[COUNSEL: name, address, role]`.
- Noema: `[COUNSEL: legal entity, address, role]`. Whether Noema is a processor, a service provider or another role for each purpose: `[COUNSEL]`.
- Effective date and term: `[FOUNDER VALUE]`. Relationship to the commercial agreement and the order of precedence between them: `[COUNSEL]`.

## 2. What Noema does with data (factual description for the annex)

Noema sits between a source of intent (a customer's message through the customer's app) and the customer's systems. For each request it understands the request, decides whether the action is allowed, executes it only through a qualified connector, reads the result back from the target system, and writes a hash-chained Record of each step (SoT §0.1, §13). The customer's systems remain the system of record. Noema reads data per request for the authenticated customer; it keeps no standing bulk feed (SoT §39). Account numbers are masked to the last four digits on every surface. Model providers receive masked text through the model service only; the core holds no model SDK (INV-29).

Purposes: `[COUNSEL: list from the pilot's workflow; the workflow is chosen with the customer]`.

## 3. Data covered

| Item | Source of the fact | Entry |
|---|---|---|
| Categories of data subjects | The pilot's workflow | `[COUNSEL]` |
| Categories of personal data | The pilot's pack and connector | `[COUNSEL]`. The classes Noema stores are in `data-classes-and-retention.md` |
| Special categories | The pilot's workflow | `[COUNSEL]` |
| Retention and deletion | `data-classes-and-retention.md` | `[FOUNDER VALUE]` per class |
| Training of models | SoT §50.1: no customer data is used to train models without a written agreement and consent | State "none" unless the Founder decides otherwise in writing: `[FOUNDER VALUE]` |

## 4. Noema's undertakings, to be worded by counsel

1. Process only on the customer's documented instructions (the connector and policy configuration the customer approves). `[COUNSEL]`
2. Confidentiality of personnel and agents with access. `[COUNSEL]`
3. Security measures: Annex II below. `[COUNSEL]`
4. Subprocessors: the customer-approved list, `subprocessors.md`; the notice period before a change and the customer's right to object: `[FOUNDER VALUE]`; wording `[COUNSEL]`.
5. International transfers and region: the region per class, `[FOUNDER VALUE]`; the mechanism `[COUNSEL]`. The SoT lists the Nigeria Data Protection Act 2023 with the GAID 2025 directive, EU and UK GDPR, and others as regimes Noema designs for (SoT §50.2); which apply is for counsel.
6. Help with data-subject requests. Open design question: **the Record is append-only, so erasure cannot delete a stored event** (`data-classes-and-retention.md`, section 4, item 2). The clause must wait for the Founder's decision on that. `[COUNSEL]`
7. Personal-data incident notice: to whom, within what time, with what content. Period `[FOUNDER VALUE]`; named incident owner `[FOUNDER VALUE]` (GOV-25 field).
8. Return or deletion at the end of the agreement, and the time it takes: `[FOUNDER VALUE]`.
9. Audit and information rights: what Noema provides (the Record, reconstruction, the evidence panel) and what the customer may inspect. `[COUNSEL]`
10. Assistance with the customer's own impact assessments and regulatory duties, including any duty tied to automated decisions or AI oversight. SoT §50.2 says Noema supplies logging, human-oversight hooks and traceability for a customer's own high-risk uses and assesses its own role per deployment. `[COUNSEL]`
11. Liability, indemnity, insurance: in the commercial agreement. `[COUNSEL]`

## Annex I: processing details

Subject matter, duration, nature, purpose, data types, data subjects, region: from sections 2 and 3 once the pilot is chosen. `[COUNSEL]`

## Annex II: security measures, as built and as open

Counsel needs a true list. Fill it from these sources on the day of signing, never from this outline:

- The SoT's security architecture (§47) and the PERD's security requirements (§41), as the **target**.
- What is built, from the repository on that day: tenant isolation tested in the database, per-power database roles, the append-only Record, file-mounted secrets with a mode check, masking, the model service's separation from core credentials. Verify each against the code and its tests; do not copy a claim from a README.
- What is open, from the debt register (`docs/poc/execution/debt.md`, docs repository): list every open security debt (the DEBT entries marked Tier 0 or Tier 1 and Open) so the annex does not overstate.
- What is not yet done and must be: the independent penetration test and the security assessment (go-live checklist item 1, `go-live-checklist.md`), and any certification. **No certification is claimed.** SoT §50.3 lists SOC 2 Type I, SOC 2 Type II, ISO/IEC 27001 and 42001 as a roadmap [TARGET], not as achieved.

## Annex III: approved subprocessors

Copy `subprocessors.md` section 1 with each party's accepted terms, region and the customer's approval. Today no party other than Intron has an accepted term, and Intron's covers the POC only.

## Annex IV: signatures

`[COUNSEL]`

## Notes for whoever hands this to counsel

- Send `data-classes-and-retention.md`, `subprocessors.md`, `model-provider-data-terms.md` and this outline together.
- Do not send internal strategy, benchmark details or held-out material in any document meant for an external party (AGENTS §11, docs repository).
- Never describe Noema as certified or compliant, in this document or in a cover note.
