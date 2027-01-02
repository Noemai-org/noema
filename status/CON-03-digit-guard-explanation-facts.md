# Session 2026-12-29 · CON-03 · explanation-facts.v4, the shared digit guard (A2224(b))

## Audit (AGENTS 3a, 3b)
| done when (A2224(b): move the remaining contracts to the shared digit guard) | what `main` satisfies | missing |
|---|---|---|
| `explanation-facts` holds `tools/contracts/digit_run.DIGIT_RUN` at its digit members | `explanation-facts.v3` holds a private pattern of five ASCII digits (`contracts/schemas/explanation-facts.v3.json`); `digit_run.DIGIT_RUN` is on `customer-answer.v1`, `overlay-card.v1`, `errors.v3` to `v5`, `reconstruction.v3` to `v5`, `clarification-view.v1` | `explanation-facts.v4` (this change) |
| consumers move | none moved | follow-up pull requests, one per consumer family (not in this PR) |

Overlap (AGENTS 3b): the shared index files this change adds one row or section to are also touched by open pull requests: `contracts/INVENTORY.md`: [#1685](https://github.com/Noemai-org/noema/pull/1685), [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/README.md`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1853](https://github.com/Noemai-org/noema/pull/1853), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/legacy-versions.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/v1-public-surface.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797); `services/core/internal/contracts/registry_gen.go`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `services/model/noema_model/contracts/registry.py`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `tools/codegen/shape_refusals.json`: [#1594](https://github.com/Noemai-org/noema/pull/1594), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#2004](https://github.com/Noemai-org/noema/pull/2004). Every one is an append at a different place; whichever merges second resolves its own hunk (a merge, no rebase). No open pull request touches `contracts/schemas/explanation-facts.v3.json` (except as stated in the body).

## Session summary
- What changed: `contracts/schemas/explanation-facts.v4.json`, `fixtures/{valid,invalid}/explanation-facts.v4` (5 valid, 14 invalid), `tools/contracts/test_digit_guard_explanation_facts_v4.py`, the generated Go and Pydantic models, `contracts/README.md` (section), `contracts/INVENTORY.md` (row), `contracts/legacy-versions.json` (not-legacy mark for v3), `tools/codegen/shape_refusals.json`.
- Why: the Founder's order of 29 Dec 2026 (A2381) to build A2224(b) of `DEC-2026-12-25-rulings-a2207-a2208`.
- Risks, and how they are contained: a new file beside the old; nothing is edited in place, no producer moves, so no stored or produced document changes. The new version refuses strictly more strings than the old one (a test checks every member of every valid fixture). One member is renamed in the new version: the masked reference of an action is `scenario_ref_masked` (the v3 name carried a word the neutrality guard bans in a new file's member names, INV-14; A2309 forbids renaming it in place, so v3 keeps its name). The value rule is unchanged. A v3 document that carries it must rename it to be a v4 document; the consumers' migration PR does the mapping. The carried-forward fixtures say scenario where they said case; one new valid fixture and three new invalid ones exercise the renamed member.
- Tests added (REQ-SEC-003, REQ-API-001; AGENT-15; INV-14): `test_digit_guard_explanation_facts_v4.py`.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants of the new schema, each caught by a test (script output):
```
KILLED   M1 the first digit site holds the private pattern again
KILLED   M2 the shared pattern without the comma rule at every site
KILLED   M3 the digit class is ASCII only
KILLED   M4 a maxLength of another member grows by one
KILLED   M5 schema_version still pins the old major
KILLED   M6 the old version is edited in place (one space)
KILLED   M7 the first digit site loses its pattern
```
- Boundary and attack cases in the test: five digits joined by space, hyphen, point, no-break space, zero-width space; five digits of another script (Arabic-Indic); four digits then one Arabic-Indic digit; ten digits joined by commas; the string `ends 4821`, `1234`, `20,000,000` and `no digits at all` stay valid; every other member refuses the same probe in both versions or neither (no member narrowed outside the digit sites); version 3 fixtures are not valid as version 4 where the major is pinned; the old file's bytes are pinned.
- A try to break it: a wrong major is refused; a v3 document is not accepted by v4; an attacker who splits a run with a separator, uses a digit of another script or writes ten digits with commas is refused where v3 let it through; clock skew and replay are not in play (a schema, no producer).
- `git diff --stat` inside the allowlist (schema, fixtures, test, index files, generated models); gitleaks clean over `origin/main..HEAD`; the full contract suite (1079 tests), `validate.py`, `generate.py --check`, `shape_refusals.py --check`, `v1_compat.py` and the neutrality guard pass locally.

## Pre-work for the next agent
- Exact next step: move the consumers of v3 to v4, one pull request per family: `services/core/explanation/explainer.go`, `services/core/explanation/advice.go`, `services/core/explanation/factsource/candidate.go`, `services/core/explanation/factsource/factsource.go`, `services/core/explanation/factsource/formats.go`, `services/core/explanation/factsource/formats_test.go`, `services/core/explanation/factsource/rowreader/source.go`, `services/core/explanation/factsource/rowreader/source_test.go`, `services/core/explanation/factsource/rowreader/neutral_names_test.go`, `services/core/explanation/factsource/rowreader/verdicts.go`, `services/core/explanation/factsource/factsource_test.go`, `services/core/explanation/realpack_acct_test.go`, `services/core/explanation/explainer_test.go`, `services/core/explanation/advice_test.go`, `services/core/explanation/slots_test.go`, `services/core/explanation/explanation_test.go`, `services/core/explanation/disclosed_test.go`, `services/core/explanation/explanation.go`, `services/core/explanation/noclaim_test.go`, `services/core/explanation/structured.go`, `services/core/explanation/slots.go`, `services/core/explanation/answer/answer_test.go`, `services/core/explanation/realpack_slots_test.go`, `services/core/explanation/structured_test.go`, `services/core/cmd/core/resend_question_world_test.go`, `services/core/cmd/core/compose_explainer_answer_test.go`, `services/core/cmd/core/compose_explainer_packs.go`, `services/core/cmd/core/compose_explainer_packs_test.go` (and the generated models).
- Open questions (Architect): the shared guard refuses a decimal amount (`NGN 20,000.00`: `000.00` is five digits joined by a point), so a producer that writes one cannot move to v4 (status/CON-digit-tightenings.md, open question 1).
- Files to read first: `tools/contracts/digit_run.py`, `tools/contracts/test_digit_guard_explanation_facts_v4.py`.
- Do not touch: `contracts/schemas/explanation-facts.v3.json`.

# Session 2026-12-29 · CON-03 · the explanation consumers move to explanation-facts.v4 (A2381)

## Audit (AGENTS 3a, 3b)
| done when | what the base branch (the pull request [#2037](https://github.com/Noemai-org/noema/pull/2037)) satisfies | missing |
|---|---|---|
| every producer and reader of the explanation's facts builds `explanation-facts.v4` | the schema, fixtures and generated `ExplanationFactsV4*` types | `services/core/explanation/**` and `services/core/cmd/core/compose_explainer_{data,packs}.go` still build v3 (this change) |
| a stored v3 document stays readable | the v3 schema and generated v3 types are kept unchanged | nothing stores a facts document: the Record keeps the rendered answer (`explanation/recorder`), never the facts (grep of `services`, `ui`, `tools`, migrations finds the type only in `explanation/` and `cmd/core/compose_explainer_*`), so there is no reader to add and no history to rewrite |
| the renamed member | `scenario_ref_masked` in v4 | no producer sets the member (`Actions` is always empty), so nothing to map |

Overlap (3b): none of the touched non-test paths is touched by another open pull request that I found in the PR file lists of the explanation family; the base branch is [#2037](https://github.com/Noemai-org/noema/pull/2037).

## Session summary
- What changed: the explanation family builds major 4 (`SchemaVersion "4.0"`), with the contract's own types: `ExplanationFactsV4*`, `EnumsV3FactStatus`, `CommonV2Timestamp`, `CommonV2CorrelationId`, `CommonV2PackId` in `explanation/` and in `cmd/core/compose_explainer_data.go` and `compose_explainer_packs.go`. Other consumers of `EnumsV1FactStatus` (compensation, original, sealed facts) are not facts of this contract and are untouched.
- Tests: the existing suite moved to v4 first (the red commit does not compile); `explanation/factsmajor_test.go` (a v3 document is read by the kept v3 type and refused by the v4 type; the v4 type reads `scenario_ref_masked`); the decline path now asserts major 4.
- Not changed: the amount's whole-money exemption in `factsource.add` (`MaskText`). The shared guard of v4 refuses `NGN 1,234.50` (`234.50` is five digits across a point), the producer still makes it a known fact. That divergence was already there with the older contracts and is the Architect's open question 1 of `status/CON-digit-tightenings.md`; I did not decide it. Until it is answered, a decimal amount of 100.00 or more in a fact value is not valid against the v4 schema's pattern, and the Go types do not check patterns.
- Risks: a document of major 3 is no longer produced; nothing consumes one.

## Adversarial QA
Hand mutants (run locally, each restored):
```
KILLED    M1 the movement path emits major 3 (TestAVerifiedWriteGivesTheSubjectsFactsAndTheEnvelope)
KILLED    M3 the decline path emits major 3 (TestAnEarlyRejectIsExplainedByThePacksDeclineAndNoFactIsRead; survived until the major was asserted there)
EQUIVALENT M2 the producer's own `fiveASCII` check dropped: `payloadguard.MaskText` refuses the same strings first
```
Attacks: a v3 document with `case_ref_masked` is refused by the v4 type (closed shape) and read by the v3 type; wrong major cannot be produced; wrong tenant, replay and clock skew are not in play for this change (no new read path, the tenant guards of the row reader's own tests run unchanged and pass: `go test ./explanation/...`).
Local run: `go vet ./...`, `gofmt -l`, `go test ./explanation/...`, `go test ./cmd/core -run 'Explain|Resend|US13|US18|Compose'` pass; neutrality guard exit 0.

## Pre-work for the next agent
- Exact next step: the Architect's answer to the decimal amount (open question 1); then either keep the exemption and add it to the v5 pattern, or turn `MaskText` into `Mask` in `factsource.add` and move amounts to integer minor units at the last step.
- Do not touch: `contracts/schemas/explanation-facts.v3.json`.
