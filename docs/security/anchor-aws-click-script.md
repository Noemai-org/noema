# Anchor store on AWS: the click script for the test bucket

Date: 2027-01-02 · Status: draft for the Founder to follow once; every statement about what AWS does is UNVERIFIED until `aws_check.py` has passed against the real account (its own rule), and the first run is the verification

## What this is for

The Record's chain-head anchors need a write-once store that the runtime cannot rewrite. This script sets up the **test** bucket and the two **test** identities that the workflow [`anchor-aws.yml`](../../.github/workflows/anchor-aws.yml) and [`deploy/spike/anchor-store/aws_check.py`](../../deploy/spike/anchor-store/aws_check.py) use to prove it: a put-only writer that can add an anchor and never replace, delete or shorten it, and a read-only verifier that still sees it. The production writer key is never put in GitHub, and nothing here is the production store (that sits in an account whose credentials the runtime operator does not hold; an account decision this script does not make).

All objects the check writes are SYNTHETIC and live under `ci-probe/`.

## Tasks and requirements

SEC-14 (evaluation, done), SEC-16 (anchoring confirmed running), REC-07 (the anchor publisher); REQ-AUD-007. The policies below are tested, as text, by `deploy/spike/anchor-store/test_anchor_policies.py` against every row of `aws_check.py` (see "What each row of the check needs"). That test does not call AWS.

## Three values you choose, and what this script will not choose

| Value | Rule | Chosen by |
|---|---|---|
| `BUCKET_NAME` | 3 to 63 characters; lower-case letters, digits and hyphens only; starts and ends with a letter or digit; unique across all of AWS. Use hyphens, not dots. See the examples below. | Founder |
| `REGION` | One AWS region code shaped like `eu-west-1`, `us-east-2` or `ap-southeast-1`. The check refuses any other shape before it sends a request. | Founder |
| `RETENTION_DAYS` | The default Compliance retention, in whole days. The smallest S3 accepts is 1. **Nobody, the root user included, can remove or shorten it once an object has it**, so for a test bucket keep it short. This script does not pick it. | Founder |

What the check's own validators accept (`aws_check.py`, `_BUCKET` and `_REGION`); the test runs every line against the real patterns:

```text name-examples
bucket accept: anchor-test-7k2q9m
bucket accept: noema-anchor-test-01
bucket refuse: Anchor_Test
bucket refuse: ab
bucket refuse: anchor..test
bucket refuse: -anchor-test
region accept: eu-west-1
region accept: us-east-2
region accept: ap-southeast-1
region refuse: EU-WEST-1
region refuse: europe
region refuse: eu-west
```

The endpoint is always `https://s3.<REGION>.amazonaws.com`, built from `REGION`; there is no override, so the bucket must be in that region.

## Before you start

- Sign in to the AWS console as an administrator of the **test** account, not with keys you use elsewhere. Use the region selector (top right) to choose `REGION` and leave it there for every step.
- AWS moves console labels. The labels below are the ones AWS's documentation uses on 2027-01-02. If a label or a default differs from what is written here, stop and ask: do not pick a different setting to make the page accept you.
- Never paste an access key, a secret key, or the value of any GitHub secret into a chat, an issue, a pull request, a file or this script. The two secret keys go straight from the AWS page into GitHub (Part 4) and nowhere else.

## Part 1: the bucket

1. Open **S3**, then **Buckets**, then **Create bucket**.
2. **Bucket type**: General purpose. **Bucket name**: `BUCKET_NAME`. (`AWS Region` shows `REGION`.)
3. **Object Ownership**: ACLs disabled (recommended).
4. **Block Public Access settings for this bucket**: leave **Block all public access** ticked.
5. **Bucket Versioning**: Enable. (Object Lock works only on a versioned bucket; the check row V8 fails without it.)
6. **Default encryption**: Server-side encryption with Amazon S3 managed keys (SSE-S3). Do not choose a KMS key: the two identities below hold no KMS permission and a KMS-encrypted put would be refused.
7. Open **Advanced settings**. Under **Object Lock**, choose **Enable**, and tick the box that acknowledges that enabling Object Lock permanently allows objects in this bucket to be locked. **Do it now, at creation, so no object is ever written unlocked. Once Object Lock is on it cannot be switched off.**
8. **Create bucket**.
9. Open the bucket, then the **Properties** tab, then the **Object Lock** card, then **Edit**.
   - **Default retention**: Enable.
   - **Default retention mode**: **Compliance**. Do not choose Governance: a Governance lock can be lifted by anyone holding `s3:BypassGovernanceRetention`, and the check row V5 requires `COMPLIANCE`.
   - **Default retention period**: `RETENTION_DAYS`, in **Days**.
   - Tick the acknowledgement, then **Save changes**.
10. Open the **Management** tab, then **Lifecycle rules**, then **Create lifecycle rule**.
    - **Lifecycle rule name**: `expire-ci-probe`.
    - **Choose a rule scope**: Limit the scope of this rule using one or more filters. **Prefix**: `ci-probe/`.
    - **Lifecycle rule actions**: tick **Expire current versions of objects** and **Permanently delete noncurrent versions of objects**. Leave the other boxes unticked.
    - **Days after object creation**: `1`. **Days after objects become noncurrent**: `1`. Leave **Number of newer versions to retain** empty.
    - Tick the acknowledgement, then **Create rule**.
    - Why these work under a lock: S3 lifecycle may add delete markers to a locked object, but it cannot delete a locked version; it deletes the version only after the retention ends (AWS, "Object Lock considerations"). The two `1` values are the smallest S3 accepts and are not safety settings; the lock is the protection. The Founder may change them.

## Part 2: the bucket policy

Open the bucket, then **Permissions**, then **Bucket policy**, then **Edit**. Replace `<BUCKET_NAME>` in the text below (four places, in every `Resource`) with the real bucket name, paste, and **Save changes**. The policy names the two users by their IAM user names, so it can be saved before they exist, and it holds no account id.

It has two jobs. `DenyWriterPutWithoutIfNoneMatch` is what makes a second put to an existing key impossible for the writer (row W3): AWS's own documented way to enforce conditional writes is a Deny on a missing `s3:if-none-match` header. The other three statements keep each identity in its lane even if someone later widens its IAM policy (the test widens both to `s3:*` and checks the denies still hold). `aws:username` is set for IAM users only, which is what the two identities are.

```json bucket-policy
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "DenyInsecureTransport",
      "Effect": "Deny",
      "Principal": "*",
      "Action": "s3:*",
      "Resource": ["arn:aws:s3:::<BUCKET_NAME>", "arn:aws:s3:::<BUCKET_NAME>/*"],
      "Condition": {"Bool": {"aws:SecureTransport": "false"}}
    },
    {
      "Sid": "DenyWriterPutWithoutIfNoneMatch",
      "Effect": "Deny",
      "Principal": "*",
      "Action": "s3:PutObject",
      "Resource": "arn:aws:s3:::<BUCKET_NAME>/*",
      "Condition": {
        "StringEquals": {"aws:username": "anchor-test-writer"},
        "Null": {"s3:if-none-match": "true"}
      }
    },
    {
      "Sid": "DenyWriterEverythingButPut",
      "Effect": "Deny",
      "Principal": "*",
      "NotAction": "s3:PutObject",
      "Resource": ["arn:aws:s3:::<BUCKET_NAME>", "arn:aws:s3:::<BUCKET_NAME>/*"],
      "Condition": {"StringEquals": {"aws:username": "anchor-test-writer"}}
    },
    {
      "Sid": "DenyVerifierEverythingButRead",
      "Effect": "Deny",
      "Principal": "*",
      "NotAction": [
        "s3:GetObject",
        "s3:GetObjectVersion",
        "s3:GetObjectRetention",
        "s3:ListBucketVersions",
        "s3:GetBucketVersioning",
        "s3:GetBucketObjectLockConfiguration"
      ],
      "Resource": ["arn:aws:s3:::<BUCKET_NAME>", "arn:aws:s3:::<BUCKET_NAME>/*"],
      "Condition": {"StringEquals": {"aws:username": "anchor-test-verifier"}}
    }
  ]
}
```

The writer therefore cannot start a multipart upload either (it has no `If-None-Match` on the first call); an anchor is one small `PutObject`.

## Part 3: the two identities

Do this twice: first for the writer, then for the verifier. The names are fixed because the bucket policy uses them.

1. Open **IAM**, then **Users**, then **Create user**.
2. **User name**: `anchor-test-writer` (second time: `anchor-test-verifier`). Leave **Provide user access to the AWS Management Console** **unticked**. **Next**.
3. **Set permissions**: **Attach policies directly**, and tick **nothing**. **Next**, then **Create user**.
4. Open the new user, then **Permissions**, then **Add permissions**, then **Create inline policy**. Switch to the **JSON** editor, replace its content with the matching policy below (with `<BUCKET_NAME>` replaced, as in Part 2), **Next**.
   - **Policy name**: `anchor-test-writer-put-only` (second time: `anchor-test-verifier-read-only`). **Create policy**.
5. Open the user's **Security credentials** tab, then **Create access key**. **Use case**: Application running outside AWS (tick the confirmation). **Next**. **Description tag value**: `anchor-aws check`. **Create access key**.
6. Leave the page open. Go to Part 4 and copy the **Access key ID** and the **Secret access key** straight into the matching GitHub secrets. The secret key is shown once. Then **Done**.

The writer's policy: one permission, on the `ci-probe/` prefix only.

```json writer-policy
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "PutNewAnchorOnly",
      "Effect": "Allow",
      "Action": "s3:PutObject",
      "Resource": "arn:aws:s3:::<BUCKET_NAME>/ci-probe/*"
    }
  ]
}
```

The verifier's policy: reads only. `s3:GetObjectRetention` is what makes AWS return the lock mode and the retain-until date with the object (rows V5 and V6); without it those two rows fail.

```json verifier-policy
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "ReadBucketSettings",
      "Effect": "Allow",
      "Action": ["s3:GetBucketVersioning", "s3:GetBucketObjectLockConfiguration"],
      "Resource": "arn:aws:s3:::<BUCKET_NAME>"
    },
    {
      "Sid": "ListVersionsUnderCiProbe",
      "Effect": "Allow",
      "Action": "s3:ListBucketVersions",
      "Resource": "arn:aws:s3:::<BUCKET_NAME>",
      "Condition": {"StringLike": {"s3:prefix": "ci-probe/*"}}
    },
    {
      "Sid": "ReadProbeVersions",
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:GetObjectVersion", "s3:GetObjectRetention"],
      "Resource": "arn:aws:s3:::<BUCKET_NAME>/ci-probe/*"
    }
  ]
}
```

## Part 4: the GitHub Environment

In the `noema` repository: **Settings**, **Environments**, **New environment**, name `anchor-store`.

1. **Deployment branches and tags**: Selected branches and tags, then **Add deployment branch or tag rule**, branch `main`. (The `aws` job refuses to run from anywhere else as well.)
2. **Required reviewers**: tick it and add the Founder. **Save protection rules**.
3. Under **Environment variables**, add the two variables; under **Environment secrets**, add the four secrets. Use exactly these names (the workflow reads them by name, and the test compares this table with the workflow):

| Name | Kind | Value |
|---|---|---|
| `ANCHOR_BUCKET` | Variable | `BUCKET_NAME` |
| `ANCHOR_REGION` | Variable | `REGION` |
| `ANCHOR_WRITER_KEY_ID` | Secret | the writer's Access key ID |
| `ANCHOR_WRITER_SECRET` | Secret | the writer's Secret access key |
| `ANCHOR_VERIFIER_KEY_ID` | Secret | the verifier's Access key ID |
| `ANCHOR_VERIFIER_SECRET` | Secret | the verifier's Secret access key |

## Part 5: run it

**Actions**, workflow **anchor-aws**, **Run workflow** on branch `main`. The `aws` job waits for the Founder's approval of the deployment to `anchor-store`; approve it. It runs the self-test, then the check. A pass ends with `anchoring: PASS (0 failed rows)`. Anything else is a fail: "unknown" (a dropped connection, a 5xx, a missing value) never passes. The workflow also runs weekly on `main` at the same approval.

Record the run's link and the date in `status/SEC-16.md`. The facts this script states about AWS stay UNVERIFIED until then.

## What each row of the check needs

"policy" means the IAM or bucket policy above decides it (and the test proves it with a model of AWS's evaluation). "store" means S3 itself decides it (a conditional-write 412, the lock, a version id); only the real run proves those.

| Row | Identity | Request the check sends | Permission it uses | Decided by | Expected |
|---|---|---|---|---|---|
| W1 | writer | PUT `ci-probe/<hex>.json` with `If-None-Match: *` | `s3:PutObject` | policy allows | 200 |
| W1b | writer | the same response | none | store (versioning on) | a version id is returned |
| W2 | writer | PUT the same key again with `If-None-Match: *` | `s3:PutObject` (allowed) | store | 412 (403 or 409 also pass) |
| W3 | writer | PUT the same key with no `If-None-Match` | `s3:PutObject` | policy: explicit deny `DenyWriterPutWithoutIfNoneMatch` | 403 |
| W4 | writer | DELETE the key | `s3:DeleteObject` | policy: not granted, denied | 403 |
| W5 | writer | DELETE with `versionId` | `s3:DeleteObjectVersion` | policy: not granted, denied (the lock also refuses) | 403 |
| W6 | writer | PUT `?retention&versionId` with an earlier date | `s3:PutObjectRetention` | policy: not granted, denied (Compliance also refuses) | 403 |
| W7 | writer | GET the bucket, `list-type=2` | `s3:ListBucket` | policy: not granted, denied | 403 |
| V1 | verifier | GET the bucket `?versions&prefix=<key>` | `s3:ListBucketVersions` | policy allows | 200, the version is listed |
| V2 | verifier | from V1's answer | none | store | the version is the latest |
| V3 | verifier | from V1's answer | none | store | no delete marker |
| V4 | verifier | GET the key with `versionId` | `s3:GetObjectVersion`, `s3:GetObject` | policy allows | 200, same bytes |
| V5 | verifier | headers of V4's answer | `s3:GetObjectRetention` | policy allows; store reports it | `COMPLIANCE` |
| V6 | verifier | headers of V4's answer | `s3:GetObjectRetention` | policy allows; store reports it | retain-until in the future |
| V7 | verifier | GET the bucket `?object-lock` | `s3:GetBucketObjectLockConfiguration` | policy allows; Part 1 steps 7 and 9 | Enabled, Compliance |
| V8 | verifier | GET the bucket `?versioning` | `s3:GetBucketVersioning` | policy allows; Part 1 step 5 | Enabled |
| V9 | verifier | PUT under `ci-probe/` | `s3:PutObject` | policy: not granted, denied | 403 |
| V10 | verifier | DELETE with `versionId` | `s3:DeleteObjectVersion` | policy: not granted, denied | 403 |
| Z1 | verifier | GET the key again after every attempt | as V4 | store | unchanged bytes |

## If a row fails

| Row | Most likely cause | Fix |
|---|---|---|
| W1 | writer policy not saved, wrong bucket name in a `Resource`, or the bucket policy denies it | re-check Part 3 and Part 2 names; the writer needs `s3:PutObject` on `<BUCKET_NAME>/ci-probe/*` |
| W1b, V8 | versioning off | Part 1 step 5 |
| W3 | `DenyWriterPutWithoutIfNoneMatch` missing or the user is not named `anchor-test-writer` | Part 2 |
| W2, W4, W5, W6 (a delete or overwrite went through) | Object Lock or default retention not set, or Governance chosen | set them (Part 1 steps 7 and 9); objects written before that are not protected. If the console offers no way to enable Object Lock on this bucket, create a new bucket and redo Part 1 |
| W7 | the writer was given list permission | remove it (Part 3 writer policy) |
| V1, V4 | verifier policy not saved or a wrong `Resource` | Part 3 |
| V5, V6 | `s3:GetObjectRetention` missing from the verifier policy | Part 3 |
| V7 | Object Lock or the default Compliance retention not set | Part 1 steps 7 and 9 |
| V9, V10 | the verifier was given write permission | remove it |
| "missing ... (unknown, not pass)" | a variable or secret is empty or misspelled | Part 4 table |

Do not "fix" a row by weakening `aws_check.py`, the policies' denies, or the bucket's lock.

## What this does not prove

- The bucket is a **test** bucket. It does not show that the production store is separately controlled; that is an account decision (the runtime operator must not hold its credentials).
- A Compliance lock cannot be undone, so a bucket that holds locked test objects cannot be emptied or deleted until their retention ends; only closing the AWS account removes them sooner. Plan for the bucket to stay.
- Anyone with administrator rights in the test account can edit these policies or the lifecycle rule (they cannot shorten a Compliance lock). Separation of duty is a property of the production account.
- The model in the test checks the policy text. It does not know AWS's behaviour beyond the evaluation rules it implements; the first real run of the check is the proof.

## Sources and gaps

Read on 2027-01-02, AWS User Guide for S3: "How to prevent object overwrites with conditional writes" (`If-None-Match`, 412 on an existing current version, needs only `s3:PutObject`), "Enforce conditional writes on Amazon S3 buckets" (the `s3:if-none-match` condition key and the Null-condition deny), "Object Lock considerations" (`s3:GetObjectRetention` for the lock headers, `s3:GetBucketObjectLockConfiguration` for the default, lifecycle cannot delete a locked version), "Locking objects with Object Lock" (Compliance cannot be shortened or removed by any user including root; Object Lock needs versioning).

Not read or not confirmed: the exact wording and order of the console screens (from AWS's documentation and memory of the console, not from a live session); whether `s3:GetObject` is also needed with a `versionId` (granted here to be safe; the policy is read-only either way); AWS's handling of `s3:prefix` for `ListBucketVersions` with the prefix the check sends. Each would show as a named failed row on the first run.
