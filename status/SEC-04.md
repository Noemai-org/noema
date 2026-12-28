# SEC-04 · the control plane is separate from the data plane

# Session 2026-12-24 · SEC-04 · G2 · the outcome_e2e harness

## Session summary
- What changed (PR links): test code only, not yet a pull request. `services/core/adapters/outcome_e2e/policy_store_test.go`: the harness asks the database which login may publish a policy version and publishes as that login.
- Why: A1963 takes the publication right from Trust's runtime login (migration 0078, branch `fix/SEC-04-publish-revoke`). The harness published as that login. A change under `adapters/` and a change in the core are two pull requests (A1053), so this one merges first and passes with and without the migration.
- Risks, and how they are contained: the helper could publish by the wrong login; the database decides, and a login without the right is refused (ADV-14, in the next pull request).
- Tests added (REQ, INV, US or EC IDs): none; the seven tests that publish keep every assertion (REQ-TRU-005, REQ-EXE-001, US-08, US-20).
- Regression cases added: none.
- Debt entries: none. The Trust branch of the helper can go once migration 0078 is on `main`.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: merge this, then `fix/SEC-04-publish-revoke`, which contains it.
- Open questions (owner): none.
- Files to read first: `services/core/adapters/outcome_e2e/policy_store_test.go`.
- Do not touch: merged migrations.

# Session 2026-12-24 · SEC-04 · G2 · only the operations path publishes a policy

## Session summary
- What changed (PR links): branch `fix/SEC-04-publish-revoke`, not yet a pull request; it contains `test/SEC-04-e2e-operator-publisher`, which merges first.
  - Migration `0078_policy_publish_control_plane.sql`: Trust's role loses INSERT on `policy_publication`. A policy version is recorded only by `policy_publish_t`, called by the tenant's admin emitter login for its own tenant.
  - `trust/policystore`, `cmd/policypublish`: publish as that login, signed as `admin` (`POLICY_PUBLISHED` was signed as `core-trust`). `ErrNotOperator` is the refusal of any other login.
  - Bench (`deploy/`, DEBT-63): the `policy-publish` one-shots and the policy publisher helper hold the admin emitter login and the admin key, and neither Trust's login nor its key. The two steps that write those files, and a new `tenant-init-admin` that registers the admin public key, are in every bench stack. The core mounts neither volume.
- Why: A1963, OD-P-262, BD-05, REQ-SEC-006: the core's runtime process held a login that could publish the policy it decides under.
- Risks, and how they are contained: a bench stack whose volumes predate this has no admin login, so `policy-publish` fails and the core does not start: `make reset` first (written in the Makefile and the compose README). A fresh CI stack is not affected. Residual: every admin emitter login may call the other operator functions too (kill switch, brakes, connector qualification), so the publisher helper's login is separate, not narrower.
- Tests added (REQ, INV, US or EC IDs): `platform/db/authorisation_matrix_test.go` (ADV-14, REQ-SEC-006, REQ-SEC-004, INV-12); `trust/policystore/store_test.go` (`TestTheOperatorsReadAnswersForItsOwnTenantOnly`, `TestOnlyTheOperatorPublishesAndExecutionReads`); a Trust login refused by `cmd/policypublish`; 11 netcheck mutations marked SEC-04.
- Regression cases added: `platform/db/authorisation_matrix_test.go`, committed before the fix.
- Debt entries: DEBT-63 can close for the Trust right; its residual is above.
- Conflicts raised: none.

## Audit
| done_when item | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| "Authorisation matrix test passes (ADV-14)": HTTP | `edge/authz_matrix_test.go`; `cmd/ops/opslistener/*_test.go` | nothing | no HTTP route publishes a policy or rotates a key (rows 4 and 5 of `docs/security/control-plane-authz-matrix.md`): both are one-shot commands |
| The same, at the database: policy publish | Trust's login could insert | every runtime login is refused by a row and by the function; the operator's login publishes, for its own tenant only; the catalogue gives no other role the right | nothing |
| Kill switch | the functions of 0042 and 0055 | every runtime login is refused; the Verifier may engage and never clear | nothing |
| Key rotation | the functions of 0006 and later | every runtime login, and the operator's, is refused: a key is registered or retired by the owner only | nothing |

## Overlaps with open pull requests
- `cmd/core/rcv06_rig_test.go` and `rcv04_g2_partial_test.go` are edited by several open branches; here one block changes in each.
- Open branches that add a test inserting a publication as Trust's login fail after this merges and need `testpg.PublishPolicyAt`: `cmd/core/wire_handoff_world_test.go`, `wire_handoff_trust_test.go`, `mem01_world_test.go`, `cap01_ec_e08_test.go`.

## QA
- Red first, seen failing locally, not in CI: `authorisation_matrix_test.go:105: trust_rw: publish a policy by a row: got <nil>, want a refusal (42501)`.
- One assertion changed because the right moved: `function_privileges_test.go` wanted EXECUTE on `policy_version_key` for `trust_rw`; it now wants it for `record_append` and refuses `trust_rw` and `record_emitter`.
- Hand mutants of the migration, 6 of 6 killed: Trust keeps INSERT; the function does not compare the tenant; EXECUTE for everybody; EXECUTE for Trust as well; Trust keeps `policy_version_key`; the operator's read open to every emitter. The fourth and the last survived the first run (the function itself still refused, or returned nothing), so the catalogue check and the matrix gained a row each.
- Bench: `docker compose config` of every profile and overlay passes `netcheck/profiles.py`; its self-test catches 496 of 496 mutations; `init.sh` and `provision-tenants.sh` ran against a real PostgreSQL (`test_init.sh`) and the publisher's login against the recording stand-in. No container was started: Docker was not used, so a live `make bench-up` is still to be seen.
- gitleaks: clean over the range. Not run: the full CI.

## Pre-work for the next agent
- Exact next step: merge the harness branch, then push this one and watch one bench run.
- Open questions (owner): whether the ops listener gets a policy publish route (Architect); a login narrower than `admin` for the publisher helper (Architect).
- Files to read first: `services/core/migrations/0078_policy_publish_control_plane.sql`, `services/core/platform/db/authorisation_matrix_test.go`.
- Do not touch: merged migrations.

# Session 2026-12-24 19:10 WAT · SEC-04 (SR2's condition 9)

## Session summary
- What changed (PR noema#1761): `TestTheGuardRefusesAnEmitterLoginThatIsNotTheAdmin` kills the mutant that survived SR2's read (the guard without `l.emitter = 'admin'`). It passes on the code as it was: a second lock got its test, so there is no red commit. Row F9 of `docs/security/data-flow.md` names the policy publisher.
- Regression cases added: none (no defect). Debt entries: none. Conflicts raised: none.
