# Model-provider data terms (PRE-04)

Date: 2026-12-22 · Status: DRAFT table for the Founder; nothing here is a provider's commitment · Task: GOV-41 (P11) · Builds on: PRE-04, PERD R-18, OD-P-89, BD-16, INV-29

PRE-04 (plan row, status Ready) asks the Founder to request provider accounts and each provider's data-retention terms, and to write down who holds which key. No provider's written terms are in the repository, so every cell below says "not received" unless a source is named. A provider's marketing page or an adapter author's note is not a commitment.

**Rule (PERD R-18):** no customer or partner data goes to a provider until the Founder has committed that provider's terms as approved (AGENTS §2, item 3). Synthetic data only until then (AGENTS §10). **No number from a provider's page is copied here** (AGENT-18); the Founder fills each blank from the provider's own signed or published terms and records the source.

## 1. The table

| Provider | Used for | In the repository | Terms received | Retention | Used for training | Region | Deletion | Incident notice | DPA | Key holder | Founder acceptance |
|---|---|---|---|---|---|---|---|---|---|---|---|
| OpenAI (GPT, Responses, Decisions API) | Text and decision models | `providers/llm/openai_chat.py`, `openai_responses.py`, `openai_decisions.py` | Not received | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | None |
| Anthropic (Claude) | Text model | `providers/llm/anthropic_messages.py` | Not received | same | same | same | same | same | same | same | None |
| Google (Gemini) | Text model | `providers/llm/gemini_generate.py` | Not received | same | same | same | same | same | same | same | None |
| Intron (Sahara v2.5) | Speech to text, text to speech | `providers/speech/intron_*.py` | Intron's email of 18 Nov 2026, as the Founder states it (A377); the email is **not stored in the repository** | Zero by default, configurable upward (Intron's statement) | No training on customer audio or transcripts (Intron's statement) | AWS Ireland (Intron's 13 Nov email, as OD-P-89 records it) | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` | Signed with the commercial agreement (Intron's statement) | `[FOUNDER VALUE]` (key name undecided, `docs/vendors/README.md`) | **Yes, for the POC only** (A377; OD-P-89 CLOSED). Not verified by Noema |
| Aethex AI, Indigenius, N-ATLAS | Nigerian-language speech | Refusing scaffolds only | Not requested | n/a | n/a | n/a | n/a | n/a | n/a | n/a | None; no data flows |

Intron's certifications are Intron's own statements. Noema claims none of them and this document makes no compliance claim.

## 2. What the repository already says about each provider's data handling

These are notes by the people who wrote the adapters, from vendor documentation they read. They are leads for the Founder's request, not terms.

- **OpenAI Decisions API.** The harness README ("Data handling (PERD R-18)", `services/model/noema_model/harness/README.md`) records that the vendor's data-controls page lists this endpoint as not used for training, that abuse-monitoring logs are kept for a default period, that zero retention is available to approved customers with limitations, and that residency options exist. It also records that "Private Retention" eligibility was "pending confirmation". Re-read the vendor's current page before relying on any of it.
- **OpenAI Responses adapter** sends `store: false` so the response is not stored by the API (`openai_responses.py`, line 45). That is a request setting; it is not a contract term.
- **Google.** The vendor register notes that free-tier inputs may be used by the vendor, so synthetic data only on a free tier and a DPA on a paid tier.
- **Anthropic.** The vendor register lists retention, region and DPA to confirm. Nothing else is recorded.

## 3. Questions to put to every provider, in writing

1. How long is each of these kept, and who can read them: the request, the response, abuse-monitoring copies, logs?
2. Is zero retention available, on what condition, and is it in the contract?
3. Is customer content used to train or evaluate any model? Under what setting is that off?
4. Where is it processed and stored, and can the region be fixed per customer?
5. Who are the provider's own subprocessors, and how is a change announced?
6. How is a deletion request made, and how long does it take?
7. How and when does the provider notify an incident?
8. Which model versions are dated and fixed, how long does a fixed version stay available, and how much notice is given before it is retired or changed? (This decides whether `model-pinning.md` can be followed.)
9. Is a data processing agreement available, and is it signed before data flows?
10. Which key or account holds the access, and who at Noema holds it?

## 4. What to do with the answers

1. The Founder stores each provider's written terms outside the repository (they may name a customer) and commits a short acceptance record per provider: date, owner, the terms' source, the data classes allowed, and the tenants allowed. That is the form of DEC-2026-11-19 for Intron.
2. The provider's row in `subprocessors.md` changes its status in the same step.
3. Until then the provider stays synthetic-only.

## Sources

`docs/vendors/README.md`, `docs/open-decisions.md` (OD-P-89), `docs/decisions/DEC-2026-11-19-founder-intron-data-terms-a377-a379.md`, `docs/poc/execution/tasks.csv` row PRE-04 (all in the `docs` repository); PERD R-18; `services/model/noema_model/harness/README.md`; `services/model/noema_model/providers/llm/openai_responses.py`.
