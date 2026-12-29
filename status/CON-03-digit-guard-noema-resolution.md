# Session 2026-12-29 · CON-03 · noema-resolution.v2, the shared digit guard (A2224(b))

## Audit (AGENTS 3a, 3b)
| done when (A2224(b): move the remaining contracts to the shared digit guard) | what `main` satisfies | missing |
|---|---|---|
| `noema-resolution` holds `tools/contracts/digit_run.DIGIT_RUN` at its digit members | `noema-resolution.v1` holds a private pattern of five ASCII digits (`contracts/schemas/noema-resolution.v1.json`); `digit_run.DIGIT_RUN` is on `customer-answer.v1`, `overlay-card.v1`, `errors.v3` to `v5`, `reconstruction.v3` to `v5`, `clarification-view.v1` | `noema-resolution.v2` (this change) |
| consumers move | none moved | follow-up pull requests, one per consumer family (not in this PR) |

Overlap (AGENTS 3b): the shared index files this change adds one row or section to are also touched by open pull requests: `contracts/INVENTORY.md`: [#1685](https://github.com/Noemai-org/noema/pull/1685), [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/README.md`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1853](https://github.com/Noemai-org/noema/pull/1853), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/legacy-versions.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/v1-public-surface.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797); `services/core/internal/contracts/registry_gen.go`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `services/model/noema_model/contracts/registry.py`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `tools/codegen/shape_refusals.json`: [#1594](https://github.com/Noemai-org/noema/pull/1594), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#2004](https://github.com/Noemai-org/noema/pull/2004). Every one is an append at a different place; whichever merges second resolves its own hunk (a merge, no rebase). No open pull request touches `contracts/schemas/noema-resolution.v1.json` (except as stated in the body).

## Session summary
- What changed: `contracts/schemas/noema-resolution.v2.json`, `fixtures/{valid,invalid}/noema-resolution.v2` (4 valid, 10 invalid), `tools/contracts/test_digit_guard_noema_resolution_v2.py`, the generated Go and Pydantic models, `contracts/README.md` (section), `contracts/INVENTORY.md` (row), `contracts/legacy-versions.json` (not-legacy mark for v1), `tools/codegen/shape_refusals.json`.
- Why: the Founder's order of 29 Dec 2026 (A2381) to build A2224(b) of `DEC-2026-12-25-rulings-a2207-a2208`.
- Risks, and how they are contained: a new file beside the old; nothing is edited in place, no producer moves, so no stored or produced document changes. The new version refuses strictly more strings than the old one (a test checks every member of every valid fixture). **Two decisions for the Architect, both mine for now.** (1) The reference member `scenario_ref` is NOT moved to the shared guard: it keeps v1's nine-digit pattern, because the shared guard refuses `CMP-2026-00001` (the reference shape of v1's own valid fixtures) and the move would make the contract's own references invalid; the test names the one member that keeps the private pattern. (2) Three members are renamed (`case_ref` to `scenario_ref`, `owner_queue` to `owner_group`, `customer_message` to `end_user_message`) because the neutrality guard bans those words in a new file's member names and v1 is never edited in place (A2309); the names are my choice, nothing produces v2, and they can be overruled before any consumer moves. The fixture files say scenario where they said case.
- Tests added (REQ-SEC-003, REQ-API-001; AGENT-15; INV-14): `test_digit_guard_noema_resolution_v2.py`.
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
- Boundary and attack cases in the test: five digits joined by space, hyphen, point, no-break space, zero-width space; five digits of another script (Arabic-Indic); four digits then one Arabic-Indic digit; ten digits joined by commas; the string `ends 4821`, `1234`, `20,000,000` and `no digits at all` stay valid; every other member refuses the same probe in both versions or neither (no member narrowed outside the digit sites); version 1 fixtures are not valid as version 2 where the major is pinned; the old file's bytes are pinned.
- A try to break it: a wrong major is refused; a v1 document is not accepted by v2; an attacker who splits a run with a separator, uses a digit of another script or writes ten digits with commas is refused where v1 let it through; clock skew and replay are not in play (a schema, no producer).
- `git diff --stat` inside the allowlist (schema, fixtures, test, index files, generated models); gitleaks clean over `origin/main..HEAD`; the full contract suite (1079 tests), `validate.py`, `generate.py --check`, `shape_refusals.py --check`, `v1_compat.py` and the neutrality guard pass locally.

## Pre-work for the next agent
- Exact next step: move the consumers of v1 to v2, one pull request per family: `ui/src/verified.ts`, `ui/src/contract_types/noema_resolution_v1.ts`, `ui/src/contract_types/operator.ts` (and the generated models); schemas that `$ref` it: `integration-contract.v1.json`, `integration-contract.v2.json`.
- Open questions (Architect): the shared guard refuses a decimal amount (`NGN 20,000.00`: `000.00` is five digits joined by a point), so a producer that writes one cannot move to v2 (status/CON-digit-tightenings.md, open question 1).
- Files to read first: `tools/contracts/digit_run.py`, `tools/contracts/test_digit_guard_noema_resolution_v2.py`.
- Do not touch: `contracts/schemas/noema-resolution.v1.json`.

# Session 2026-12-29 · CON-03 · the page moves to noema-resolution.v2 (A2381)

## Audit (AGENTS 3a, 3b)
| done when | what the base branch (the pull request [#2038](https://github.com/Noemai-org/noema/pull/2038)) satisfies | missing |
|---|---|---|
| the one reader of the resolution message reads v2 | the schema, fixtures, Go and Pydantic models | `ui/src/verified.ts` parsed v1; `tools/codegen/ts.json` did not list v2, so the UI had no v2 parser (this change) |
| Go and Python readers | none exist: `grep -rn 'noema-resolution\|NoemaResolution\|noema_resolution' services ui tools` finds only generated models, the registries and `ui/` | nothing to move; no producer of the message exists in `services` either |
| a stored v1 message stays readable | nothing stores it (it is a message posted to the host page, never a Record payload) | the v1 contract, its fixtures and its generated TS parser are kept (listed in `ts.json` beside v2) |

Overlap (3b): `tools/codegen/ts.json`, `ui/src/contract_types/operator.ts` and `ui/src/contract_types/common_v2.ts`/`enums_v3.ts` (generated) are touched by no other open pull request that I found; base [#2038](https://github.com/Noemai-org/noema/pull/2038).

## Session summary
- What changed: `tools/codegen/ts.json` lists `noema-resolution.v2.json` (v1 stays); `generate.py --write` regenerated `ui/src/contract_types/{noema_resolution_v2,operator,common_v2,enums_v3}.ts`; `ui/src/verified.ts` parses v2 (renames: `scenario_ref`, `owner_group`, `end_user_message`); `ui/test/verified.test.mjs` reads the v2 fixtures.
- Tests (REQ-UI-001, REQ-API-001, REQ-SEC-003): the verified rule on the v2 fixtures; a v1 message, majors `1.0`, `3.0`, `2`, `x` and any old member name are refused; the end-user message refuses five digits, five across a separator, another script's digits and ten digits joined by commas.
- Debt entries: none. Conflicts: none.

## Adversarial QA
```
KILLED     M1 verified.ts parses v1 again
KILLED     M3 an empty verdict set may be verified
EQUIVALENT M2 verified.ts drops its own rule: the generated parser's conditional check (CHECK_0) enforces the same rule first
```
Attacks: a v1 message, wrong majors, old member names, digit runs (above). Wrong tenant: the message carries no tenant. Replay and clock skew: not in play (a parser). Local: `npm run typecheck`, `node --test` over all 444 UI node tests, `test_codegen` (53), `test_public_api` (23), `generate.py --check`, neutrality guard exit 0 pass. Not run: Playwright.

## Pre-work for the next agent
- Exact next step: when no page reads v1, remove `noema-resolution.v1.json` from `tools/codegen/ts.json` in its own change (the Go and Pydantic v1 models stay).
- Do not touch: `contracts/schemas/noema-resolution.v1.json`.
