# Status · ACC-01 (WEB) · the accounts contracts

Updated 2026-12-31. All data is SYNTHETIC (AGENT-25); no product screen shows that word.

## State
- Task ACC-01 (CR-2026-12-31-product-design-v3-1; REQ-ACC-001, REQ-ACC-002): the accounts service and the account and session contract. This is slice 1, the contract only. Slices 2 to 5 (the `services/core/accounts/` package, the sign-in, sign-up, recovery and invite pages, the public site, `/book-demo`) are not started.
- Branch: this session may push only `claude/keen-clarke-q0i1l0`, not `feat/ACC-01-account-session-contract`. Cut from `origin/main` at `463fd389a`.

## Audit before building (AGENTS 3a)
| done_when item | What `main` already has | Missing |
|---|---|---|
| An account and session shape that the console, sandbox and portal read | `console-session.v1.json` (role, tenant, SYNTHETIC flag; one role; no account) | `account-session.v1.json` (this slice) |
| A fresh-sign-in proof bound to one action | Nothing: `grep -rn fresh contracts/schemas` finds no proof contract | `fresh-sign-in-proof.v1.json` (this slice) |
| An accounts signing identity | `trust.ed25519.N` only (`record-event.v4` to `v6`) | Steward decision entry for `accounts.ed25519.N` (requested in the PR body) |
| Accounts package, pages, service routes | No `services/core/accounts/`; `edge/session` verifies the enterprise's token only | Slices 2 to 5 |

Overlap check (3b): open PRs touching `contracts/schemas/` were not listed one by one; the two new files and their fixture folders are new paths, and the only shared files edited are `contracts/INVENTORY.md` (appended at the end), the two generated registries and `tools/codegen/shape_refusals.json` (regenerated). `console-session.v1.json` is untouched (IO owns it).

## Session 2026-12-31 · WEB
## Session summary
- What changed: `account-session.v1.json`, `fresh-sign-in-proof.v1.json`, 44 fixtures (valid and invalid, each invalid with its expected keyword), `tools/contracts/test_acc01_account_session.py`, the INVENTORY section C-9 with the migration note, and the regenerated Go, Pydantic and shape-refusal files.
- Why: design v3.2 section 13 says WEB writes the account and session shape first so the console and the portal merge it in.
- Risks, and how they are contained: a proof is only as safe as its verifier, which is slice 2; the contract has no member for a decision, a grant or an approval, and a test says so. The 9 provisional shape choices are listed under "Open questions".
- Tests added: E18 (origin bound), E24 (proof bound to one action), REQ-ACC-001, REQ-ACC-002, INV-12; `tools/contracts/test_acc01_account_session.py` plus both fixture folders through `validate.py`.
- Regression cases added: the invalid fixtures.
- Debt entries: none.
- Conflicts raised: see the PR body (CONFLICT block on `console-session.v1` carrying the SYNTHETIC flag; ruled by the Founder: do not edit it here).

## Adversarial QA
- Red seen failing: local only (`validate.py` named four fixture folders with no schema; five unit tests failed or errored), commit `317901528`. Red not observed in CI.
- Hand mutants, each caught: (1) `single_use` no longer const true; (2) the key pattern admits `trust.ed25519.N`; (3) the session schema allows extra members.
- Boundary cases covered by fixtures: empty roles, duplicate role, unknown role, unknown origin, non-UTC time, a list of action hashes, a Trust key, a missing key number, an unknown auth method, a second use is not a schema matter (slice 2).
- Try to break: a proof replayed on another session or origin, a proof after `expires_at`, an agent presenting a proof: all are verifier rules (stated in the schema description) and are slice 2 tests.
- `make codegen-check` OK; `tools/contracts` suite 1199 tests, 0 failures after regenerating `shape_refusals.json`. gitleaks: not run in this session.

## Pre-work for the next agent
- Exact next step: slice 2, `services/core/accounts/` with its CODEOWNERS line and one [OPEN] entry for the layout; interfaces for password hashing, second factor, session store and signer first, tests before code; propose the library (recommended argon2id, `golang.org/x/crypto`) in an [OPEN] entry with a vulnerability scan.
- Open questions (Founder): the proof lifetime, session length, lockout, code lifetimes and rate limits are Founder values (design 15); the shape choices that need a read: `roles` is a list (the console contract has exactly one role), `administrator` is a fourth role, `second_factor` is a boolean, `auth_methods` is `password` and `second_factor`, `source` is the constant `noema_account`.
- Files to read first: design v3.2 sections 6, 12B, 13 and 15.
- Do not touch: `console-session.v1.json`, `services/core/trust/` (no Trust code accepts a proof until the Steward records `accounts.ed25519.N`).
