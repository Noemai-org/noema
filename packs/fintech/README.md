# packs/fintech

Date: 2026-12-06 · Status: the supporting files of the fintech domain pack (data only, no code); the pack file itself is `packs/fintech_v1.json`

## What this is for
The fintech pack tells the core, as data, what a payment-exception investigation is: its intents, capabilities, trust profile, outcomes and rules. The main pack file is [`../fintech_v1.json`](../fintech_v1.json). This folder holds the parts that were split out of it: the Action Graph, the reconciliation rules, the limits, the evidence mapping, the injection patterns, the lexicons, the templates and the routing table. The core loads them through the manifest, never as code (SoT 51). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md). All content is SYNTHETIC.

## Tasks and requirements
- PCK-01 – Fintech pack v1 rewritten to SoT 15.3 shapes – Done (tasks.csv)
- PCK-02 – packcheck validate – Done (tasks.csv); the manifest (A333) is its work
- PCK-04 – Action Graph verification – Done (tasks.csv)
- PCK-03 – Core contract tests run on all four packs – Done (tasks.csv)
- PCK-05 – Convergence windows declared for every reconciled fact pair in `recon_rules/` – Backlog (tasks.csv; see Sources and gaps)
- PCK-09 – tasks.csv says "acct pack v1", Unassessed; `status/PCK-09.md` and `routing/README.md` use the ID for the priority routing table. The two disagree.
- REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-NFR-005 (the old README), REQ-AMB-002, REQ-AMB-003, REQ-INT-003 (`understanding.md`), REQ-CTX-007 (`context/`), REQ-VER-002 (outcomes).

## What is done
- The pack, its manifest (`manifest.v3.json`, version 5, every loaded file pinned by SHA-256) and the files in the sub-folders listed under Works with.
- `understanding.md` explains the pack's `understanding` block (ranking weights, flags, locales); `role_capabilities.json` is derived from the pack by `tools/derive_role_capabilities.py` and must not be hand-edited ([`../README.md`](../README.md)).
- `python3 tools/packcheck validate packs/fintech_v1.json` and `packcheck manifest packs/fintech/manifest.v3.json` are run by `make contracts-validate`.

## What is not done
- Six sub-folders hold only a README and no data: `trust/`, `intents/`, `outcomes/`, `capabilities/`, `evidence_sources/`, `benchmark_seeds/`. Their content is still inside `fintech_v1.json`.
- Locale files for `pcm`, `yo`, `ha`, `ig` templates and lexicons do not exist; native-speaker review is open (OQ-12, GOV-10, EXP-04).
- The manifest does not yet pin lexicons or templates (no consumer, per the manifest note).

## Blockers and constraints
- Packs are data, loaded and never imported (SoT 51); no industry or country terms in the core (INV-14).
- `packs/` is protected: `/packs/` has Founder owners in [`.github/CODEOWNERS`](../../.github/CODEOWNERS). A limit, TTL or provider default is a Founder decision (AGENT-16).
- Editing any pinned file requires updating its SHA-256 in `manifest.v3.json` in the same pull request.

## What it needs
- Native-speaker review of lexicons and templates (OQ-12, GOV-10).
- A Founder yes on provisional values the notes call interim.
- A decision on whether the empty sub-folders are filled or removed.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Pack file | The main pack | [`../fintech_v1.json`](../fintech_v1.json) |
| `graph/` | Action Graph | [`graph/`](graph/README.md) |
| `recon_rules/` | Reconciliation rule set | [`recon_rules/`](recon_rules/README.md) |
| `limits/` | Pinned limits files | [`limits/`](limits/README.md) |
| `evidence_mapping/` | Payload to rows mapping | [`evidence_mapping/`](evidence_mapping/README.md) |
| `context/` | Injection patterns | [`context/`](context/README.md) |
| `lexicons/` | Amount and time lexicons, recipient matcher | [`lexicons/`](lexicons/README.md) |
| `templates/` | Explanation and clarification text | [`templates/`](templates/README.md) |
| `routing/` | No table: the pack has no clock | [`routing/`](routing/README.md) |
| Placeholders | README only | [`trust/`](trust/README.md), [`intents/`](intents/README.md), [`outcomes/`](outcomes/README.md), [`capabilities/`](capabilities/README.md), [`evidence_sources/`](evidence_sources/README.md), [`benchmark_seeds/`](benchmark_seeds/README.md) |
| Loader | Verifies and reads the pack | [`../../services/core/platform/packload`](../../services/core/platform/packload) |
| packcheck | Validates the pack | [`../../tools/packcheck`](../../tools/packcheck) |
| CI | `contracts` workflow | [`../../.github/workflows/contracts.yml`](../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (Makefile). Shape tests alone: `python -m unittest discover -s packs/tests` (from [`../README.md`](../README.md)). Not run in this session.

## Sources and gaps
- Read: the old READMEs of every sub-folder, `understanding.md`, `manifest.v3.json`, `Makefile`, `.github/CODEOWNERS`, `git log`, tasks.csv.
- tasks.csv says PCK-05 is Backlog, but `recon_rules/rules.v1.json` is version 2 with window entries and `git log` has a commit "PCK-05: green". The row may lag the code.
- Not recorded: a task that fills the empty sub-folders.
