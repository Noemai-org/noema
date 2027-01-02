# Session 2027-01-02 · SEC-16

## Audit (AGENTS §3a): what `main` already satisfies, and what was missing

| Item (from the request, and `anchor-aws.yml`'s header) | What `main` has | Missing |
|---|---|---|
| The workflow names `docs/security/anchor-aws-click-script.md` | `.github/workflows/anchor-aws.yml:2` names it; the file is not on `main` | the file |
| A check that proves the anchoring requirement | `deploy/spike/anchor-store/aws_check.py` (rows W1 to Z1), `test_aws_check.py` (9 tests, run by the workflow's `selftest` and `aws` jobs) | nothing |
| Policies that make the check pass | none on `main` | the three policies (writer, verifier, bucket) |
| A test of those policies | none | `test_anchor_policies.py` (13 tests) |

Overlap (AGENTS §3b): `origin/bench/BEN-39-model-route` (no open pull request found) also edits `deploy/spike/anchor-store/README.md` and `docs/security/README.md` (README rewrites). This branch is cut from `origin/main` and adds one bullet or row to each of those files, so a merge conflict, if any, is in those two READMEs only and resolves by keeping both. Nothing else overlaps.

## Session summary
- What changed: `docs/security/anchor-aws-click-script.md` (bucket, bucket policy, two IAM users, GitHub Environment, run, a row table, a failure table, limits, sources); `deploy/spike/anchor-store/test_anchor_policies.py` (13 tests), loaded by `test_aws_check.py` so the existing CI step runs it; one README line in each of `deploy/spike/anchor-store/`, `docs/security/` and `status/`.
- Why: the Founder is creating the test bucket and two IAM users; the script the workflow points at did not exist.
- Risks, and how they are contained: (1) AWS behaviour is from AWS's documentation and is UNVERIFIED until the first real run; the script says so and lists what each failing row would mean. (2) `RETENTION_DAYS`, `BUCKET_NAME` and `REGION` are the Founder's; none is chosen. The lifecycle values `1` and `1` are the smallest S3 accepts, are not safety settings, and are named as changeable. (3) A Compliance lock cannot be undone; the script says so at the step and in "What this does not prove".
- Tests added: 13 in `test_anchor_policies.py`. REQ-AUD-007. They read the policy text out of the script, model AWS's evaluation (explicit deny beats allow; a missing key never satisfies a positive operator; unknown operators fail the test), and check: every row W1 to V10 and Z1; writer put-only and verifier read-only over 30 actions on both resource kinds; each identity policy minimal with no bucket policy; the bucket policy holding when either identity policy is widened to `s3:*`; the model not vacuous; every row of `aws_check.py` in the script's table; the name examples against `_BUCKET` and `_REGION`; the Environment table against `anchor-aws.yml` and `aws_check.py`; no secret, key id or account id.
- Red first: commit `5abfe219b` ("red: the click-script policies tested ... script not written yet") fails with `FileNotFoundError` on the script (seen locally; `Ran 0 tests ... FAILED (errors=1)`). The green commit adds the script.
- Regression cases added: the mutants below.
- Debt entries: none.
- Conflicts raised: none.

## Adversarial QA (AGENTS §12)
Hand mutants of the script, each caught by a test (all run locally):

| Mutant | Caught by |
|---|---|
| writer policy also allows `s3:DeleteObjectVersion` | `test_each_identity_policy_is_minimal_on_its_own` |
| writer policy scoped to the whole bucket | `test_the_writer_is_put_only` |
| the `If-None-Match` deny applies to `GetObject` | `test_writer_rows` (W3) |
| the `Null` condition flipped | `test_writer_rows`, `test_the_bucket_policy_alone_keeps_each_identity_in_its_lane` |
| verifier policy loses `s3:GetObjectRetention` | `test_verifier_rows` (V5, V6) |
| verifier policy gains `s3:PutObject` | `test_each_identity_policy_is_minimal_on_its_own` |
| the transport deny inverted | four tests |
| the verifier deny turned into an allow | three tests |
| a 12-digit number in the text | `test_no_secret_and_no_account_id` |
| row W6 renamed in the table | `test_every_row_of_the_check_is_documented` |
| a secret listed as a variable | `test_the_environment_matches_the_workflow` |
| a refused bucket name listed as accepted | `test_the_names_the_check_accepts` |

Try-to-break: a writer that retries a put (W3 refuses it, W2 is a 412); a writer whose IAM policy is widened later (the bucket policy still denies, tested); a missing `s3:if-none-match` header (explicit deny); plain http (explicit deny, though the check only builds https); a verifier given write permission (fails V9 and the test); clock skew does not enter any policy. Not testable offline and named in the script: AWS's own 412, the lock refusals, the version id, the lifecycle behaviour.

`git diff --stat` is inside the files named above. gitleaks: see the pull request.

## Pre-work for the next agent
- Exact next step: the Founder follows the script and dispatches `anchor-aws` from `main`; record the run link and date here. If a row fails, use the script's failure table; do not weaken `aws_check.py`.
- Open questions (owner): `RETENTION_DAYS`, `BUCKET_NAME`, `REGION` (Founder). Whether to add the script and the new test file to the `paths:` of `anchor-aws.yml` so that a change to them triggers `selftest` (needs a `.github` edit, Tier 1, Founder approval; not done here).
- Files to read first: `docs/security/anchor-aws-click-script.md`, `deploy/spike/anchor-store/aws_check.py`.
- Do not touch: `aws_check.py` rules to make a policy pass; the bucket's lock.
