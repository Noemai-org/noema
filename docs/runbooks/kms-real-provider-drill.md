# Runbook: The AWS KMS real-provider drill (throwaway account)

Date: 2026-12-29 · Owner: IO (task SEC-24; REQ-SEC-005, REQ-AUD-006; SoT §47.4) · Rulings: A2146, A2402 (Interim until the Steward commits them) · Status: **NOT RUN. No account exists yet.** Every AWS step below is a requirement on the account, written without commands, because no command of it was run (AGENTS §9: no commands for code or accounts that were not exercised).

## Purpose

To show once, against the real service, that the AWS KMS backend (`services/core/platform/signer/awskms`) signs and verifies with a key whose private half never leaves the provider. It does not hold the merge of [#1691](https://github.com/Noemai-org/noema/pull/1691) (A2402): everything the code promises is already tested against the in-process double, and says so.

## The account (A2402)

1. A separate, throwaway AWS account that holds nothing else, never a production account, never one of the Founder's own.
2. One KMS key in it: asymmetric, Ed25519, usage SIGN_VERIFY. Its key ID goes into the settings document's `keys` member under a Noema key ID; its public half (64 hex characters, not a secret) is the pinned public key.
3. One IAM user limited to `kms:Sign` and `kms:Verify` on that one key (and `kms:GetPublicKey` on it only if the operator reads the public half that way), with no other permission and no console login.
4. A budget alarm on the account, set by the Founder (the value is theirs; none is written here).
5. The IAM user's access key is stored once as the secret named `KMS_DRILL_ACCESS_KEY_ID` and `KMS_DRILL_SECRET_ACCESS_KEY` in the GitHub Environment `kms-drill`. Those two secrets are read by no other job, and no other workflow names the Environment.

## What it can and cannot prove

- **Can:** `TestRealProviderSignVerify` (build tag `realprovider`): the key signs a SYNTHETIC message, the signature verifies under the pinned public key, a changed message and a changed signature are refused.
- **Cannot:** the rotation drill D1 to D7 of `TestRealProviderDrill` and its latency and 1 MiB runs. That test creates keys, and this IAM user may not (A2402). It needs a rotation principal and its own account decision; it stays NOT RUN.
- RealTenant is false in this test: the IAM user's key is long-lived, which a real tenant refuses. The settings must carry the label `NONPRODUCTION-TEST`.

## Inputs

| Input | What |
|---|---|
| `NOEMA_KMS_SETTINGS` | the settings document (`awskms.LoadSettings`), label `NONPRODUCTION-TEST`, one identity mapped to a mounted credential file, one key |
| `NOEMA_KMS_DRILL_KEY_ID` | the Noema key ID in the settings |
| `NOEMA_KMS_PUBLIC_KEY_HEX` | the Ed25519 public key, 64 hex characters |

The credential file is JSON (`access_key_id`, `secret_access_key`, `session_token`, `issued_at`, `expires_at`), mode 0600, written by the platform and never committed (`managed.FileCredentials`).

## Steps

1. The Founder creates the account, the key, the user and the alarm as above, and the Environment secrets.
2. Run the workflow `g3-kms-drill` by hand (workflow_dispatch; it is in its own pull request and holds no other trigger). It writes the credential file and the settings from the Environment, runs the one test, writes no log of a credential, and deletes the files.
3. Read the line `KMS SIGN-VERIFY key=<id> result=PASS signatures=1 refused_changes=2`. Any `NOT RUN` line means an input was missing: nothing was proved.
4. Delete the IAM user's access key when the run is done.

## Not covered

The real run itself (no account); the rotation drill against the real service; latency and the large-object digest form; anything on a real tenant.
