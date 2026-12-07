# contracts/schemas

Date: 2026-12-06 · Status: the schema files of the contract set, built; includes the table of how pack schemas cover SoT 15.1

## What this is for

One JSON Schema (draft 2020-12) file per object that crosses a boundary in Noema: API bodies, Record events, decision records, packs, benchmark documents and so on. Every service validates against these files and generates its types from them. This README states the conventions the files follow and holds the table that shows which SoT 15.1 minimum properties the pack schemas carry and which are still gaps.

## Tasks and requirements

- CON-01 – Draft JSON Schemas for every PERD §39 and SoT §43 object, each with positive and negative fixtures – tasks.csv says Done
- CON-06 – Distinct enum types per field in /contracts, with negative contract tests – tasks.csv says Done
- CON-03 – Codegen to Go and Pydantic – tasks.csv says Done
- PCK-01, PCK-02 – the pack schema `pack.v1.json` is what the reference pack and packcheck validate against – tasks.csv says Done for both
- Requirements cited: REQ-API-001, REQ-API-002 (CON-01, CON-06); SoT §15.1 (the taxonomy minimums in the table below); OD-P-10 (a value list is its own named type); DEC-2026-10-16 money-and-value-lists M1 to M4.

## What is done

- The schema files exist as `<name>.v<major>.json`, each with a row in [../INVENTORY.md](../INVENTORY.md) and fixtures in [../fixtures](../fixtures/README.md).
- The coverage table below is checked by `packs/tests/test_taxonomy_coverage.py`: a `covered` row names paths that resolve through `properties` in the named schema, a `gap` row names none, and the counts in the sentence above the table must match the rows.

## What is not done

- Five of the 40 SoT 15.1 minimum properties are gaps, open decisions and not silently dropped (AGENT-02): urgency, model and prompt version, fraud and risk signals, consent, acceptable uncertainty (see the table below).
- Later contract versions are tracked in [../README.md](../README.md); CON-10 part 1 is not finished (tasks.csv says In progress).

## Blockers and constraints

- `/contracts/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11). A change needs both Founders and follows AGENT-15.
- Hand-written Go or Python contract types are not allowed; types are generated.
- No industry or country terms in a contract (INV-14, AGENT-04).

## What it needs

- Founder decisions on the five gap rows before a schema field is added for them.
- Founder approval and a migration note for every schema change.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| contracts | parent, with the dated change history | [contracts/README.md](../README.md) |
| INVENTORY | one row per schema file | [contracts/INVENTORY.md](../INVENTORY.md) |
| fixtures | valid and invalid examples | [contracts/fixtures/README.md](../fixtures/README.md) |
| coverage test | resolves the table's paths | [packs/tests/test_taxonomy_coverage.py](../../packs/tests/test_taxonomy_coverage.py) |
| contract tests | per-contract unit tests | [tools/contracts](../../tools/contracts) |
| codegen | generates Go, Pydantic and TypeScript types | [tools/codegen/README.md](../../tools/codegen/README.md) |
| Contracts CI | runs `make contracts-validate` | [.github/workflows/contracts.yml](../../.github/workflows/contracts.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../.github/CODEOWNERS) |

## How to run its tests

`python3 -m unittest packs.tests.test_taxonomy_coverage` (the table), and `make contracts-validate` from the repository root for every schema and fixture (the command `contracts.yml` runs).

## Conventions and the pack coverage table (kept from the earlier README)

JSON Schema 2020-12, one file per object, `<name>.v1.json`. `$id` is `https://contracts.noema.invalid/<name>.v1.json` (a reserved, never-resolvable host), and `$ref` uses the same base. The row for each file is in [`../INVENTORY.md`](../INVENTORY.md).

Conventions:

- Every object type states `additionalProperties`; it is `false` wherever the source says unknown fields are rejected.
- IDs are `<prefix>_<body>` (PERD §32.3). The wire pattern accepts 2 to 32 alphanumerics so the SoT examples and ULIDs both validate.
- Money is an integer in minor units, bounded 0 to 9007199254740991, never `number` (DEC-2026-10-16 money-and-value-lists M1 to M4). Ratios and confidences are `number`, and are not money.
- A value list is its own named type in `enums.v1.json`. Never reuse a list for a field it does not belong to (OD-P-10).
- Hand-written Go or Python contract types are not allowed. Codegen arrives with CON-03.

Run: `make contracts-validate`. A document written with a decimal point or exponent is never an `integer`, so `2000000.0` and `2e6` are rejected for a money field.

## Pack schema coverage of SoT 15.1 (T2)

SoT 15.1 lists the minimum properties each taxonomy must be able to express, and says a vertical may add fields but never remove these. The table below maps each one to the schema field that carries it. `covered` rows name a path that `packs/tests/test_taxonomy_coverage.py` resolves in the schemas; `gap` rows have none and are open decisions (AGENT-02), not silently dropped. Several properties live in runtime objects (Intent Object, Decision Record, Outcome Verdict) rather than in the pack, because they hold per-request values the pack cannot.

Result: Intent 9 of 11 covered, Trust 16 of 18, Outcome 10 of 11. Five gaps: urgency, model and prompt version, fraud and risk signals, consent, acceptable uncertainty.

| Taxonomy | Minimum property | Status | Carried by | Note |
|---|---|---|---|---|
| Intent | Actor | covered | `intent-object#/principal` | The authenticated principal; never taken from text (INV-12) |
| Intent | Desired outcome | covered | `intent-object#/desired_outcome_refs`, `intent-node#/outcome_definitions` |  |
| Intent | Objects and entities involved | covered | `intent-node#/slots`, `intent-object#/slots` | Slots are typed Resource, Party, Quantity, TimeRef or Reference (SoT 15.2) |
| Intent | Constraints | covered | `intent-node#/slots` | Carried as typed, optionally required slots; there is no separate constraint field |
| Intent | Temporal meaning | covered | `intent-node#/slots` | A `TimeRef` slot, resolved by the deterministic lexicon |
| Intent | Evidence the requester supplied | covered | `evidence-item#/authority_class` | Recorded as `customer_assertion` evidence with authority NONE (PERD 21.4) |
| Intent | Urgency | gap | — | No field in the Intent Object or the intent node. Open decision |
| Intent | Authorisation context | covered | `intent-object#/principal` | `principal_type`, `authn_ref`, `asserted_by` |
| Intent | Ambiguity | covered | `intent-object#/ambiguity_flags`, `intent-node#/disambiguation` |  |
| Intent | Provenance: source and modality | covered | `intent-object#/source` | `mode`, `channel`, `locale_detected`, `asr_confidence`, `raw_ref` |
| Intent | Provenance: model and prompt version | gap | — | Not a field of the Intent Object; `canonical-input#/voice/model_version` is the speech model only. Open decision |
| Trust | Identity | covered | `intent-object#/principal` |  |
| Trust | Authentication state | covered | `decision-record#/authority` | `authority.technical` |
| Trust | Authority | covered | `trust-profile#/authority` |  |
| Trust | Resource ownership | covered | `trust-profile#/authority` | `principal_must_own` |
| Trust | Business role | covered | `trust-profile#/authority` | `roles_allowed` |
| Trust | Policy eligibility | covered | `policy-rule#/condition`, `decision-record#/authority` | `authority.policy` |
| Trust | Action risk | covered | `trust-profile#/risk_class`, `capability-descriptor#/consequence_profile` |  |
| Trust | Regulatory constraints | covered | `trust-profile#/clocks`, `policy-rule#/class` | Clocks as data; class `REGULATORY` |
| Trust | Required evidence | covered | `trust-profile#/evidence_required` |  |
| Trust | Required confirmation | covered | `trust-profile#/approvals` |  |
| Trust | Segregation-of-duties requirements | covered | `trust-profile#/approvals`, `confirmation-request#/approver_requirement` | `MAKER_CHECKER` |
| Trust | Fraud and risk signals | gap | — | SoT: 'where relevant'. No field; the POC pack uses none. Open decision |
| Trust | Data sensitivity | covered | `trust-profile#/data_sensitivity`, `evidence-source#/sensitivity` |  |
| Trust | Consent | gap | — | SoT: 'where the domain requires it'. No field; the POC pack needs none. Open decision |
| Trust | Policy version | covered | `decision-record#/policy_version` |  |
| Trust | Temporal validity | covered | `decision-grant#/expires_at`, `decision-grant#/not_before` | Grants carry the validity window |
| Trust | Tenant boundary | covered | `intent-object#/tenant_id`, `decision-record#/tenant_id` | `tenant_id` on every runtime object; a pack is tenant-neutral |
| Trust | Maximum acceptable evidence age | covered | `trust-profile#/max_evidence_age_seconds`, `evidence-source#/freshness_sla_seconds` | The stricter wins (INV-23) |
| Outcome | Expected outcome | covered | `capability-descriptor#/expected_outcome`, `outcome-definition#/outcome_id` |  |
| Outcome | Authoritative source | covered | `outcome-definition#/verification_sources`, `evidence-source#/authoritative_for` |  |
| Outcome | Observed state | covered | `outcome-verdict#/evidence_reads` |  |
| Outcome | Verification evidence | covered | `outcome-verdict#/evidence_reads` |  |
| Outcome | Verification timestamp | covered | `outcome-verdict#/verified_at` |  |
| Outcome | Terminal and non-terminal states | covered | `outcome-definition#/terminal_states`, `outcome-definition#/intermediate_states` |  |
| Outcome | Outcome confidence derived from evidence | covered | `outcome-verdict#/predicate_result`, `outcome-verdict#/verdict` | A predicate result and a verdict; no numeric confidence, by design |
| Outcome | Reconciliation state | covered | `context-snapshot#/reconciliation` |  |
| Outcome | Recovery and compensation state | covered | `outcome-definition#/compensation`, `capability-descriptor#/recovery`, `recovery-request#/reason` |  |
| Outcome | Acceptable uncertainty | gap | — | Only a settle window; no tolerance field. Open decision |
| Outcome | Escalation outcomes | covered | `action-graph#/nodes`, `recovery-request#/reason` | `escalation_ref` on a graph node |

## Sources and gaps

- Read: the earlier `contracts/schemas/README.md`, `packs/tests/test_taxonomy_coverage.py`, `Makefile` target `contracts-validate`, tasks.csv rows CON-01, CON-03, CON-06, PCK-01, PCK-02.
- `packs/tests/test_taxonomy_coverage.py` reads this README from the heading "Pack schema coverage of SoT 15.1" to the end of the file, so that heading and its table must stay, and this closing section holds no table rows.
- Not recorded: a per-schema description; the row for each file is in INVENTORY.md.
