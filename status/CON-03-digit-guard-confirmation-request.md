# Session 2026-12-29 · CON-03 · confirmation-request.v3, the shared digit guard (A2224(b))

## Audit (AGENTS 3a, 3b)
| done when (A2224(b): move the remaining contracts to the shared digit guard) | what `main` satisfies | missing |
|---|---|---|
| `confirmation-request` holds `tools/contracts/digit_run.DIGIT_RUN` at its digit members | `confirmation-request.v2` holds a private pattern of five ASCII digits (`contracts/schemas/confirmation-request.v2.json`); `digit_run.DIGIT_RUN` is on `customer-answer.v1`, `overlay-card.v1`, `errors.v3` to `v5`, `reconstruction.v3` to `v5`, `clarification-view.v1` | `confirmation-request.v3` (this change) |
| consumers move | none moved | follow-up pull requests, one per consumer family (not in this PR) |

Overlap (AGENTS 3b): the shared index files this change adds one row or section to are also touched by open pull requests: `contracts/INVENTORY.md`: [#1685](https://github.com/Noemai-org/noema/pull/1685), [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/README.md`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1853](https://github.com/Noemai-org/noema/pull/1853), [#1908](https://github.com/Noemai-org/noema/pull/1908), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/legacy-versions.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797), [#1835](https://github.com/Noemai-org/noema/pull/1835), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `contracts/v1-public-surface.json`: [#1797](https://github.com/Noemai-org/noema/pull/1797); `services/core/internal/contracts/registry_gen.go`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `services/model/noema_model/contracts/registry.py`: [#1940](https://github.com/Noemai-org/noema/pull/1940), [#1958](https://github.com/Noemai-org/noema/pull/1958), [#2004](https://github.com/Noemai-org/noema/pull/2004); `tools/codegen/shape_refusals.json`: [#1594](https://github.com/Noemai-org/noema/pull/1594), [#1940](https://github.com/Noemai-org/noema/pull/1940), [#2004](https://github.com/Noemai-org/noema/pull/2004). Every one is an append at a different place; whichever merges second resolves its own hunk (a merge, no rebase). No open pull request touches `contracts/schemas/confirmation-request.v2.json` (except as stated in the body).

## Session summary
- What changed: `contracts/schemas/confirmation-request.v3.json`, `fixtures/{valid,invalid}/confirmation-request.v3` (3 valid, 10 invalid), `tools/contracts/test_digit_guard_confirmation_request_v3.py`, the generated Go and Pydantic models, `contracts/README.md` (section), `contracts/INVENTORY.md` (row), `contracts/legacy-versions.json` (not-legacy mark for v2), `tools/codegen/shape_refusals.json`.
- Why: the Founder's order of 29 Dec 2026 (A2381) to build A2224(b) of `DEC-2026-12-25-rulings-a2207-a2208`.
- Risks, and how they are contained: a new file beside the old; nothing is edited in place, no producer moves, so no stored or produced document changes. The new version refuses strictly more strings than the old one (a test checks every member of every valid fixture). This is the first version of the contract that carries the constant-size signature form (`confirmation-request.v2`, which exists only on [#1835](https://github.com/Noemai-org/noema/pull/1835)'s branch), so the new version is v3 and the PR is stacked on it. If [#1835](https://github.com/Noemai-org/noema/pull/1835) changes or drops v2 (A2382 turns that PR into decision-record.v5), this PR needs its branch merged in again, or a rebuild from v1 with the signature change.
- Tests added (REQ-SEC-003, REQ-API-001; AGENT-15; INV-14): `test_digit_guard_confirmation_request_v3.py`.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants of the new schema, each caught by a test (script output):
```
KILLED   M1 the first digit site holds the private pattern again
KILLED   M2 the shared pattern without the comma rule at every site
KILLED   M3 the digit class is ASCII only
KILLED   M4 a required member is dropped
KILLED   M5 schema_version still pins the old major
KILLED   M6 the old version is edited in place (one space)
KILLED   M7 the first digit site loses its pattern
```
- Boundary and attack cases in the test: five digits joined by space, hyphen, point, no-break space, zero-width space; five digits of another script (Arabic-Indic); four digits then one Arabic-Indic digit; ten digits joined by commas; the string `ends 4821`, `1234`, `20,000,000` and `no digits at all` stay valid; every other member refuses the same probe in both versions or neither (no member narrowed outside the digit sites); version 2 fixtures are not valid as version 3 where the major is pinned; the old file's bytes are pinned.
- A try to break it: a wrong major is refused; a v2 document is not accepted by v3; an attacker who splits a run with a separator, uses a digit of another script or writes ten digits with commas is refused where v2 let it through; clock skew and replay are not in play (a schema, no producer).
- `git diff --stat` inside the allowlist (schema, fixtures, test, index files, generated models); gitleaks clean over `origin/feat/SEC-24-digest-form-live..HEAD`; the full contract suite (1079 tests), `validate.py`, `generate.py --check`, `shape_refusals.py --check`, `v1_compat.py` and the neutrality guard pass locally.

## Pre-work for the next agent
- Exact next step: move the consumers of v2 to v3, one pull request per family: `services/core/platform/sigverify/newmajor_test.go`, `services/core/trust/grants/confirmation_request_v2.go`, `services/core/trust/grants/digest_grant_test.go`, `services/core/trust/grants/digest_request_test.go` (and the generated models).
- Open questions (Architect): the shared guard refuses a decimal amount (`NGN 20,000.00`: `000.00` is five digits joined by a point), so a producer that writes one cannot move to v3 (status/CON-digit-tightenings.md, open question 1).
- Files to read first: `tools/contracts/digit_run.py`, `tools/contracts/test_digit_guard_confirmation_request_v3.py`.
- Do not touch: `contracts/schemas/confirmation-request.v2.json`.
