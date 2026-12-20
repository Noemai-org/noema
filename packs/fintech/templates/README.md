# packs/fintech/templates

Date: 2026-12-20 · Status: data files for one locale (en-NG) plus its forbidden-claim list, in use

## What this is for
The system explains outcomes and asks clarifying questions using fixed, pre-written sentences instead of free model text. This folder holds those sentences per locale, and a per-locale list of claims an explanation must never make. The explainer fills only whitelisted fact slots into the text, and blocks the explanation if a fact is missing (INV-13). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md). Content is SYNTHETIC and not yet reviewed by a native speaker.

## Tasks and requirements
- EXP-01 – Template-only explanations for the slice (no model yet) – In progress, blocked true (tasks.csv)
- EXP-04 – Register and language: templates in en-NG, pcm, yo, ha and ig – In progress, blocked true (tasks.csv)
- EXP-02 – Explanation facts contract and claim validator – Backlog, blocked true (tasks.csv)
- PCK-02 – packcheck, including template coverage – Done (tasks.csv)
- GOV-10 – Review of lexicon v0 and fallback template drafts in five locales – Backlog, blocked true (tasks.csv)
- AMB-04 – tasks.csv titles it "Key-slot speech confidence" (Backlog); the SLOT question text here cites AMB-04 and ruling A757, so the titles differ.
- REQ-EXP-002, REQ-EXP-003 (tasks.csv); PERD 31.2; rulings A155, A711, A676, A757.

## What is done
- `en-NG.json` (36 keys): `<outcome_id>/<classification>` summaries, the fact-slot sentences and the SLOT question `fin.clarify.when`.
- `en-NG.forbidden.json`: the forbidden-claim regular expressions (Go RE2) for PERD 31.2 check 3, loaded by `explanation.LoadForbidden`.
- `packs/tests/test_templates_en_ng.py` and `explanation/realpack_slots_test.go` check the filled text against the forbidden list and the digit guard.
- Details kept from earlier sessions:

### Format and coverage (PCK-02, decision of 3 Nov 2026)

One JSON file per locale, `packs/fintech/templates/<locale>.json`, for each locale the pack declares in `understanding.locales` (`en-NG`, `pcm`, `yo`, `ha`, `ig`). Each file is an object keyed `<outcome_id>/<classification>` with non-empty text as the value. The keys are every outcome in `outcome_definitions` times every classification the pack's reconciliation rules can produce (`recon_rules/rules.v1.json`: each rule plus the fallback). `python3 tools/packcheck validate --templates-required packs/fintech_v1.json` checks 100% coverage and names each missing locale, key or empty text; mechanism and negative fixtures: `tools/packcheck/test_packcheck.py` (`TemplateCoverage`).

The content is EXP-04's (Core Engineer 2, with native-speaker review). The flag is off in the default run only until EXP-04 delivers; **EXP-04 cannot close until the real pack passes with `--templates-required`**, and it turns the flag on in CI.

### Forbidden-claim lists (Architect decision A3, 8 Nov 2026)

`packs/fintech/templates/<locale>.forbidden.json` is a JSON array of regular expressions (Go RE2 syntax; prefix `(?i)` for case-insensitive), the locale's forbidden claims for PERD 31.2 check 3. It sits next to the templates and is loaded as data (`explanation.LoadForbidden`); a locale with no usable file fails closed. Only `en-NG` exists now; the other four are EXP-04's with native-speaker review. packcheck reads only `<locale>.json`, so these files are not mistaken for locales. A pack's own templates must pass its list (`TestEveryPackTemplatePassesItsOwnForbiddenList`).

### Fact slots (ruling A155; the slot inventory is noema#586; the Founder's approval of the pack edit: 14 Nov 2026, noema#595)

A template may hold `{fact:<kind>}` slots. The renderer fills each from the `value_masked` of the **one KNOWN fact of that kind**; no fact, an INFERRED fact, two facts of one kind, an empty value or a value with a brace blocks the explanation (`ErrSlot`, INV-13): it is never guessed and never retried looser. The en-NG templates hold the kinds the inventory marks **stated** (a PERD or user-story sentence names them), by outcome and in sentence order:

| Outcome | Slots |
|---|---|
| `fin.outcome.exception.status_explained` | `payment.amount`, `account`, `payment.time` |
| `fin.outcome.exception.case_opened`, `case_routed`, `complaint_logged`, `evidence_recorded` | `case.ref` |
| `fin.outcome.debit.reversed_once`, `fin.outcome.charge.refunded_once` | `payment.amount`, `account` (A1641) |
| `fin.outcome.hold.present_once` | `payment.amount`, `account`, `payment.time` (A1641) |

The kinds the inventory marks [REC] (`case.team`, `case.clock`) are not in the pack, and there is no recipient kind (A711, A676: no name leaves the candidates read). The three governed-correction outcomes (reversal, refund, hold) name the transaction they report with the amount and the account (and the time for the hold) from the facts, never from text (A1641, option 1: slots in the template; nothing in the recorder, the judge or the scorer changes). If the facts source cannot supply a slot's fact, the explanation is blocked, never rendered with a null. A `case.ref` fact exists only with an ACHIEVED verdict, so a `case_*` explanation exists only for a verified case. There is no slot-free sentence beside a slotted one: a missing fact blocks the explanation (a degraded answer would be a change to the loader). The text outside the slots states no digit and no name; the filled text passes the forbidden list and the digit guard (`packs/tests/test_templates_en_ng.py`, `explanation/realpack_slots_test.go`). The sentences are not yet reviewed by a native speaker (REQ-EXP-002 dependency, EXP-04).

### SLOT questions (ruling A757, interim; AMB-04)

A key with no slash is the question a slot asks the customer when its value is missing (the slot's `question_key` in `fintech_v1.json`; contract note in `contracts/README.md`). It sits in each locale file beside the summaries, as plain text: one question, no digit, no placeholder, nothing the forbidden-claim list blocks. `en-NG` holds `fin.clarify.when` ("On which day, or at what time, did this happen?"). **The wording is not reviewed by a native speaker (REQ-EXP-002 dependency, EXP-04): it is a draft for review, and `pcm`, `yo`, `ha` and `ig` have no text yet (no wording is invented for them).** The questions for OPTIONS and ATTRIBUTE modes (`fin.clarify.options`, `fin.clarify.by_time` and the other three) have no text yet; they are not part of this change. packcheck counts a slot question with the templates: a missing locale or text is named (`--templates-required`).

## What is not done
- No `pcm`, `yo`, `ha` or `ig` file exists, though the pack declares those locales; EXP-04 owns them with native-speaker review. `packcheck validate --templates-required` is the check that fails until they exist, and EXP-04 cannot close before the real pack passes it.
- The OPTIONS and ATTRIBUTE clarification questions (`fin.clarify.options`, `fin.clarify.by_time` and three more) have no text.
- The en-NG sentences are drafts for review.

## Blockers and constraints
- Packs are data (SoT 51). Protected path: `/packs/` in [`.github/CODEOWNERS`](../../../.github/CODEOWNERS). The manifest (`../manifest.v3.json`) pins `en-NG.json` and `en-NG.forbidden.json` by sha256: a text edit changes the pin in the same change.
- Native-speaker review (REQ-EXP-002 dependency, OQ-12, GOV-10). An INFERRED fact never fills a slot; no recipient name leaves the candidates read (A711, A676).

## What it needs
- Native reviewers; the EXP-04 owner for the other four locales; a decision on turning `--templates-required` on in CI.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Pack file | Declares `understanding.locales` and `question_key` | [`../../fintech_v1.json`](../../fintech_v1.json) |
| Reconciliation rules | Source of the classifications | [`../recon_rules/`](../recon_rules/README.md) |
| Explanation package | Renders and checks templates | [`../../../services/core/explanation`](../../../services/core/explanation/README.md) |
| packcheck | Coverage check | [`../../../tools/packcheck`](../../../tools/packcheck) |
| Pack tests | `test_templates_en_ng.py` | [`../../tests/`](../../tests/README.md) |
| Contracts | Facts and slot notes | [`../../../contracts/README.md`](../../../contracts/README.md) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`python -m unittest discover -s packs/tests` and `make contracts-validate`; the coverage check is `python3 tools/packcheck validate --templates-required packs/fintech_v1.json` (from the old README). Go: `cd services/core && go test ./explanation/...`. Not run in this session.

## Sources and gaps
- Read: the old README (kept in full under What is done), the folder listing, `en-NG.json` key count, tasks.csv, `git log`.
- The old text "Empty: the existing pack is ..." was stale and is removed.
