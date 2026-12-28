# Session 2026-11-29 · BEN-10 (cases) · A796 (C1, interim, relayed): the bench-only policy `fin.pol@3.2`

## Session summary
- What changed: `benchmark/policies/fintech_v1_policy_3_2.json` is `packs/fintech_v1.json` with only `policy.version` changed from `3.1` to `3.2` (the file is pack-shaped because `cmd/policypublish` reads the policy and its vocabulary from a pack file). `README.md` in that folder labels it SYNTHETIC and bench-only and carries the changelog note A796 asks for. `test_policy_3_2.py` proves: equal to the live pack but for the version; the same seven rules; not listed by the production manifest; named by no non-test core `.go` file (INV-14); and the generator's `policy_publish:fin.pol.v3.2` events resolve to exactly this document.
- Why: A796 settles A791 (BO's list was never needed: the ruling is 3.1 with only the version changed). The cases `pol_publish_before_decision`, `pol_publish_after_grant` and `pol_outage_during_publish` publish it to prove "void and revalidate".
- Risks: the document is a copy of the pack, so it drifts when the production policy changes; the diff-exactness test fails then, and the document is re-derived in the same change. `/benchmark/` is already in CODEOWNERS, so no new line is needed.
- Tests added (REQ-TST-006; INV-14, AGENT-25): six in `test_policy_3_2.py`. Hand mutants (four, all caught): a rule's effect changed, the version set to 3.3, the manifest listing the file, a core `.go` file naming the folder. Regression cases: the red at `2c6439607`. `python3 -m tools.packcheck validate` gives the same output on the document as on the production pack. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL's policy-publisher helper allows exactly `fin.pol@3.2` and runs `cmd/policypublish --pack-dir benchmark/policies --pack-file fintech_v1_policy_3_2.json` (A796); nothing here builds it.
- Do not touch: the generator's cases (A796 does not change them).

# Session 2026-12-24 (night) · BEN-03 · G2 · the policy really changes after a grant

## Audit
| Item (US-20, REQ-TST-004, INV-26) | On `main` | Missing |
|---|---|---|
| The publisher takes the 3.2 document | Refused: three rules name capabilities that the document's own list lacks | The full copy of the pack, and a test |
| The runner asks for it | It asked for `fin.pol.v3.2`; the helper approves `fin.pol@3.2` and answers 403 | The id the helper knows |
| A case is judged only on a change that happened | `already_published` counted as published | An error that says so |

## Session summary
- What changed: the three items above; the pinned SHA-256 of the document in `deploy/compose/bench-policy-publisher.yml` and `netcheck/profiles.py`. No rule, threshold or production file changes: the policy itself is the same but for its version, as before.
- Why: a free rehearsal of 24 December ended BEN-POL-0002 and BEN-POL-0011 with `POLICY_NOT_PUBLISHED`. These cases had never met a changed policy on a real stack.
- Tests, seen failing first: `test_every_target_of_a_rule_is_registered_in_the_document_itself`, `test_the_document_is_asked_for_by_the_id_the_bench_stack_approves` (it reads the compose file), `test_the_answer_says_whether_the_document_was_already_in_force`, `test_a_document_that_was_already_in_force_changes_nothing_after_the_grant_so_the_case_is_an_error`.
- One old assertion changed: `test_it_asks_for_a_document_id_and_sends_no_credential_a791` named the event's spelling as the body's; the helper refuses that spelling.
- Checked by hand: `cmd/policypublish`'s own loader takes the new document (a throwaway test, not committed, because the core may not name the bench).
- Risks: none to the product. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Limit: one stack can prove one of BEN-POL-0002 and BEN-POL-0011. The other needs a fresh stack (only 3.2 is settled, A796).
- Do not touch: `packs/fintech_v1.json`.

# Session 2026-12-25 · BEN-03 · G2 · the publication names its Record

## Session summary
- What changed: `services/core/cmd/policypublisher` answers `published` and `already_published` with the `correlation_id` that `policypublish` prints.
- Why: `POLICY_PUBLISHED` is in a conversation of its own, so no case's Record holds it, and BEN-POL-0002 and BEN-POL-0011 (US-08, US-20) could not show it. The runner reads that Record through the normal audit route; the reading is in `feat/BEN-12-g2-operator`.
- Risks, and how they are contained: only a well-formed ID is passed on. A publication that names none is `not_published`, and its run is spent as before (A799). A second case of one run gets the ID of the one publication.
- Tests added (REQ-AUD-001, REQ-TRU-005): `TestTheAnswerNamesTheRecordOfThePublication`, `TestAPublicationWithoutItsRecordIsNotPublished`, `TestARefusalNamesNoRecord` (it passed before the change too). The two stubs of the command now print the ID, as the command does.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none here.
- Do not touch: `policypublish`, which already prints the ID.
