# Status · PCK-08 · the values of the conversation (G2)

# Session 2026-12-25 05:00 WAT · PCK-08

Every value here is SYNTHETIC or DRAFT and counts only when a Founder merges it (AGENT-16). The core holds none of them.

| Value | File | Where it is used | Why | If absent |
|---|---|---|---|---|
| `answer_words`, English: the, one, that, ending, ends, end, in, with, for, to, at, account, transfer, payment, recipient, please | `packs/fintech_v1.json`, the four nodes that ask "which one?" | reading a typed answer to "which one?" (AMB-03) | these words may stand beside the part that picks an option and change nothing | "the one for 20,000" matches nothing and the question is asked again |
| `answer_words`, Nigerian Pidgin: na, dat, wey, di, dey, am | the same | the same | the same, in the pack's second language | the same |
| `reference_format` of `fin.transaction`: prefix TX, 4 to 10 digits | `resource_kinds` in the same file | finding a payment the person names by its reference (AMB-01) | the form of the synthetic world's references | a named reference is not read, and the person is asked |

## Session summary
- What changed: the three rows above and the pins.
- Why: in the free rehearsal, typed answers chose nothing and a payment named by its reference led to a question.
- Risks: a word in the list is ignored, never matched. The list holds no number, name or time.
- Tests: `packs/tests/test_conversation_values.py` (red `0cba41779`) and the pack suites; the behaviour is proved in noema#1806 and noema#1814.
- Request bytes: the recorded G1 and GW1 requests and the G2 requests keep their digests (compared by request hash on the combined copy).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Founder confirms or replaces the words and the reference form.
- Do not touch: the matching rule in the core.
