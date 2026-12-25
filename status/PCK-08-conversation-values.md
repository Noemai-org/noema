# Status · PCK-08 · the values of the conversation (G2)

# Session 2026-12-25 05:00 WAT · PCK-08

Every value here is SYNTHETIC or DRAFT and counts only when a Founder merges it (AGENT-16). The core holds none of them.

| Value | File | Where it is used | Why | If absent |
|---|---|---|---|---|
| `answer_words`, English: the, one, that, ending, ends, end, in, with, for, to, at, account, transfer, payment, recipient, please | `packs/fintech_v1.json`, the four nodes that ask "which one?" | reading a typed answer to "which one?" (AMB-03) | these words may stand beside the part that picks an option and change nothing | "the one for 20,000" matches nothing and the question is asked again |
| `answer_words`, Nigerian Pidgin: na, dat, wey, di, dey, am | the same | the same | the same, in the pack's second language | the same |
| `reference_format` of `fin.transaction`: prefix TX, 4 to 10 digits | `resource_kinds` in the same file | finding a payment the person names by its reference (AMB-01) | the form of the synthetic world's references | a named reference is not read, and the person is asked |
| `recipient_last4`, read from the role `PARTY_CONTAINER_SUFFIX`; in the option's words, and one more way to ask ("account ending 3334"), after the time and before the recipient's number | `candidate_features` and the four nodes that ask "which one?" | the options of a question (US-02; noema#1822) | the options showed the person's own account, the same in every row, so an answer such as "the one ending 3334" chose nothing | the options say "recipient 1", "recipient 2" |
| `display_template_fallback`: the option's words of today, unchanged | the same four nodes | when the source does not state the account for every option | an option must not differ only because its source said less | the core refuses the pack at start |

The question's sentence, `fin.clarify.by_recipient_account`, is DRAFT too: "Which account did it go to?". The pack's tests allow a sentence only beside the question that uses it, so it is added in the pack release, where this pull request and the wording (noema#1782) meet. Until then a question that would ask by the account hands the matter to a person.

## Session summary
- What changed: the five rows above and the pins.
- Why: in the free rehearsal, typed answers chose nothing and a payment named by its reference led to a question.
- Risks: a word in the list is ignored, never matched. The list holds no number, name or time.
- Tests: `packs/tests/test_conversation_values.py` (reds `0cba41779`, `5d3276c13`) and the pack suites; the behaviour is proved in noema#1806 and noema#1814.
- Request bytes: the recorded G1 and GW1 requests and the G2 requests keep their digests (compared by request hash on the combined copy).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Founder confirms or replaces the words and the reference form.
- Do not touch: the matching rule in the core.

# Session 2026-12-25 03:05 WAT · PCK-08 · G2

- Eight tests in `tools/packcheck` failed with these values: seven here, one more on the release copy. They assumed a pack that never shows a value a source may leave out. The pack was right and the checker was right. The refusal tests now start from the pack without that value, so each has one reason to fail; the real pack is checked whole and its new order is pinned.
- `test_the_options_and_attribute_questions_the_pack_names_may_have_a_text` (noema#1747) counts five questions. With this change there are six: whichever of the two merges second changes the count. The pack release does it already.
