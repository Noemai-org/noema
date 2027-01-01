# SEC-24: the dispatch of the AWS KMS sign-and-verify check (A2402)

Updated 2026-12-29. Owner: IO. All data is SYNTHETIC. The drill is NOT RUN: no account exists.

## Session 2026-12-29 · SEC-24

- What changed: `.github/workflows/g3-kms-drill.yml`, workflow_dispatch only, permission `contents: read`, Environment `kms-drill`. Outside the allowlist of the task card of [#1691](https://github.com/Noemai-org/noema/pull/1691), so it is its own pull request (A2402: it does not hold [#1691](https://github.com/Noemai-org/noema/pull/1691)). SR reads it (`.github`).
- The secrets `KMS_DRILL_ACCESS_KEY_ID` and `KMS_DRILL_SECRET_ACCESS_KEY` are named and do not exist. Nothing else reads them. No credential is anywhere in the repository.
- The test it runs, `TestRealProviderSignVerify`, and the runbook `docs/runbooks/kms-real-provider-drill.md` are in [#1691](https://github.com/Noemai-org/noema/pull/1691). Until it merges, the job stops with NOT RUN (it checks the test file is on the commit and that it runs from main).
- Attacked: a run from a branch (refused); a missing secret or variable (each named, refused); the credential file is mode 0600 and removed on exit by a trap; the token cannot write; no step prints a secret (the secrets reach only the one step's env, never the command line); no pull_request trigger, so a fork cannot reach the Environment.
- Not done: the account, the key, the IAM user, the budget alarm, the Environment and its secrets (the Founder's); the real run.

# Session 2026-12-30 · SEC-24 (IO, red cleared)

checks was red at head 860aaa0ea: (1) check_secret_refs: the workflow's two secret names were not in .env.example (names added, no value); (2) test_workflow_concurrency: the dispatch workflow's group must be unique per run (the group now ends in the run id).
