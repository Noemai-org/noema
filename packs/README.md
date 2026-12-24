# packs

Date: 2026-12-06 · Status: four synthetic packs, the pack checker and the manifest are built; fintech pack v2 (PCK-08) and later pack work are Unassessed in tasks.csv

## What this is for

A pack is the data that tells the core what a particular kind of business needs: its intents, trust profiles, capabilities, outcome definitions, Action Graphs, policies and limits. The core never imports a pack as code; it loads the files as data, checks them against the manifest's SHA-256 pins, and refuses a pack that does not match (SoT §51). This folder holds the fintech pack the proof of concept runs on, three small conformance packs (telecom, insurance, healthcare administration) that prove the core carries no industry terms, the schemas for pack-side files, and the shape tests. All content is SYNTHETIC.

## Tasks and requirements

- PCK-01 – Fintech pack v1 rewritten to SoT §15.3 shapes against the CON-01 pack schema – tasks.csv says Done
- PCK-02 – packcheck validate: schema, references, predicate type-checking, freshness fields, risk class vs consequence – tasks.csv says Done
- PCK-03 – Core contract tests run on all four packs; core lint clean – tasks.csv says Done
- PCK-04 – Action Graph verification – tasks.csv says Done. The section below named "Minimal evidence descriptors (PCK-04)" uses the same ID for the descriptors work; the tasks.csv row for PCK-04 is the Action Graph task, so the earlier README's label may be stale (not recorded which is right)
- PCK-05 – Convergence windows for every reconciled fact pair – tasks.csv says In progress
- PCK-06 – Policy-to-source link – tasks.csv says In progress
- PCK-07, PCK-08, PCK-09 – neutrality guards and pack checker, fintech pack v2, the account pack – tasks.csv says Unassessed
- UND-06 – Lexicon v0 (the lexicons live under `fintech/lexicons`) – tasks.csv says In progress (blocked: true)
- Requirements cited: REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-NFR-005; SoT §15.3, §15.4, §51; INV-14; AGENT-16 (limits are reviewed data).

## What is done

- `fintech_v1.json`, the three packs in `conformance/`, and eight crafted bad packs in `fixtures/bad_packs/` exist.
- `tools/packcheck` validates a pack (`validate`) and the manifest (`manifest`); `make contracts-validate` runs both on the fintech pack.
- The manifest `fintech/manifest.v3.json` pins the files the core loads (version 5 is the shipped version); the sections below describe what it lists and why.
- The shape tests in `packs/tests/` cover pack shapes, the role-to-capability map, input schemas, templates, the taxonomy coverage and the mock-case shape.

## What is not done

- The evidence descriptors for `beneficiary` and `account` are minimal and wait for the signed Tushe worksheet (below). Account state and balance are an open gap (DEBT-12).
- Lexicons and templates are not pinned in the manifest yet (no consumer; stated in the manifest section below).
- The sections dated 24 Oct 2026 below (for example "Status (Session A)" and its open items OD-P-69, OD-P-70) are the earlier README's text and were not re-checked here.
- PCK-05 and PCK-06 are In progress and PCK-07, PCK-08 and PCK-09 are Unassessed in tasks.csv.

## Blockers and constraints

- Packs are data, loaded never imported (SoT §51). Both Founders review changes (`/packs/` in `.github/CODEOWNERS`), and `packs/` is a Tier 1 path for review (AGENTS.md section 11).
- Editing a pinned file means updating its SHA-256 in the manifest in the same pull request. A limit, TTL or threshold is never changed by an agent (REQ-AGT-005, AGENT-16).
- Industry terms live here and nowhere in the core (INV-14, AGENT-04); the core hard-codes no pack identifier.
- Conformance packs are capped (SoT 15.4): at most 3 intent nodes, 1 trust profile, 1 outcome definition, no adapters, no executed capabilities.

## What it needs

- The signed Tushe worksheet, for richer evidence descriptors.
- Founder decisions OD-P-69 and OD-P-70 as the earlier README records them.
- Native-speaker review of lexicon entries (OQ-12, GOV-10) before any is treated as reviewed.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| fintech lexicons | amount, time and recipient-matcher data | [packs/fintech/lexicons/README.md](fintech/lexicons/README.md) |
| pack schemas | manifest and pack-side schemas | [packs/schemas/README.md](schemas/README.md) |
| pack contract | `pack.v1.json` and the coverage table | [contracts/schemas/README.md](../contracts/schemas/README.md) |
| packcheck | validates a pack and the manifest | [tools/packcheck/README.md](../tools/packcheck/README.md) |
| pack loader | the core loads packs through the manifest | [services/core/platform/packload](../services/core/platform/packload) |
| model service compiler | reads lexicons and `understanding` data | [services/model/noema_model/understanding/compiler](../services/model/noema_model/understanding/compiler) |
| bench policies | a bench-only copy of the policy with another version | [benchmark/policies/README.md](../benchmark/policies/README.md) |
| Contracts CI | runs `make contracts-validate`, which runs the pack tests | [.github/workflows/contracts.yml](../.github/workflows/contracts.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../.github/CODEOWNERS) |

## How to run its tests

`python3 -m unittest discover -s packs/tests -p 'test_*.py'`, then `python3 tools/packcheck validate packs/fintech_v1.json` and `python3 tools/packcheck manifest packs/fintech/manifest.v3.json`; `make contracts-validate` runs all three in a virtual environment and is what `contracts.yml` runs.

## Reference (kept from the earlier README)

The four packs are written in the SoT 15.3 shapes against the CON-01 pack schema (`contracts/schemas/pack.v1.json`): `fintech_v1.json` and the three conformance packs in `conformance/` (telecom, insurance, healthcare administration; SoT 15.4 cap: at most 3 intent nodes, 1 trust profile, 1 outcome definition, no adapters, no executed capabilities). PCK-01.

All content is SYNTHETIC. Values the SoT or PERD give are used as given. Where a predicate names a field, the field vocabulary is not yet defined: predicates are parsed by `internal/predicate` (T6.1) and type-checked by `packcheck` (PCK-02), and stay unconfirmed until then.

Packs are loaded as data, never imported as code (SoT §51). The files are `fintech_v1.json`, the three conformance packs in `conformance/`, and the eight crafted bad packs in `fixtures/bad_packs/`. Shape tests: `python -m unittest discover -s packs/tests` (run by `make contracts-validate`).

## Action Graph, packcheck and the predicate language (T2)

- The fintech Action Graph is pack data in `fintech/graph/` (G1 investigate, G2 escalate, G3 complaint; PERD section 24). The pack lists the files in `action_graph_files`.
- `python tools/packcheck validate [--conformance] <pack>` runs every check: schema, references, capabilities (REQ-CAP-001), predicates (parse and type-check against `evidence_descriptors` and `predicate_variables`), graphs (REQ-AG-001), routing (REQ-AG-002) and reason-code namespaces (routing also holds the pack's `handoff_routes`, A531). `fixtures/bad_packs/` holds one patch per failing case; each names the check that must fail.
- The predicate grammar and the shared corpus are in `contracts/predicates/`. The Go evaluator (T6.1) must pass the same corpus.

## Minimal evidence descriptors (PCK-04)

- `beneficiary` and `account` in `fintech_v1.json` have one field each, `id` (a Reference), the descriptor's own id. `beneficiary` is read from `fin.src.beneficiary` (fields `id` and `transaction`) and `account` from `fin.src.customer` (fields `id` and `owner`, ownership only), the sources that cover them (Architect's ruling D6, committed in docs#123); there is no balance or state field because no source covers it (DEBT-12). Both are **minimal; extend when the Tushe worksheet is signed**: the worksheet does not exist yet, so no richer field is invented. A Founder decision of 3 Nov 2026 set the rule: the key is the descriptor id declared in the pack, not an evidence field.
- Why those sources (Architect's ruling D6): `fin.src.beneficiary` is authoritative for `beneficiary_list_and_aliases` and `fin.src.customer` for `customer_identity_and_ownership`, so `beneficiary` and `account` are read from them, ownership only. `core_ledger` is authoritative only for `debit_posted_or_reversed`, so it is not used for either. The account state and balance gap is DEBT-12. The signed worksheet may still change a field name; it does not change which source covers which fact.

## Status (Session A, 24 Oct 2026)

- **Built:** the four packs, the fintech Action Graph and the `packcheck` checks. #59 (open) adds the `understanding` block and `matcher_ref`.
- **Constraints:** packs are data, loaded never imported; both founders review changes; all content is synthetic.
- **Open:** non-author founder review on #59; OD-P-69 (the format of `counterparty_display`); OD-P-70 (the pack directory is mounted read-only in compose, a default waiting for the Founder's "yes").

## Role-to-capability map (noema#341, ruling A3)

`fintech/role_capabilities.json` lists, for each of the four A1 roles, the capabilities the pack permits it. It is derived from `fintech_v1.json` (`capabilities[].authority.roles_allowed`) by `tools/derive_role_capabilities.py` and checked by `packs/tests/test_role_capabilities.py`; never edit it by hand. Three things to know:
- **Prohibited capabilities are in no role.** The pack names `customer` and `ops` in the `roles_allowed` of the eight prohibited capabilities too, but they have no adapter and no callable path (BD-08, REQ-CAP-002), so the map lists them apart under `prohibited`. Reading `roles_allowed` directly would offer them to every arm.
- `customer` and `ops` hold the same twelve capabilities; they differ in scope (an `ops` token acts within its own tenant, REQ-SEC-006), not in capability. `approver` and `audit` hold none: approvers confirm, `audit` reads the Record.
- The role names are the four of A1. The older pack names (`ops_agent`, `viewer`) are mapped by A37 at the benchmark generator only.

## Policy conditions that name a slot

`fin.pol.default.permit_case_writes` has the condition `subject_resource.status == 'RESOLVED'`. `subject_resource` is the **intent slot** of that name (type Resource, kind `fin.transaction`), and a slot's `status` is `RESOLVED`, `UNRESOLVED`, `AMBIGUOUS` or `ABSENT` (`intent-slot.v1`; a slot is RESOLVED only with a resolved reference, INV-06). So the rule permits a case write only against one transaction the person's reference was resolved to; it does not say the payment problem is resolved. The `transaction` descriptor has no `status` field and needs none for this rule.

## Injection patterns (EVD-06 slice 2, ruling A292)

`fintech/context/injection_patterns.v1.json` is the pattern list of the advisory injection detector (REQ-CTX-007): Go RE2 expressions with an id and a note each, SYNTHETIC. The core loads it as data through `services/core/evidence/injection`, which refuses a repeated or unknown member, a pattern that is not RE2 and one that can match the empty string. A match raises `SECURITY_EVENT` of kind `INJECTION_DETECTED`; detection is advisory and never changes evidence, a classification or a decision.

## Voice bench manifest (VOI-19)

`fintech/bench/manifest.proposed.json` is the proposed list of SYNTHETIC utterances of the voice baseline run (`python -m noema_model.voice.baseline_run --manifest=...`; described in `services/model/bench/README.md`). The core does not load it, so the pack manifest does not list it.

## Pack manifest (PCK-02, A333)

`fintech/manifest.v3.json` (schema `schemas/manifest.v2.json`) lists the pack files the core loads, each with its SHA-256 (over the raw bytes), and names the ids the core expects, `fin.map.v1@3` (the evidence mapping, which since version 3 may declare in `target_versions` the source whose payload carries the version token of a write's target and the member that marks the read complete: EXP-01, A556, A706), `fin.recon.rules@1` (the reconciliation rule set) and `fin.ctx.injection_patterns@2` (the injection patterns), each `<id>@<version>` as the file carries it, so the core hard-codes neither (INV-14). It settles EVD-06's hash-pin (A320): the core loads through the manifest and refuses a mismatch (a later pull request); signatures come later. It lists `fintech_v1.json`, `fintech/evidence_mapping/mapping.v1.json` and `fintech/recon_rules/rules.v1.json` and `fintech/context/injection_patterns.v1.json` (ruling A645; the core's injection screen reads it). **The patterns file is required from manifest version 4 and optional below it** (A664, interim, the A579 pattern): a manifest of version 4 or later lists exactly one `injection_patterns` file and names `expected.injection_patterns_id`; an older manifest lists none or one, always with its id; one without it still loads and the core then has no pattern data from that pack, so it builds no screen from it (the injection package has no empty detector and holds no built-in patterns, and the payload reader refuses a read whose screen is missing). The action graphs (A510) and the limits files (A544) are listed too; lexicons and templates are not listed yet (no consumer). **The recipient matcher's data** (`fintech/lexicons/recipient_matcher.json`, kind `recipient_matcher`; A710, A695, OD-P-117) is pinned too and **required from manifest version 5** (none or one below it, never two; the folder also holds the other lexicons, so only a file of the matcher's own name stem is of the kind): the core builds its recipient matcher from the verified bytes (`services/core/evidence/recipientmatch`) and the model service's reference matcher reads the same file; `contracts/fixtures/recipient_match_vectors.json` holds the shared parity vectors. **The shipped manifest is version 5**: version 5 is the first that must list the recipient matcher's data, version 4 the first that must list the patterns, version 3 the first that must list the limits files. **The patterns file is versioned data: when its patterns change, its `version` changes and so does `expected.injection_patterns_id`** (version 2 added the A645 patterns and the assistant-role heading; the Record stores the identity `pack_id@version` with each detection, not the file's hash). Paths are relative to this folder (the pack directory), plain, and never a symlink. `python3 tools/packcheck manifest packs/fintech/manifest.v3.json` (run by `make contracts-validate`) fails when a listed file's SHA-256 differs or the file is missing, when a `*.json` file of a listed kind is not listed, when an id the manifest names is not the id in the file (or the mapping names another rule set), or when a path escapes the pack directory. **Editing a listed file means updating its SHA-256 in the manifest in the same pull request** (`sha256sum <file>`).

**Action graphs (A510, manifest version 2).** Each action graph the pack file names in `action_graph_files` (`fintech/graph/g1_investigate.json`, `g2_escalate.json`, `g3_complaint.json`) is listed with kind `action_graph` and its SHA-256, one entry each, so the Planner reads only a graph the core has verified: the pinned graphs are exactly the ones the pack names (a graph named and not pinned, or pinned and not named, or an unlisted `*.json` in `fintech/graph/`, is refused by `tools/packcheck manifest` and by the loader), and a pack that names none pins none. The manifest schema is pack data, not a contract (`packs/schemas/`, not `contracts/`): the change is additive, so it stays `manifest.v1`, and the document's `version` went 1 to 2. After any edit to a graph run `sha256sum fintech/graph/<file>` and update its entry in the same pull request.

**Limits files (A544, interim, manifest version 3).** Every file of `fintech/limits/` (`execution_limits.json`, `masking_limits.json`, `session_limits.json`, `trust_limits.json`) is listed with kind `limits` and its SHA-256: a limit is data a Founder reviews (AGENT-16), so a byte changed after CI refuses the pack, and a limits file nobody pinned refuses it too. `Pack.Limits` returns the verified bytes by pinned path; the core names no file. `trust_limits.json` carries the Reconciler and Clocks routing (contracts/README.md, `trust-limits.v2`, now `trust-limits.v3`); `tools/packcheck` checks that every code, capability, event and entity it names is one the pack declares (check `trust_routing`), an anchor's field being a Timestamp field its entity's descriptor declares (A575). `trust_limits.json` also carries `confirmation_ttl_ceiling_ms` (600000, A561). It is `trust-limits.v3` (A803 item 1): it also carries the three required clarification times, `clarification_options_expiry_ms` (600000, ten minutes), `clarification_dormancy_ms` (1800000, thirty minutes) and `clarification_expiry_ms` (259200000, seventy-two hours), the PERD and plan task AMB-05 values; a missing or non-positive one refuses the pack, and the pin of the file is recomputed with `sha256sum` whenever it changes. A manifest of version 3 or later must list the limits files and the loader refuses a pack whose manifest does not (A579); versions 1 and 2 may list none.

**Approval-packet labels (PCK-08, A919, A900; REQ-TRU-015, REQ-UI-001).** `fintech/labels/packet_labels.json` (schema `schemas/packet_labels.v1.json`) holds the plain-language label of every code the approver's packet view shows: each capability and each reason code of the pack, each effect-slot status (`SlotState` of `enums.v2`), each connector tier (A, B, C), each risk signal the pack names (the file's `risk_signal` list is the pack's declaration of them), each actor kind (`ActorKind` of `enums.v2`), and the two next-step texts (`next_step.on_approve`, `on_decline`). The labels come from the pack and never from code (INV-14). `python3 tools/packcheck validate packs/fintech_v1.json` refuses a packet field without a label (check `packet_labels`, naming the family and the code), a label for a code that is not one of the pack's, a label that is empty, over eighty characters, holds a run of five digits, is the code itself or reads as a code, and a pack that has a limits folder and no labels file. The file is SYNTHETIC and, like the templates and lexicons, is not pinned by the manifest in this change (the manifest kind `packet_labels` is its own pull request, because the core's pack loader must learn it); the packet's runtime strings (the derivation parts) are not covered. The longest label is eighty characters and a next-step text three hundred, the numbers of `approval-packet-view.v1` (A947, A955). The risk-signal names and wording are interim (A947) until a decision record adopts them. Locale `en-NG`.

**The texts of a confirmed write (TRU-07, A1967; 2026-12-24).** `schemas/packet_labels.v3.json` is version 2 plus the optional member `confirmed`: for each write that is not governed and that a rule of the pack asks a person about, `on_approve`, `on_decline`, `reason_code` and `connector_tier`, all four required. packcheck refuses an entry for a capability the pack does not declare, a prohibited one or a governed one, a reason code or a tier with no label in the same file, and a text that reads as a code. Without an entry the core has no packet to show, so it refuses the approval and writes nothing. A 2.0 file stays valid; no pack holds the member yet. SYNTHETIC example: `"confirmed": {"syn.cap.log_reference": {"on_approve": "The reference is recorded", "on_decline": "Nothing is recorded", "reason_code": "syn.reason.needs_confirmation", "connector_tier": "B"}}`.

## Governed-write limits: the Founder's values (PCK-08, ruling A873)

`fintech/limits/governed_write_limits.json` (schema `schemas/governed_write_limits.v1.json`, pack data, kind `limits`, pinned in the manifest like every file of the folder) holds the Founder's synthetic starting values for the governed writes: 3 remedies and 5,000,000 naira a day per principal; 50,000,000 naira a day per tenant; a revocability window of 30 minutes; a late-arrival watch of 72 hours; an approver step-up age (`approver_step_up_max_age_ms`) of 5 minutes; a contact cooling-off of 24 hours; CONFIRM strictly above 1,000,000 naira, the approver's approval valid 15 minutes (`approval_validity_ms`; the customer confirmation ceiling `confirmation_ttl_ceiling_ms` stays 10 minutes in `trust_limits.json`, A895); and a residual-risk envelope of 5,000,000 naira of open exposure per tenant. **Owner Founder, `values_version` 1, label SYNTHETIC.** The numbers live here and nowhere in code (AGENT-16); an agent never changes one (REQ-AGT-005). A change is a new `values_version`, approved by the Founder, with the manifest pin recomputed (`sha256sum`) in the same pull request. Money is integer minor units plus a currency (so 5,000,000 naira is `500000000` kobo); `confirm_strictly_above` names its comparison, so exactly 1,000,000 naira is autonomous and anything above it needs a CONFIRM (annex section 8). `tools/packcheck` validates the file against its schema in every run (`check_governed_write_limits`). No core code reads the file yet: the policy engine (TRU-16) is its consumer.

## Governed writes: the slot family and the target reference (EXE-14, SR's note on noema#1472)

A governed write is a capability whose descriptor declares `governed_write.slot_key` with a `family` and a `subject` (`pack.v2`; the `subject` names the parameter that holds the original the write acts on). The core forms the **slot key** as `<family>:<target reference>`, where the family is the pack's declaration and the target reference is the reference the step resolved (`slotkey.Derive`); no request member, capability id or epoch reaches it. Two writes that must not both happen to the same original, such as two remedies that can correct the same payment, are kept apart only if they get the same key. So a pack author must give capabilities that can correct the same original **the same family and the same target reference**. Sharing a family while targeting different references gives two keys, and the second write is not seen as a repeat of the first. A governed capability with no family is refused when the core is wired. The epoch starts at 1 and a released slot fails closed until the recovery path sets a later one; a pack does not declare it. Example of a declaration (from the synthetic `gwsyn` pack, noema#1353): `"slot_key": {"family": "gwsyn.slot.entry_remedy", "subject": "original_ref"}`.

## The `tel` re-credit conformance test (TST-07, SoT 15.4 v1.13)

`conformance/conformance_telecom.json` declares the one executable capability a conformance pack may have, `tel.cap.recredit_bundle` (a quantity in gigabytes; input schema `schemas/tel/recredit_bundle.v1.json`). `packcheck validate --conformance` allows it only there, once, as a non-monetary write. It is for the CI conformance profile only; nothing in the pack format states a profile, so no runtime list may name this pack. `telecom/conformance/recredit_cases.v1.json` holds the DUP, UNKNOWN and CONC cases as `action-connector.v1` messages, with the fault names of the annex `governed-writes-tests.md`. They are data: **no runner exists and no target has run them** (`mock_record`, ENV-25, is not built). The capability has no `governed_write` and no `adapter_binding` yet: `pack.v1` takes `capability-descriptor.v2`, which refuses both. All values are SYNTHETIC. Tests: `tests/test_tel_conformance.py`.

## Sources and gaps

- Read: the earlier `packs/README.md`, `packs/tests/test_pack_shapes.py`, `Makefile` target `contracts-validate`, `.github/CODEOWNERS`, tasks.csv rows PCK-01 to PCK-09 and UND-06.
- `packs/tests/test_pack_shapes.py` reads this README and pins four things: the phrase "minimal; extend when the Tushe worksheet is signed", the absence of an earlier sentence that said no descriptor used those two sources, and the presence of `fin.src.beneficiary`, `fin.src.customer`, `beneficiary_list_and_aliases` and `customer_identity_and_ownership`. All are kept.
- Not recorded: which PCK task ID the descriptors work belongs to (see above); whether #59 and OD-P-69 and OD-P-70 are still open.
