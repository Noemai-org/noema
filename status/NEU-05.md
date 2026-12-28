# NEU-05 · the explanation facts live with the pack that names them

Date: 2026-12-17 · Owner: C2 (rulings A1385, A1398) · Status: the slot inventory moved to the pack and the core's explanation words reworded; the slot ids themselves, the movement shape and the model pipeline words are not touched (below)

This file records what was done and what was not. It defines no requirement, contract or decision. The inventory it builds on is `status/NEU-01.md` (noema#1518).

## Done

| Where | Change |
|---|---|
| `services/core/explanation/facts-inventory.md` → `packs/fintech/explanation/facts-inventory.md` | **Two pull requests (A1053: a change to a pack may not touch the core; `core-frozen-diff` refused the first, combined head):** noema#1525 adds the document to the pack, unchanged; this stacked one removes the core copy. The inventory names the fintech pack's slot kinds (`payment.amount`, `payment.time`, `account`) and its outcome ids. It is the pack's documentation, so it sits beside `vocabulary.json`. Content unchanged (a `git mv`). Links updated in `services/core/explanation/README.md`, `factsource/README.md` and the `factsource.go` package comment. |
| `factsource/dropped_kind_test.go` | Red first: the test now reads the inventory from the pack and fails while a copy remains in the core's explanation directory. |
| `slots.go` | The slot-grammar example kinds are `item.amount` and `item`; "an end user", not "a customer". |
| `factsource/factsource.go` | Comments say "the amount fact" and "the end user's facts". The quotation of A331 keeps its own words. |
| `factsource/factsource_test.go` | The synthetic source label is `source`, not `ledger`; the opaque `Direction` is `OUTGOING`, not `DEBIT` (the field is never read). |
| `tools/ci/neutrality_baseline.json` | 4,249 findings in 559 files → 4,221 in 557. |

Local: `go test ./explanation/...` of the core module passes; `tools/packcheck` tests (384) and `packs.tests.test_pack_shapes` pass; guard exit 0; guard test exit 0.

## Not done, and why

| What | Where | Why |
|---|---|---|
| The slot ids `payment.amount`, `payment.time`, `account` themselves | `packs/fintech/templates/en-NG.json`, `services/core/explanation/realpack_slots_test.go`, `packs/tests/test_templates_en_ng.py`, `tools/packcheck/test_packcheck.py` | All four are in noema#1516's diff. The ids are the pack's own words (core reads them as data); renaming them is a pack change, held until GW1 merges. The other users (`slots_test.go`, `explanation_test.go`, `explainer_test.go`, `parts_test.go`, `candidate_test.go`) rename with them. |
| The movement shape: `Movement{AccountRef, AmountMinor, Currency, Direction}` and `CaseRow{ExternalAck, OwnerQueue, CommittedBy}` in `factsource.go`, and the payload field names the inventory lists | `factsource.go` | The code reads the candidate's payload by these field names. Reading them through the pack's candidate-feature roles is a code change that follows NEU-03's pack-fed table and noema#1516's pack edits. **Decision needed (Q19):** do the explanation facts read the candidate through the pack's `candidate_features` roles, or stay on the typed movement? Until decided, nothing is invented. |
| `customer` in the A331 quotation | `factsource.go:85` (2 hits) | A quotation of the ruling's own words; reworded text would misquote it. |
| Model pipeline words (held: the recordings are keyed by SHA-256 of the request bytes, A1386) | `services/model/noema_model/understanding/pipeline/catalogue.py` (6 `customer`; line 21 "A number the customer mentions, such as an amount of money."), `steps.py` (4), `templates.py` (6; lines 26-29: "Does the customer explicitly ask for an action to be taken for them (to redo, undo, return, pass on or stop something)?"), `binding.py` (1), `harness/templates.py` (1) | Any edit changes the prompt bytes and so the recorded request hashes. Held until the fin and acct recordings are committed. `customer` is the generic word (SoT BD-02; A1383 classes it N), so these 18 findings are not a vocabulary defect; the examples "an amount of money" and "redo, undo, return" are the words a later pass would look at. Not touched. |

## Question

- **Q19.** The explanation facts' source: the typed `Movement` and `CaseRow` (today), or the pack's candidate roles (QUANTITY_MINOR, UNIT, OCCURRED_AT, CONTAINER_SUFFIX)?

## Pre-work for the next agent

- Exact next step: after GW1 merges, rename the slot ids in the pack, its four tests and the five core tests together (one PR, identifiers only); then Q19.
- Files to read first: `status/NEU-01.md` section 8, `packs/fintech/explanation/facts-inventory.md`.
- Do not touch: the five model pipeline files named above until the recordings are committed.

## Rulings A1415 and A1416 (relayed by the Architect, 17 Dec 2026; not yet committed)

- Q19 (A1415): the explanation facts will read the pack's candidate roles (QUANTITY_MINOR, UNIT, OCCURRED_AT, CONTAINER_SUFFIX). That work does **not** start until GW1, noema#1516 and NEU-03 (noema#1520) have merged. `CaseRow` is not reshaped. Not started.
- Stacking (the Architect's order): noema#1525 merges first, then noema#1523 retargets to `main` (A941). Both are the Founder's to merge. noema#1523's `core-frozen-diff` is red until then because its diff against `main` still includes the pack file of noema#1525 (A1053); `pr-base-guard` is red by design on a stacked pull request.

