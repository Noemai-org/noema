# Session 2026-12-29 · CON-03 · clarification readers read major 1 and major 2 (A2224(b), A2381)

## Audit (AGENTS 3a, 3b)
| done when | what the base branch ([#2033](https://github.com/Noemai-org/noema/pull/2033)) satisfies | missing |
|---|---|---|
| readers accept both majors | the contract and models of `clarification.v2` | the UI reads only `clarification.v1` (`tools/codegen/ts.json`, `operator.ts`); no test pins that the stored-question reader reads both |
| unknown major refused | n/a: a clarification document has no version member (v1 and v2 hold the same members; v2 holds stricter strings), so the major is the carrier's and the reader cannot guess it | the unknown-major refusal is the absence of a parser for any other name (tested) |

Overlap (3b): `tools/codegen/ts.json` and `ui/src/contract_types/*` are generated; checked with `git diff origin/main...origin/<branch>` against the open PRs that list them. Whoever merges second regenerates (`python3 -I tools/codegen/generate.py --write`).

## Findings that shaped the build
- A v2 document is also a valid v1 document (v2 only narrows strings), so a v1 reader already reads every stored question. The work is to make the UI hold the v2 parser too, and to pin the stored-question reader.
- The producers are in [the recorder PR](https://github.com/Noemai-org/noema/pulls?q=CON-03+clarification+recorder) (Tier 1, its own pull request).

## Adversarial QA
```
KILLED   M1 clarification.v2 not generated (no PARSERS entry): 4 tests fail
KILLED   M2 PARSERS["clarification.v2"] is the v1 parser: the digit-run test fails
KILLED   M3 a clarification.v3 parser appears: the unknown-major test fails
```
Attacks written as tests: digits of another script, five digits across separators and ten digits joined by commas in an option label (refused under 2, read under 1); `NGN 20,000,000`, `ending 2144`, `12,345` accepted under 2; an unknown member refused under both parsers and by the stored-question reader; a question stored under major 1 with Arabic-Indic digits is still read as stored; wrong tenant is covered by the existing reader tests. The stored-question tests are pins (they pass on the unchanged reader); they are not a red.
Local: `npm run typecheck`, `node --test` on contracts, import-boundary, module graph, approver and benchmark contracts (119 tests), `python3 -I tools/codegen/generate.py --check`, `python3 -m unittest tools.codegen.test_codegen` pass; trustpg2 tests with the local pgsodium shim (not committed) pass.

## Pre-work for the next agent
- Exact next step: none for readers. The producer move is in the recorder pull request.
- Do not touch: `contracts/schemas/clarification.v1.json`.
