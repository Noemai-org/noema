# packs/fintech/lexicons

Date: 2026-12-06 · Status: English and Pidgin amount and time lexicons and the recipient matcher's data exist and are SYNTHETIC; Yoruba, Hausa and Igbo files are not built

## What this is for

Words that people use for money, numbers and time are pack data, not code. This folder holds the lexicon files that the model service's compiler reads to turn spoken or typed phrases such as "twenty thousand" or "dis morning" into one exact quantity or time, and the data of the recipient matcher that scores how well a typed name fits a known payee. A pack for another industry or language brings its own files and the engine does not change. Every entry is invented for the proof of concept and has not been reviewed by a native speaker.

## Tasks and requirements

- UND-06 – Lexicon v0 for amounts and times in en-NG and pcm, numeral tables for yo, ha and ig – tasks.csv says In progress (blocked: true)
- PCK-01 – Fintech pack v1 rewritten to SoT §15.3 shapes (owning task for the amount and time lexicons, as the earlier README states) – tasks.csv says Done
- AMB-01 – Deterministic ranking (the recipient matcher feeds the ranker) – tasks.csv says In progress (blocked: true)
- GOV-10 – Review of lexicon v0 and fallback template drafts by field contributors – tasks.csv says Backlog (blocked: true)
- The earlier README names "T6.3 of DEC-2026-10-20 (session D)" as the owner of `recipient_matcher.json`; no task ID for it was found in tasks.csv.
- Requirements and rules cited: REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-NFR-005, REQ-INT-003, REQ-AMB-003; AGENT-16, AGENT-25 (SYNTHETIC label), A532, A538, A634; SoT §51 (packs are data).

## What is done

- `fin.lex.en_ng.json` (English: amounts and numeral words, words that mark an amount as uncertain, the joiner of a spoken number, relative times, direction words and phrases; UND-06 slice 1, A634) and `fin.lex.pcm.json` (Nigerian Pidgin; only `dis morning` for now; UND-16, run 6; A532) exist.
- `recipient_matcher.json` carries the matcher's tiers, folding, nicknames, variants and phonetic rules (table below). The engine is `noema_model.understanding.resolution.matcher`; the core builds its matcher from the verified bytes (see the manifest section of [../../README.md](../../README.md)).
- The merge of the lexicon files is checked: files must agree on offset and currency, and a word that two files define must mean the same.

## What is not done

- `fin.lex.yo`, `fin.lex.ha` and `fin.lex.ig` are named by the intent node but have no file; the loader skips them. Their numeral tables belong to UND-06 and need a native reviewer first (OQ-12, GOV-10).
- Pidgin numerals are not added (no input needs them yet).
- Token order, initials ("T. Adeyemi") and "first name only" are handled by the engine, not by data.
- The `fin.lex.*.json` files are not pinned in the manifest; the run record pins their merged digest (`lexicon_sha256`).

## Blockers and constraints

- Packs are data, loaded and never imported as code (SoT §51); `packs/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11).
- Every entry is a `[synthetic seed]`; the loader refuses a recipient-matcher entry without the mark. The tier scores are starting values and move only through a benchmark run and a Founder decision (AGENT-16).
- A Pidgin phrase is never put in the English file (A532).
- Nothing may be invented: no amount or alias is ever made up by the loader (UND-06 done-when).

## What it needs

- A native-speaker reviewer (OQ-12, GOV-10; REQ-INT-003 dependency, owner: Founder as the earlier README records).
- A decision on pinning the lexicon files in the manifest, if wanted; the earlier README says none is pinned today.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| fintech pack | owns these files and the manifest that pins the matcher data | [packs/README.md](../../README.md) |
| compiler | `load_pack_lexicons` merges the `fin.lex.*.json` files | [services/model/noema_model/understanding/compiler](../../../services/model/noema_model/understanding/compiler) |
| recipient matcher engine | scores names from `recipient_matcher.json` | [services/model/noema_model/understanding/resolution](../../../services/model/noema_model/understanding/resolution) |
| core pack loader | builds its matcher from the verified bytes | [services/core/platform/packload](../../../services/core/platform/packload) |
| shared vectors | parity vectors for the two matchers | [contracts/fixtures/recipient_match_vectors.json](../../../contracts/fixtures/recipient_match_vectors.json) |
| lexicon golden | model-side test fixture | [services/model/tests/fixtures/lexicon_golden.v1.json](../../../services/model/tests/fixtures/lexicon_golden.v1.json) |
| Model CI | runs the model service tests | [.github/workflows/model.yml](../../../.github/workflows/model.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../.github/CODEOWNERS) |

## How to run its tests

From the repository root, with the model service's dependencies installed: `cd services/model && python -m pytest` (what `model.yml` runs); the test that reads this README is `services/model/tests/test_compile_run6.py`. Pack shape tests: `python3 -m unittest discover -s packs/tests -p 'test_*.py'`.

## `recipient_matcher.json`

The data of the composed recipient matcher (REQ-AMB-003, D5). The engine is `noema_model.understanding.resolution.matcher`;
nothing about names is in code. A pack for another industry brings its own file and the engine does not change.

| Section | What it carries | Used for |
|---|---|---|
| `tiers` | The score, as an exact fraction, of each kind of token match: `exact`, `folded`, `alias`, `phonetic`, `initial`. Non-increasing in that order (the loader checks). | The Recipient feature in [0, 1] |
| `fold` | Letters that do not decompose (Hausa ɓ ɗ ƙ ƴ, apostrophes), on top of NFKD and combining-mark removal | Transliteration and diacritic folding (Adébáyọ̀ = Adebayo) |
| `nicknames` | A short name and the full names it is short for. Nickname to full name only: two full names sharing a nickname are not aliases of each other (Ade is short for Adebayo and for Adewale; Adebayo is not Adewale) | Alias match |
| `variants` | Spellings of one name; every pair in a group is an alias | Alias match |
| `phonetic` | Ordered substitutions, the vowels dropped after the first letter, and the shortest key allowed to match | Voice path only; the caller switches it on for voice input |

**Every entry is marked `[synthetic seed]`** (T6.3): invented for the POC, not reviewed by a native speaker (PERD REQ-INT-003
dependency, owner: founder). The loader refuses an entry without a mark. The tier scores are starting values: they move only
through a benchmark run and a founder decision (AGENT-16).

## `fin.lex.*.json`

Amounts, numerals and relative times (REQ-INT-003), one file per language, named by the intent node's `lexicon_refs` and merged by the compiler (`load_pack_lexicons`; the files must agree on the offset and the currency, and a word or phrase two of them define must mean the same). `fin.lex.en_ng.json` is English (amounts and numeral words, the words that mark an amount as uncertain, the joiner of a spoken number, relative times and the direction words and phrases; UND-06 slice 1, A634); `fin.lex.pcm.json` is Nigerian Pidgin and holds only `dis morning` for now (UND-16, run #6; A532: a Pidgin phrase is never put in the English file). Every entry is a `[synthetic seed]`, and both files are SYNTHETIC (AGENT-25, A538): invented for the POC, not reviewed by a native speaker. The lexicon files are not pinned in the manifest; the run record pins their merged digest (`lexicon_sha256`).

## Sources and gaps

- Read: the earlier README, `services/model/tests/test_compile_run6.py`, `.github/workflows/model.yml`, `status/UND-06.md`, tasks.csv rows UND-06, AMB-01, GOV-10, PCK-01.
- `services/model/tests/test_compile_run6.py` reads this README and checks that the text of the "`fin.lex.*.json`" section says SYNTHETIC.
- Not recorded: a task ID for the recipient matcher's data; whether the model tests were run in CI at the head of this change.
