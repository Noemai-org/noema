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

## Session 2026-12-31 (second) · WEB · slice 2, the accounts package
## Session summary
- What changed: `services/core/accounts/` (settings, types, ports, sign-in, sessions, fresh-sign-in proof, recovery, README, boundary test), the doubles (now in `doubles_test.go`), the CODEOWNERS line. Stacked on [noema#2085](https://github.com/Noemai-org/noema/pull/2085).
- Why: design v3.2 sections 6 and 12B; slice order of the Founder's message of 31 Dec 2026.
- Risks, and how they are contained: the stores are specified atomic but only tested in memory (a real store and its migration are the next slice); no Trust code accepts a proof (needs the Steward's decision entry for `accounts.ed25519.N`).
- Tests added (REQ-ACC-001, REQ-ACC-002, INV-12, E18, E24, BD-05): settings, sign-in shape, same answer and same work for unknown and wrong, lockout and its end, second factor, origin binding and expiry, proof issue, signature over label and canonical body, nine proof refusals, key-identity refusal, recovery (reply, single use, expiry, sessions ended, mail failure hidden, unverified account), and two import-boundary tests.
- Regression cases added: the refusal tables above.
- Debt entries: none. Conflicts raised: none new.

## Adversarial QA (slice 2)
- Red seen failing: local only, commit `1fb80b0a6` (the package did not exist); red not observed in CI.
- Hand mutants, each caught: origin check removed; proof spend removed; any key ID accepted; proof expiry removed; recovery no longer ends sessions.
- Real documents: the session and proof the service emits validate against `account-session.v1` and `fresh-sign-in-proof.v1` with `tools/contracts/validate.py --instance` (0 errors each).
- Boundary and fault cases: empty or non-hash action, wrong and absent second factor, another session, another origin, another action, a changed action, a key that is not the accounts key, not single use, a second use, an expired proof, an expired link, a short password, a failed send.
- Try to break: replay a proof on another action (refused, not burned); a stranger learns whether an account exists (same error, same password work, same reply; the residual timing of the mail send is recorded in the README); an agent presenting a console session on the developer origin (refused).
- `go vet`, `gofmt`, `go test -race ./accounts/...` and `python3 -I tools/lint/run.py` pass locally. gitleaks not run.

## Founder values proposed (AGENT-16): one table, no default in code
Every value below is a proposal with no external source. `values()` in `doubles_test.go` uses them only as test inputs.

| Setting | Proposed | Why |
|---|---|---|
| `SessionLifetime` | 8 hours | one working day; a new sign-in the next day |
| `ProofLifetime` | 5 minutes | the same as the approved bench value for operator re-authentication age for override (design 15) |
| `RecoveryLifetime` | 30 minutes | long enough to open a mail, short enough to be useless later |
| `LockoutThreshold` | 5 failures | one account, counted in the window below |
| `LockoutDuration` | 15 minutes | the window in which failures count and the time a locked account stays locked |
| `MinPasswordLength` | 12 characters | a length rule only, no composition rules |
| `MaxPasswordLength` | 128 characters | only a bound on the work a hash does; no external source |
| `MaxEmailLength` | 254 characters | only a bound on a lookup; no external source |
| Sign-in rate limit (routes slice) | 10 attempts per minute per address and per source | a limit the routes enforce; not in this package |
| Second-factor code lifetime (when the library is chosen) | set by the library's standard | no value proposed until a library is |

## Pre-work for the next agent
- Exact next step: slice 3, the Postgres stores (a migration with the accounts tables, their own database role, unique constraints for the spent proof and the single-use link, tenant isolation test `TestEveryTenantTable`), then the routes and cookies, then the pages. Propose the password and second-factor libraries in [OPEN] entries.
- Open questions (Founder): the values above; the Steward's decision entry for `accounts.ed25519.N`.
- Files to read first: `services/core/accounts/README.md`, design v3.2 sections 6 and 12B.
- Do not touch: `services/core/trust/`, `console-session.v1.json`.

## Session 2026-01-01 · WEB · review fixes on [noema#2093](https://github.com/Noemai-org/noema/pull/2093) (SR: NOT READY)
## Session summary
- What changed: the test doubles moved from a non-test package into `doubles_test.go` (no production file builds `clock.Manual` or a fixed-seed key, TEN-05 and INV-21; the random test key replaces the fixed seed); a proof is checked against its session (`SessionByID`: not revoked, not ended, same origin, same account); `MaxPasswordLength` and `MaxEmailLength` are Founder values checked before any lookup or hashing; recovery is one transaction (`ReplacePassword`); a recovery request does the same port calls for a known and an unknown address (decoy record and decoy message).
- Tests added (REQ-ACC-001, REQ-ACC-002, E24, INV-21): proof refused after its session is revoked or gone; over-long address and password; atomic recovery (a failed write leaves the session and the password); equal work for known, unknown and unverified addresses; a decoy link is never accepted; no test double in a production file.
- Red seen failing: local only, commit `52ff53cfd`; red not observed in CI. Hand mutants caught: session check removed, decoy skips the store, length limit removed.
- `TestTEN05TheSimulatedClockIsBuiltOnlyInTestFiles`, `go vet`, `gofmt`, `go test -race ./accounts/` and `tools/lint/run.py` pass locally. gitleaks not run.

## Session 2027-01-01 · WEB · slices 3 to 6 (Postgres, routes, invitations, argon2id, production wiring)
## Session summary
- What changed ([noema#2093](https://github.com/Noemai-org/noema/pull/2093), base now `main`; [noema#2085](https://github.com/Noemai-org/noema/pull/2085) has merged):
  - `migrations/0241_accounts.sql` (a placeholder number above main's 0240; the merging PR renumbers, A34): six accounts tables held by no role, and the `accounts_*` SECURITY DEFINER functions, executable by `accounts_rw` only (OD-P-402, approved for a draft build).
  - `accounts/pgstore`: every store port over the functions. `accounts/httpapi`: the routes under `/accounts/v1/`, the `__Host-` cookies, CSRF double-submit, origin allow-list, bounded JSON bodies, one refusal answer, and a fail-closed limiter. `accounts/invite.go`: invitations and sign-out. `accounts/argon2hasher`: argon2id from `golang.org/x/crypto` (already in go.mod) behind `PasswordHasher` (OD-P-363, draft build).
  - `cmd/core/compose_accounts.go`: the production wiring. Three settings switch it on (`NOEMA_ACCOUNTS_SETTINGS_FILE`, `NOEMA_ACCOUNTS_DSN_FILE`, `NOEMA_ACCOUNTS_PUBLIC_KEY_DIR`); with none the core is unchanged. Every Founder value is in the settings file, none has a default, an unknown field is refused. The signer (a managed key service) and the mailer (OD-P-364) are seams: while either is missing the routes are not mounted and `/readyz` names "accounts: signer" or "accounts: mailer". The second factor is a verifier that accepts no code (no library approved), so an enrolled account cannot sign in.
  - `deploy/compose`: the `accounts_rw` login and secret in `init.sh`, `secrets_local.sh`, `docker-compose.yml`, `test_init.sh`.
- Tests (REQ-ACC-001, REQ-ACC-002, REQ-SEC-004, INV-12, BD-05, AGENT-16, E18, E24): store tests against PostgreSQL 16 (digest lookup, proof spent once under concurrency, single-use recovery and invite, decoys, atomic password replace, `accounts_rw` reaches only the functions); route tests (CSRF, origin, body bound, cookies, one refusal); argon2 tests; the composition tests in `cmd/core/compose_accounts_test.go` (nothing configured, partial settings, a missing or misspelt Founder value, the signer and mailer gaps, a foreign origin refused).
- Red seen failing: the composition tests are commit `red: the accounts composition tests` (they do not build before `compose_accounts.go`). Local only; red not observed in CI (queue rule, A770).
- Hand mutants caught: session check removed; decoy skips the store; length limit removed; CSRF compare disabled; session cookie HttpOnly off; routes mounted despite a gap (4 failures).
- Passing locally: `go vet`, `gofmt`, `go test -race ./accounts/...`, `go test ./platform/db -run 'TestEveryTenantTable|TestEverySecurityDefiner|TestEveryFunctionThat|TestNoMigration'` on PostgreSQL 16, `python3 -I tools/lint/run.py`, `TestTEN05`, the `TestAccounts*` tests of `cmd/core`.
- NOT RUN here: `deploy/compose/postgres/test_init.sh` (this container's PostgreSQL has no `pgsodium`; CI does), the `pgsodium` tests of `platform/db`, and `govulncheck` (`vuln.go.dev` is blocked by the network policy). No safety claim is made for the new use of `golang.org/x/crypto` until `cd services/core && govulncheck ./...` is run by someone whose network allows it.
- Debt entries: none new. Conflicts raised: none.

## Founder values (every one is a field of the settings file; no default in code)
| Value | Where | Note |
|---|---|---|
| session, proof, recovery, invite lifetimes; lockout duration and threshold | `accounts.Settings` | see the table of the first session |
| minimum and maximum password length, maximum address length | `accounts.Settings` | bounds work before a hash |
| allowed origins, maximum body bytes, trusted proxy header | `httpapi.Config` | |
| sign-in and recovery limiter: window, maximum, maximum keys | `httpapi.Config` | fails closed when the key table is full |
| argon2id memory, iterations, parallelism, salt and key bytes | `argon2hasher.Params` | refused at zero |

## Pre-work for the next agent
- Exact next step: the Steward records `accounts.ed25519.N` (OD-P-368); the Founder picks the key service (the signer) and the mail tool (OD-P-364, OD-P-365); the wiring then needs only `AccountsSeams` filled in `liveDeps`. Renumber `0241` at merge.
- Files to read first: `cmd/core/compose_accounts.go`, `accounts/README.md`, `accounts/pgstore/README.md`, `accounts/httpapi/README.md`.
- Do not touch: `services/core/trust/`, `console-session.v1.json`.

## Session 2027-01-02 · WEB · SR findings on [noema#2093](https://github.com/Noemai-org/noema/pull/2093) (NOT READY)
- `init.sh` revokes schema `public` from PUBLIC, so `accounts_rw` could not reach its functions. Migration 0241 now has `GRANT USAGE ON SCHEMA public TO accounts_rw` (the login still holds no table privilege). Test first (red, commit `red: accounts_rw under the schema public revoke…`): `TestAccountsRWWorksWhereSchemaPublicIsRevokedFromPublic` revokes the schema from PUBLIC and fails without the grant ("function accounts_create(...) does not exist"), passes with it.
- `accounts_session_put` no longer takes roles from the caller: it stores the account's own roles (`TestASessionStoresTheAccountsOwnRolesNotTheCallers`, red then green). The parameter is gone from the function, the grants and `pgstore.Put`.
- `adapters/outcome_e2e/pitr_test.go`: `accounts_rw` added to `pitrRoles` (the migration now grants to it); the pitr test passes. `deploy/compose/postgres/test_init_publisher.sh` and `deploy/compose/README.md` now name the `accounts_rw_password` secret.
- Passing locally: `go vet`, `gofmt`, `go test -race ./accounts/...`, the tenant guards on PostgreSQL 16, the pitr test, `tools/lint/run.py`. Not run here: `test_init.sh` and `test_init_publisher.sh` (no `pgsodium`), gitleaks.

## Session 2027-01-02 · WEB · Founder configuration decision of 2 Jan 2027 (my row)
- The amended table itself did not reach this session: the message named the topics (argon2id, lifetimes, sign-in throttling, sessions, open sign-up flag, local-only breached check) and no values, and the table is not in docs or on the PR. I changed no value and invented none. Each topic maps to a field, and a field without a value stays a refusal to start.
- Already fields with no default (earlier slices): argon2id cost (`argon2.*`), session, proof, recovery and invite lifetimes, lockout threshold and window, password and email lengths, and the sign-in and recovery throttles (`sign_in_limit`, `recovery_limit`).
- New, test first: `open_sign_up` (`Settings.OpenSignUp`, `Service.SignUpOpen`; absent means closed, OD-P-367) and a local breached-password check: `accounts.BreachList`, `NewBreachList` over a file of lowercase hex SHA-256 lines (`breach_list_file`), refusing a listed password on recovery and on an invitation with `ErrPasswordBreached` and keeping the link. A malformed or unreadable list stops the build. Nothing reaches a network. Hand mutant (check skipped on recovery) caught.
- Named gaps: (1) the session idle limit is not built: it needs a last-seen write on every session read, a change to migration 0240's functions and a Founder value; (2) no open sign-up path exists behind the flag, so setting it true opens nothing; (3) with no `breach_list_file` no breached check is made, and the list itself is the Founder's to supply; (4) the table's values.
- Passing locally: `go vet`, `gofmt`, `go test -race ./accounts/...`, `TestAccounts*` in `cmd/core`.

## Session 2027-01-02 · WEB · Founder values of 2 Jan 2027 (R27) built
- Values are required settings-file fields with no default in code; tests inject their own. The figures below are the Founder's, not mine, and none is written in code.
- Built, test first (the tests were written before the code and did not compile or failed until it existed: local only, red not observed in CI, with no separate red commit for this round):
  - argon2id: `argon2.max_concurrent` (required; WEB recommends 2 to 4), `NeedsRehash`, the hash stores its parameters, rehash at the next successful sign-in through `accounts_upgrade_hash` (conditional, ends no session); failure is reported as event `rehash_failed`.
  - Sessions: absolute lifetime (existing) and idle limit `session_idle_ms` with a last-seen write on every live read (`accounts_session_touch`, migration 0240 changed; **EL re-read needed**); at most `max_sessions_per_account`; over it the sign-in (credentials proved) is refused with 409 `session_limit` and the list to choose from (no token hash), a chosen `end_session_id` ends that one and logs `session_ended`; nothing is evicted silently.
  - Throttling: failures counted per account and per source (hash of the address; table `account_failure.source_hash`), cooling-off at the threshold for the window, never a hard lockout (another source still signs in). The per-source rate limit on password attempts is the existing `sign_in_limit` (Founder's figure; WEB proposes 100 per 15 minutes as the starting point: `window_ms 900000, max 100`). The accounts routes are the only routes behind it: the emergency stop route is not one of them and is never behind these limiters.
  - Recovery emails: `recovery_email_limits` (list of windows, keyed by a digest of the address; 3 per hour and 10 per day are the Founder's figures), over the cap the reply is the same and nothing is sent.
  - TOTP: `accounts/totp` (period and skew required; each code single use, atomic; right, wrong, reused, skew tests and a race test). The library is **not** in go.mod and is not wired: `noSecondFactor` stays in `cmd/core` until the Founder approves `pquerna/otp`.
  - Breached check: local only. `breach_list_format` `sha256` or `pwned_sha1` (the public Pwned Passwords offline form), `breach_list_file`.
  - Open sign-up: setting renamed `sandbox_open_signup` (absent means closed).
  - `tools/ci/check_pr_trace.py` accepts ACC and WEB (test added).
- Hand mutants caught: a used TOTP code accepted again, the per-address email cap removed, the idle check removed, the session limit removed, the per-source key removed, the rehash removed. NeedsRehash without the not-argon2id branch is an equivalent mutant (zero parameters already differ).
- Named gaps (not built, each waits on a Founder value or a decision): (1) the email code with "5 verify attempts then burned": there is no short email code in the service today, only long random links, so no attempt counter exists; (2) the open sign-up path itself and its 5 per source per hour limiter (`sandbox_open_signup` only reads the flag); (3) progressive delay before the cooling-off (only the cooling-off is built); (4) TOTP secret storage and enrolment (no table, no route) and the library; (5) the breach list file is not supplied; (6) `govulncheck` NOT RUN.
- Not run here: `test_init.sh`, `test_init_publisher.sh`, the pgsodium DB tests, gitleaks.
- The accounts tests and comments still cite OD-P-402 for the `accounts_rw` login; the docs entry is OD-P-419 after the Steward's renumbering. Renumbering the comments is a follow-up for the Steward's ruling (R46).

# Session 2027-01-02 · ACC-01 (rulings R47, R54, R55; Founder's approval of pquerna/otp and Resend)

## Session summary
- What changed ([noema#2093](https://github.com/Noemai-org/noema/pull/2093)):
  - `github.com/pquerna/otp v1.5.0` added to go.mod and used only to compute a code (`accounts/totp/otpgen`, RFC 6238 vectors).
  - TOTP secrets sealed with AES-256-GCM (`accounts/totp/seal`, key IDs, rotation, account ID as AAD), stored in `account_totp` (migration 0241), enrolment (`totp.Enroller`, `/second-factor/begin` and `/confirm`), a used code spent by primary key.
  - Emailed recovery code: 8 digits, RecoveryLifetime, single use, 5 attempts then burned (`account_reset_code`, `accounts_code_verify` locks the row); `/recovery/complete-code`.
  - Progressive sign-in delay: DelayBase doubling to DelayCap per account and source; an attempt inside the delay is refused, is not counted and is refused even with the right password.
  - Open sign-up behind `sandbox_open_signup` (off: the route is not mounted): an administrator invitation into a new workspace through a `WorkspaceProvisioner` seam, 5 per source per hour from `sign_up_limit`.
  - Roles change: administrator of the same workspace, a fresh proof bound to the exact change (`RolesActionHash`), not on self, the target's sessions end, audit rows (`account_role_audit`), the database re-checks all of it (`accounts_set_roles`).
  - Every origin mounted by host (`origins` list); per-origin limiter state.
  - Resend mailer (`accounts/resendmail`): bounded queue, plain text, redirects never followed, key from a file, fake-server tests. The composition builds it from a `mailer` block and starts its worker.
  - R54: `OperatorToken` exchanges a fresh proof for an EdDSA JWS under the accounts key with the claim names of `trust/operator`; `/operator-token`; config block `operator_token`.
- Risks: the operator verifier (`trust/operator`) accepts ES256 only. Until it accepts this EdDSA key for sandbox tenants (Tier 1, not mine) a minted token is refused there. Nothing in Trust accepts an accounts assertion (OD-P-368).
- Tests added: accounts (`code_test`, `features_test`, `operator_test`), `totp/*`, `resendmail`, `httpapi/features_test`, `pgstore_test` (code rows, sealed rows, roles), `cmd/core` compose tests (origins, sign-up flag, mailer block, second-factor block, operator block).
- Mutants caught: delay removed, self roles change, cross-workspace roles change, sign-up flag ignored, decoy mailed, redirect followed, origin check removed, jti not the proof. Equivalent: the delay cap's in-loop guard (overflow protection only).
- Debt / named gaps:
  - `Session.StepUpProof` does not exist on main or on any remote branch I searched; I did not invent it. Needs the Steward to say which Session and field.
  - The signer seam is still unsupplied: the managed signer needs a provider the Founder has not chosen, so `/readyz` still names `accounts: signer`.
  - The mailer queue is in memory (a message queued at shutdown is lost). Resend's open and click tracking is a domain setting the Founder sets off in the dashboard.
  - No workspace provisioner exists (SBX): open sign-up names it as a gap when the flag is on.
  - Roles changes are audited in `account_role_audit` and the log; no Record event (accounts holds no Record writer).
  - Migration 0241 (highest on main is 0240): renumbered at merge (R47). Not run here: `test_init.sh`, `test_init_publisher.sh`, the pgsodium tests, govulncheck, gitleaks (CI).

## Pre-work for the next agent
- Exact next step: supply the signer and the workspace provisioner; add EdDSA-for-sandbox to `trust/operator`; decide the `Session.StepUpProof` field.
- Do not touch: `trust/`, `console-session.v1`.
