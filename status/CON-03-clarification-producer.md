# Session 2026-12-29 · CON-03 · the CLARIFY producer is held to clarification.v2 (A2224(b), A2381)

## Audit (AGENTS 3a, 3b)
| done when | what the base ([#2033](https://github.com/Noemai-org/noema/pull/2033)) satisfies | missing |
|---|---|---|
| producers move to the shared digit guard of clarification.v2 | the schema, fixtures and generated models | `trust/recorder/clarification.go` checked its object against `clarification.v1`, whose option labels refuse only five ASCII digits in a row; no Go form of the shared guard existed |
| the guard cannot drift from `tools/contracts/digit_run.py` | the Python definition | `record/payloadguard.SharedRun` and a vector file the Python guard produced |

Overlap (3b): `trust/recorder/clarification.go`, `trust/recorder/clarify_test.go` and `record/payloadguard/` are checked against the open branches with `git diff origin/main...origin/<branch> -- <path>`; the new files cannot collide.

## What the producer is, and is not
`decision-record.v3` (and v1, v2) reference `clarification.v1` for the `clarification` member, and the generated Go type of that member is `*ClarificationV1`. A clarification document has no version member and version 2 only narrows version 1's strings, so a document valid under version 2 is valid under version 1. The recorder therefore keeps the carrier's type and checks the object it builds against `ClarificationV2` plus the shared digit guard at the option labels (the producer sets no `question_text`). The bytes of a valid document do not change. Moving the carrier to a decision-record major that references `clarification.v2` is not built here: it is a new decision-record major (the open ones are on `feat/OUT-04-*` and the A2382 numbering) and needs the order of those merges.

## Adversarial QA
```
KILLED   M1 the ten-digit rule removed
KILLED   M2 the five-digit rule (Mask) removed
KILLED   M3 the comma no longer joins digits
KILLED   M5 ASCII digits only (killed after adding "ten digits of another script by commas")
KILLED   M6 the recorder's label check removed
EQUIVALENT M4 the hyphen removed from the explicit set (U+002D is also in category Pd)
```
Differential: 6,000 seeded strings over digits of two scripts, separators, commas, zero-width and combining characters, run through `digit_run.DIGIT_RUN` and `SharedRun`: 0 differences; 304 of them are committed as `testdata/shared_run_vectors.json` and checked by a test. Attacks written as tests: digits of another script, five digits across a dash, ten digits joined by commas, in the first option's label; refusal writes nothing; a label inside the guard is accepted; wrong tenant and replay are not in play (a string test and a build step before the append). Not a defence here: a date such as `2026-10-01` joins eight digits and is refused by the shared guard by its own definition, so a label with a date refuses (pack templates must not carry one; this is the Founder-ruled definition).
Local: `go vet`, `gofmt -l`, `go test ./record/payloadguard ./trust/recorder ./trust/decide` pass with the local pgsodium shim (not committed). `./record/keyannounce` fails two tests under the shim only (the shim has no signature check); they are not touched by this change.

## Pre-work for the next agent
- Exact next step: when a decision-record major that references `clarification.v2` merges, change the type of `rec.Clarification` and delete the conversion note in `clarification.go`. A second Go copy of the guard exists in `trust/approvalpacket/digitguard.go` ([#2044](https://github.com/Noemai-org/noema/pull/2044)); it should call `payloadguard.SharedRun` once both merge.
- Do not touch: `contracts/schemas/clarification.v1.json`.
