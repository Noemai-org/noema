# Subprocessor list

Date: 2026-12-22 · Status: DRAFT for the Founder; the customer-facing version needs counsel (DRAFT FOR COUNSEL) · Task: GOV-41 (P11) · Builds on: SoT §50.4 ("a subprocessor list and data terms"), PERD R-18, OD-P-89, GOV-25

A **subprocessor** here means an outside party that would handle a customer's personal or business data on Noema's behalf. Today no customer data flows to any party in this list: the POC is synthetic only (AGENTS §10). The list is derived from the repository and from the vendor register (`docs/vendors/README.md` in the `docs` repository). It states what each party's data-terms status is. It does not state that any party's terms are acceptable, and it makes no compliance claim.

**The rule that governs it (PERD R-18, vendor register "Rules"):** no customer or partner data goes to a provider whose data terms are not approved. The one approval on record is the Founder's acceptance of Intron's email of 18 Nov 2026 as the POC data terms (A377, OD-P-89 CLOSED). Every other party keeps the rule.

## 1. Parties that can receive data once real data flows

| Party | What it does for Noema | Data it would see | Where it is in the repository | Data-terms status |
|---|---|---|---|---|
| OpenAI | Text model (kinds `openai_chat`, `openai_responses`) and the Decisions API adapter (`openai_decisions`) | Masked customer text and pack context sent by the model service; never core credentials (INV-29) | `services/model/noema_model/providers/llm/` | **Not reviewed.** Vendor register: "not started". Terms to confirm: zero-retention eligibility, processing region, DPA. The Responses adapter sends `store: false` (`openai_responses.py`, line 45) |
| Anthropic | Text model (kind `anthropic_messages`) | As above | same | **Not reviewed.** "not started". Terms to confirm: retention, region, DPA |
| Google | Text model (kind `gemini_generate`) | As above | same | **Not reviewed.** "not started". Register note: free-tier inputs may be used by the vendor, so synthetic data only on a free tier; a DPA on a paid tier |
| Intron | Speech to text and text to speech (Sahara v2.5) | Audio and transcripts, if voice is used | `services/model/noema_model/providers/speech/intron_*.py` | **Accepted by the Founder for the POC** (A377; DEC-2026-11-19-founder-intron-data-terms-a377-a379): Intron's statements are zero retention by default and configurable upward, no training on customer audio or transcripts, processing on AWS in Ireland, and a DPA signed with the commercial agreement. These are Intron's statements, not verified by Noema. The Founder (F-4, 22 Dec 2026) keeps voice in the demo as an input channel and says it is not a product and not sold, so Intron is **not** in a production customer path unless the Founder decides otherwise |
| Production hosting | Runs the core, model service and Postgres | Everything the core stores (see `data-classes-and-retention.md`) | Not in the repository. The first production shape in the build report v5.3 (P14) is a dedicated single-tenant deployment in a customer-approved region | **No provider chosen.** `[FOUNDER VALUE]` |
| Secrets manager | Holds provider keys and signing keys in shared environments | Keys, not customer data | Undecided: OQ-09, task PLT-05 (In progress, blocked); local secrets are file-mounted | **Not chosen.** `[FOUNDER VALUE]` |
| Record-head anchor store | Would hold write-once chain-head anchors (hashes) | Hashes only | `deploy/spike/anchor-store/` is an evaluation spike; SEC-14 (the evaluation) is Done and REC-07 (implementation) is In progress and blocked in `tasks.csv` | **Nothing adopted.** Listed so the list is complete if it is adopted |

## 2. Parties in the code or the register that receive no data

| Party | Why it receives nothing |
|---|---|
| Aethex AI, Indigenius, N-ATLAS | Refusing scaffolds (`providers/speech/scaffolds.py`); they refuse before contacting anything. Vendor register: "not started" |
| Microsoft Foundry, TypeSafe | In the vendor register as "not needed yet"; no adapter exists |
| OpenRouter (optional gateway) | In the vendor register as "not started"; no adapter exists; the register notes it would be an extra processor |
| GitHub (source and CI) | Development infrastructure. Synthetic data only; the CI leak scan and gitleaks guard what is pushed. It is not in a customer's data path |
| Webhook relay host | A test-environment component for the synthetic enterprise (`synthetic/webhook_relay`); never in a production profile (SoT §35.6, DEC-2026-10-16 E5). Host not chosen |
| Apache Fineract (the `vellum` profile target) | A synthetic target that Noema runs itself, unmodified and pinned (A861). It is not a party |
| The customer's own systems | They are the customer's systems of record, reached only through connectors under `adapters/` |

## 3. What a customer-facing list needs and does not have yet

- A written subprocessor list agreed per customer. `[FOUNDER VALUE]`
- The change-notice rule: how many days before adding or replacing a party, and what the customer may do. `[FOUNDER VALUE]`
- For each party in section 1: the data terms the Founder has accepted, the processing region, and the deletion timeline. Only Intron has an acceptance on record, and only for the POC.
- Which model providers a given tenant uses. BD-16 requires that no single provider is a dependency, and the model service holds the provider choice in configuration (`harness/config.py`), pinned per `model-pinning.md`.

## 4. How to keep it true

Whoever adds an adapter, a host or a store updates this file in the same pull request and adds the party's row with its data-terms status, or the pull request is incomplete. A row is never marked "reviewed" from a vendor's marketing page: the Founder commits the acceptance (AGENTS §2, item 3), as DEC-2026-11-19 did for Intron.

## Sources

PERD R-18 (the risk register, PERD §66; the row text is "Provider data terms block partner data"); SoT §50.4; `docs/vendors/README.md`, `docs/open-decisions.md` OD-P-89, DEC-2026-11-19-founder-intron-data-terms-a377-a379 and `docs/poc/execution/tasks.csv` (PLT-05, SEC-14, REC-07) in the `docs` repository; `services/model/noema_model/providers/README.md`, `llm/registry.py`, `speech/registry.py`, `speech/scaffolds.py`; `deploy/spike/anchor-store/README.md`.
