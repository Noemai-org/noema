# SEC-15 · per-login secrets for every tenant login and power login (A112, DEBT-13)

# Session 2026-12-26 · SEC-15 (BO1, A2295 order: run the independent items in parallel)

## Audit (AGENTS 3a), at `origin/main`
| done_when | What `main` satisfied | Missing |
|---|---|---|
| tenant A's secret cannot authenticate as tenant B's role | nothing: `init.sh` gave all 36 tenant and power logins (six groups for each tenant) one password, `noema_tenant_login_password` (`deploy/compose/postgres/init.sh` before this PR) | built here: `power_logins/<group>__<tenant>`, one file each |
| no two logins share a secret | emitter logins (A4) and the policy publisher (A799) only | built here: init.sh refuses a missing, empty or shared power secret before it creates a role; secrets_local.sh makes 6 x tenants distinct files |
| DEBT-13 closed by EL with the evidence, or kept open with the gap named | open | evidence below; **EL closes it**, an agent never edits `debt.md` |

Overlap (3b): no open PR touches `deploy/compose/postgres/init.sh`, `secrets_local.sh`, `trust-dsn/` or `netcheck/profiles.py` that I found by file list; no stacking.

## Session summary
- What changed: `init.sh` (reads and checks `power_logins/<group>__<tenant>`, creates each login with its own secret, treats a stale `noema_tenant_login_password` only as a value no login may equal); `secrets_local.sh` (makes the files, no longer makes the shared password); `trust-dsn/init.py` (reads each login's own secret from `TRUST_DSN_POWER`, refuses two power logins with one secret); `docker-compose.yml` and `bench-stack.yml` (postgres and `trust-dsn-init` mount `secrets/power_logins` read-only, the shared Compose secret is gone); `netcheck/profiles.py` (no service holds the retired secret; only postgres and `trust-dsn-init` mount `power_logins`, the latter read-only and with no Compose secret; three new mutants); READMEs. No migration, so no tenant-table guard.
- Why: REQ-SEC-004, REQ-SEC-005; a leaked shared secret let one login act as several identities, which weakened the writer identity the Record carries (DEBT-13).
- Risks and containment: an existing database keeps its old roles with the old password: `init.sh` runs on an empty volume only, so `make reset` (or a new volume) is needed, the same as for every earlier role change. A bench run that mounts the old Compose secret no longer finds it. The core still holds all its DSNs in one process: the secrets are distinct, the process is not isolation (SoT §47.4 says so for signing as well).
- Tests added (REQ-SEC-004, REQ-SEC-005, INV-29): `test_init.sh` (real PostgreSQL 17.11 with pgsodium, CI only: 12 logins each connect with their own secret and with no other: not the retired shared password, not another group's, not the other tenant's; seven refusals), `test_init_publisher.sh` (recording stand-in: missing, shared and core-equal power secrets refused, runs locally), `test_secrets_local.sh` (12 distinct files, kept on a second run and when a tenant is added), `trust-dsn/test_init.py` (24 tests).
- Regression cases: the same tests.
- Debt entries: none new. DEBT-13: **evidence for EL's closure** is the CI run of the final head (the compose-scripts job's `test_init.sh` step is the proof; this note names it, it does not claim it).
- Conflicts raised: none.

## Red, then green
- Red `e1a0703ec` (tests only). Local, before the code: `test_secrets_local.sh` failed with `power_logins: want 12 files (six groups, two tenants), got 1`; `test_init_publisher.sh` failed because init.sh read the missing `noema_tenant_login_password`; `trust-dsn/test_init.py` as a non-root user failed 9 and errored 1 (first: the DSN carried the old shared password). `test_init.sh` has no local server (PostgreSQL 17.11 with pgsodium is built by CI); its red is the CI job of that head, read below.
- Green: see the PR body for the head and run links (A2323). The first claim above, "this head", was written before CI had run and is withdrawn; netcheck needs no Docker daemon and its self-test crashed at the first green (KeyError), fixed in `95deb12e3`.

## Adversarial QA (AGENTS 12)
- Hand mutants: (1) the DSN step's duplicate check removed: `test_two_power_logins_with_one_secret_stop_the_step` fails; (2) secrets_local.sh writes one value to every power file: `a power login shares a secret with another login`; (3) init.sh's "equals another secret" refusal turned off: `init.sh accepted: one secret for two power logins`; (4) the missing-file test turned off: survives, an equivalent mutant, because `cat` of a missing file stops `set -e` anyway, so the refusal still happens (and `test_init.sh` pins it). The netcheck rules were not run: no Docker here; CI's stack-check reads them.
- Boundary and fault: missing, empty, equal-to-core, equal-to-emitter, same-for-two-tenants, one-for-two-groups; a tenant added later keeps every existing secret; a second run keeps them.
- Try to break: a stale `noema_tenant_login_password` left in an old folder opens nothing and no login may equal it; a secret with a URL separator is refused by the DSN step; a login's secret never appears in output (`assertNotIn`).
- Not covered: `scram-sha-256` verifiers are salted, so equal passwords cannot be seen in `pg_authid`; sameness is checked on the files, before any role exists.

## Pre-work for the next agent
- Exact next step: read the compose-scripts and stack-check jobs at the final head; EL closes DEBT-13 with that run link or names the gap.
- Open questions (EL): none.
- Files to read first: `deploy/compose/postgres/init.sh`, `deploy/compose/trust-dsn/init.py`.
- Do not touch: `docs/poc/execution/debt.md` (`docs` repository; EL closes the entry).

## Session 2026-12-26 · SEC-15 · BO1: SR2's findings on noema#1922 (A2323)

| SR2 finding | Fix | Red commit | Green commit |
|---|---|---|---|
| 1 netcheck self-test crashes (KeyError 'secrets') | `setdefault("secrets", [])` in the old mutant | `57a159465` (mutants added; the crash was already red) | `95deb12e3` (557 of 557 caught locally) |
| 2 netcheck lets one power login's secret FILE be mounted by any service | rule tests the path component (`_has_component`); a bind of a database or key credential file is refused (`BIND_NEVER`); 5 new mutants, 5 not caught at red | `57a159465` (5 survivors) | `95deb12e3` |
| 3 empty or malformed power secret accepted | `init.sh` requires `^[A-Za-z0-9._~-]{16,}$`, the DSN step's own pattern | `2f7b6ed75` (4 cases, CI only) | `fef4112ee` |
| 4 service logins may share a secret | `init.sh` refuses duplicates among core, temporal, migrator, verify, evidence verify and superuser | `5cbd34310` (3 cases, CI only) | `bbeebc547` |
| 5 existing volume keeps the shared password | README says `make reset`; closure evidence must name a fresh volume | n/a (docs) | this commit |
| 6 docs and claims | README line 162 and "not the each login's own secret" corrected; the "Green: this head" claim withdrawn; the red `e1a0703ec` had no CI run and its PR comment is posted | n/a | this commit |

Not done, and why: SR2's non-blocking note 5 (passwords in `psql -v pw=` and `grep` argv) is a follow-up on the older pattern. The database cases (`test_init.sh`) need PostgreSQL 17.11 with pgsodium, so their first run is CI. The INV-29 rule "a database password mounted into the model service fails" is the netcheck self-test: planted as `the model holds the migration login's password as a Compose secret` and the others in the 5-plus-7 mutant list, each shown caught.

## Session 2026-12-27 · SEC-15 · BO1: rotation for an existing volume (BULK WAVE, Codex on noema#1922)
- Merged `origin/main` (82bfc3337) into the branch (`2e960efc5`, a push that only merges main).
- Red `eae02a906`: `test_rotate_logins.sh` (tests only; fails `rotate_logins.sh is not there`), wired into `compose-scripts.yml`. Green: `rotate_logins.sh` (`check` refuses mixed credentials, exit 3; `apply` is one transaction), README.
- Local run against a real PostgreSQL 16 cluster as the `postgres` user: suite ok; `--mutants` 7 of 7 caught (no transaction, one group skipped, check not refusing, no validation, a secret printed, pending counted as clean, no-retired-file passing). CI runs both on PostgreSQL 17.11.
- DEBT-13 stays OPEN: the rotation is proved on a throwaway old-layout cluster, not on the real Compose stack. EL closes it only on a run that brings the stack up on a fresh volume (or rotates an old one) and shows `check` exit 0.

## Session 2026-12-28 · SEC-15 · BO1: review sweep (all reviewers, head at push below)

Finding table. State is at this branch's head; the CI link is added to the PR body once the run at that head is read.

| Finding (reviewer, date) | Claim | State at the current head | Resolution |
|---|---|---|---|
| SR2 12-26, 1 to 6 | netcheck crash, mounted power-login files, malformed secret, shared service secrets, old volume, docs | fixed (SR2's own re-read of 12-27 09:51 confirms) | `compose` red `160892480584` at `8a98cd04e`, green `160894579433` at `dcf7e3020` |
| SR2 12-27 09:51, new 1 | PR body linked green jobs as the red | fixed in the PR body (the `compose` jobs `160892480584`, `160884978423` are the netcheck reds) | PR body, "Review findings" |
| SR2 12-27 09:51, new 2 and 12-27 17:45 earlier 2 | `e1a0703ec` has no CI run | answered: it is a tests-only red; its failing result is posted in the PR comment (local run, `test_secrets_local.sh`: `power_logins: want 12 files`); the commit never got a runner (A770 queue) | PR comment; SR2 decides whether that counts |
| SR2 12-27 17:45, new 1 | a secret whose first line is valid and whose second line is SQL passes `apply` and runs as superuser | fixed: `rotate_logins.sh` refuses any line break (exit 2) before building SQL; same gap closed in `init.sh` | red `a3e24faf3` (suite: "a valid first line with SQL after an embedded newline", plus the `injected` role check); mutant `apply-allows-a-line-break` caught |
| SR2 12-27 17:45, new 2 | `check` and `apply` succeed with `NOEMA_TENANTS` empty or unset | fixed: both exit 2 and say nothing was probed; README says only listed tenants are probed | red `a3e24faf3`; mutant `empty-tenant-list-is-success` caught |
| SR2 12-27 17:45, new 3 | mutant `s/exit 2/true/` caught by `cat`, not the pattern | fixed: the mutant now removes only the pattern line; 9 of 9 mutants caught | local run, PostgreSQL 16 |
| SR2 12-27 17:45, new 4 | README does not say how to run `apply` on the stack | fixed in words (the script is not mounted; copy it in); **not proved on the stack** | README |
| SR2 12-27 17:45, condition 5 | `core` green, out of Draft, SR2 re-read | `core` green at `28e8942ea`; Draft stays until SR2 reads | OPEN: SR2 |
| SR2 12-27, non-blocking | argv passwords in `init.sh` | open, follow-up on the older pattern (not this PR's diff) | none |
| Codex 12-27 00:35 and 10:46 | upgrade path, refusal on mixed credentials, tests for partial rotation and rollback, close DEBT-13 only on the real stack | answered once: https://github.com/Noemai-org/noema/pull/1922#issuecomment-8123006274 | DEBT-13 stays open: EL, real-stack run |
| SR 12-27 20:44 | counting read | not yet read at the current head | OPEN: SR |

The `init.sh` line-break case was seen failing locally (PostgreSQL 16: `init.sh created roles before refusing`) before the fix; it shares the green commit with the fix, so its red is local only (A770).

# Session 2026-12-28 17:10 WAT · SEC-15 · BO1 fork (Founder order of 28 Dec 2026)

- What changed ([#1922](https://github.com/Noemai-org/noema/pull/1922)): this section only. Ruling 7 (migration numbers): this PR adds no migration file (its files are under `deploy/compose/`, `.github/workflows/compose-scripts.yml` and this file), so it holds no number to renumber.
- The PR is marked Ready under the Founder's order of 28 Dec 2026, which overrides the "Draft until green" line of AGENTS section 11 for this wave. DEBT-13 stays open until EL has a run on the real Compose stack: the proof so far is a throwaway cluster.
- Attack pass (this session): read the PR's file list against the allowlist (compose scripts, `init.sh`, `rotate_logins.sh`, their tests, `netcheck/profiles.py`, the compose-scripts workflow); the earlier session's mutants (9 of 9 caught) and the line-break and empty-tenant faults stand. Not run here: the PostgreSQL-backed shell tests (no PostgreSQL 17.11 as a non-root user); CI runs them.
- Still open, with owners: SR's read (Tier 1: deploy and secrets); the independent migration read does not apply (no migration here); EL's real-stack run for DEBT-13; SR2's and SR's counting reads.

# Session 2026-12-29 · SEC-15 (README fix, EL)

## Session summary
- What changed: `deploy/compose/README.md`, the paragraph on `rotate_logins.sh`. It now says `check` needs `PGHOST` set to the container's own address on `data_net` (the official image trusts the unix socket and `127.0.0.1`, so a probe over either accepts any password and `check` would answer REFUSED on a correct volume); `apply` is run with `PGHOST` unset; and `check` needs a `noema_tenant_login_password` file in `NOEMA_SECRETS_DIR` or it exits 4. It also records what the first run on the real `postgres` service showed (fresh volume exit 0; old layout exit 3 then exit 0 after `apply`; the old password refused on 12 of 12 logins), and what was not shown.
- Why: the recipe as written gave a false REFUSED. Evidence: [docs#466](https://github.com/Noemai-org/docs/pull/466), session file `2026-12-28-1900-DEBT-13.md`.
- Risks: a documents-only change; no script, no secret, no value changed. The README does not claim DEBT-13 is closed: it stays open until SEC-15 is on `main`.
- Tests added: none (documents). The change describes behaviour the run observed; `test_rotate_logins.sh` is unchanged.
- Debt entries: none new. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when SEC-15 is on `main`, re-run the check on the merged head and close DEBT-13 in the docs register.
- Not shown on the 28 Dec run: the whole stack was not started, and the image was built from a temporary context with the sandbox CA added, not the repository's Dockerfile unmodified.
