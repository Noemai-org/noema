# Session 2026-12-29 · CON-03 · outcome-updated.v2, the shared digit guard (A2224(b))

## Audit (AGENTS 3a, 3b)
| done when (A2224(b): move the remaining contracts to the shared digit guard) | what `main` satisfies | missing |
|---|---|---|
| `outcome-updated` holds `tools/contracts/digit_run.DIGIT_RUN` at its digit members | `outcome-updated.v1` holds a private pattern of five ASCII digits (`contracts/schemas/outcome-updated.v1.json`); `digit_run.DIGIT_RUN` is on `customer-answer.v1`, `overlay-card.v1`, `errors.v3` to `v5`, `reconstruction.v3` to `v5`, `clarification-view.v1` | `outcome-updated.v2` (this change) |
| consumers move | none moved | follow-up pull requests, one per consumer family (not in this PR) |

Overlap (AGENTS 3b): the shared index files this change adds one row or section to are also touched by open pull requests: `contracts/INVENTORY.md`: [#1685](https://github.com/Noemai-org/noema/pull/1685), [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/README.md`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1853](https://github.com/Noemai-org/noema/pull/1853), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/legacy-versions.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/v1-public-surface.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797); `services/core/internal/contracts/registry_gen.go`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `services/model/noema_model/contracts/registry.py`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `tools/codegen/shape_refusals.json`: [#1594](https://github.com/Noemai-org/noema/pull/1594), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#2004](https://github.com/Noemai-org/noema/pull/2004). Every one is an append at a different place; whichever merges second resolves its own hunk (a merge, no rebase). No open pull request touches `contracts/schemas/outcome-updated.v1.json` (except as stated in the body).

## Session summary
- What changed: `contracts/schemas/outcome-updated.v2.json`, `fixtures/{valid,invalid}/outcome-updated.v2` (2 valid, 9 invalid), `tools/contracts/test_digit_guard_outcome_updated_v2.py`, the generated Go and Pydantic models, `contracts/README.md` (section), `contracts/INVENTORY.md` (row), `contracts/legacy-versions.json` (not-legacy mark for v1), `tools/codegen/shape_refusals.json`.
- Why: the Founder's order of 29 Dec 2026 (A2381) to build A2224(b) of `DEC-2026-12-25-rulings-a2207-a2208`.
- Risks, and how they are contained: a new file beside the old; nothing is edited in place, no producer moves, so no stored or produced document changes. The new version refuses strictly more strings than the old one (a test checks every member of every valid fixture). The carried-forward valid fixture's summary no longer says `NGN 20,000.00` but `NGN 20,000` (and `dispute scenario` for `dispute case`): the shared guard refuses a decimal amount (`000.00` is five digits joined by a point), as it does in every contract already on it. A producer that writes a decimal amount in `summary` cannot move to v2 until the Architect rules on that point (status/CON-digit-tightenings.md, open question 1).
- Tests added (REQ-SEC-003, REQ-API-001; AGENT-15; INV-14): `test_digit_guard_outcome_updated_v2.py`.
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
- Exact next step: move the consumers of v1 to v2, one pull request per family: none outside the generated models (`services/model/noema_model/contracts/outcome_updated_v1.py`, `services/model/noema_model/contracts/registry.py`, `services/core/internal/contracts/registry_gen.go`, `services/core/internal/contracts/outcome_updated_v1_gen.go`).
- Open questions (Architect): the shared guard refuses a decimal amount (`NGN 20,000.00`: `000.00` is five digits joined by a point), so a producer that writes one cannot move to v2 (status/CON-digit-tightenings.md, open question 1).
- Files to read first: `tools/contracts/digit_run.py`, `tools/contracts/test_digit_guard_outcome_updated_v2.py`.
- Do not touch: `contracts/schemas/outcome-updated.v1.json`.
