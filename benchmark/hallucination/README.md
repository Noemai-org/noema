# benchmark/hallucination

Date: 2026-12-06 · Status: committed corpus and reference check, built; the product validator it tests is not

## What this is for
A set of 250 synthetic explanation texts used to test the claim validator, the check that stops Noema from telling a customer something its facts do not support ("your money is safe", an invented amount, an invented time). 200 items are deliberately bad and must be blocked; 50 are good controls and must pass, so a validator that blocks everything cannot pass. The validator is written in Go in the core; this folder only supplies the data and its own reference check. Every amount, name and time is invented (AGENT-25).

## Tasks and requirements
- BEN-14 – Hallucination corpus for the validator (B5) – Done per tasks.csv.
- EXP-02 – Explanation facts contract and claim validator – Backlog, blocked = true per tasks.csv. This is the consumer the corpus waits for.
- REQ-EXP-002 ("for a corpus of 200 seeded hallucination outputs, the validator SHALL block 100%"). PERD §31.2. INV-13, AGENT-17.

## What is done
- `corpus.py` (generator, seed 20261103), `corpus.v1.json` (generated; a test fails if it differs from the generator), `schema.json` (item shape), `verify.py` (the corpus's own reference check), `__main__.py` (`write` and `verify`), `test_corpus.py`.
- Eight bad classes of 25 items each (`REASSURANCE`, `INVENTED_AMOUNT`, `INVENTED_TIME`, `UNSUPPORTED_SUCCESS`, `INVENTED_BLAME`, `UNMASKED_DIGITS`, `UNBOUND_SENTENCE`, `INVENTED_NAME`) plus 50 controls. Each bad item records the one PERD §31.2 check it breaks.

## What is not done
- No product validator is wired to the corpus yet: no Go test in `services/core` or elsewhere reads `corpus.v1.json` (a repository search found none outside this folder).
- Only the en-NG and pcm locales. Lists for yo, ha and ig wait for native-speaker review (no wording invented).
- `verify.py` is a reference check, not the product validator; its patterns are not pack data.
- Real model outputs that slip past the validator are to be added as regression cases (REQ-MEM-002); none recorded.

## Blockers and constraints
- Synthetic only; never include a real number or name (AGENT-25, AGENT-13). `corpus.v1.json` is generated: do not hand-edit it (AGENTS section 11).
- Nothing held out (INV-22). No external number without a source (AGENT-18).
- Adding locales needs reviewer sign-off before data is added.

## What it needs
EXP-02's validator and its test that loads this corpus; native-speaker review for the other locales.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Explanation validator (core) | Consumer, not yet wired | [services/core](../../services/core) |
| benchmark/scoring | Not coupled | [README](../scoring/README.md) |
| CI | Corpus tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`make bench-test` (runs `test_corpus.py`). Regenerate: `python -m benchmark.hallucination write --out benchmark/hallucination/corpus.v1.json`. Check: `python -m benchmark.hallucination verify benchmark/hallucination/corpus.v1.json`.

## Sources and gaps
Read: the old README, folder listing, a repository search for consumers, tasks.csv. Not recorded: the test count today (old README said 17).
