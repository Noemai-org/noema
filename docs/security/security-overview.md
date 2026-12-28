# Noema security overview

Date: 2026-12-22 · Task: SEC-23 (P12) · Status: draft for the Security Reviewer's read and the Founders' approval before it goes outside the company. For a customer's risk team. It states what the repository shows on the date above and nothing more.

**Read this first.** Noema is a proof of concept. It runs on synthetic data in local environments. It holds no certification and no attestation, has had no independent penetration test, and has not been deployed for a customer. Nothing here is a claim of compliance with any standard. Where a control is planned and not built, this page says so. Every statement below points to a file in the repository, so your team can check it; the detail is in [`threat-model.md`](threat-model.md), [`data-flow.md`](data-flow.md) and [`threat-to-test-map.md`](threat-to-test-map.md).

## What Noema does

A person asks for something in plain language. A model service turns the request into a structured proposal. Noema's own code decides, against real state and policy, whether the action is allowed; if it is, a single-use grant is issued, the action is carried out through a connector to your system, and Noema reads your system back to confirm the result. Every step is written to a hash-chained record. The model can propose; it cannot act.

## How the parts are separated

- **Two programs.** A Go core service and a Python model service. The model service holds the model providers' credentials and has no route to the database, the workflow engine, your system or the grant keys. The two talk only over mutual TLS and published contracts (`deploy/compose/docker-compose.yml`, `services/model/tests/test_mtls_listener.py`).
- **Four powers inside the core.** Trust decides, Execution acts, Outcome verifies, Record remembers. They are separate packages, and a build check fails if one reaches another's internals, if the model client is reachable from the deciding code, or if a provider library enters the core (`tools/lint/README.md`: rules `import-boundary`, `import-model-client`, `manifest-provider-sdk`, `verifier-independence`).
- **No component authorises itself.** Execution needs a grant that only Trust can issue; the verdict is computed from Noema's own reads of your system, never from the connector's acknowledgement.
- **Limit, stated plainly.** Trust and Execution run in one process under one operating-system user. Separate keys and database roles give attribution and stop mistakes and a compromised module; they do not defend against a compromise of the whole core process. Separating the processes is a later decision (SoT 47.4).

## Identity and access

- Every request carries a signed session token (ES256, an exact issuer and audience, one role, a lifetime of at most 15 minutes). Identity is taken from the token and from nothing else: a request body that names an identity is refused (`services/core/edge/session`).
- The public interface serves a closed set of routes and refuses any route that could reach a key or the control plane (`services/core/edge/authz_matrix_test.go`).
- The control plane (the tenant kill switch, scoped brakes, freeze resolution) is a separate process that accepts only a client certificate issued by a separate operator authority, over TLS 1.3, and records the operator's identity with every change (`services/core/cmd/ops`).
- An approval binds to one exact action. Where a second person's approval is required (maker-checker), the requester cannot give it, and the approver must hold the approver role (`services/core/trust/confirm`). The rule that an automated agent can never confirm its own action is in review and not yet on the main branch (the Mode 2 work, pull request #1583).
- Not yet built: the operator console, the per-capability mode setting (off, read, shadow, assisted, governed), the enterprise identity-provider integration, per-session request-rate limits, and multi-factor authentication for the administrator and clearing credentials in development environments.

## Your data

- A run of more than four digits is masked before it reaches a log, a trace, an event or the record; the same limit applies in the model service (`services/core/platform/redaction`, `services/core/record/payloadguard`).
- The model service receives masked text only. A reversible, typed pseudonymisation at that boundary is not built.
- Audio is not kept and the voice path has no served endpoint yet.
- Tenant data is separated in the database: a login per tenant per power, forced row-level security on every tenant table, and a test that fails if a new table lacks it (`services/core/platform/db/tenant_isolation_test.go`).
- All data in the repository is synthetic. No partner or real customer data has been processed, and none will be until each model provider's data terms are approved.

## The record

- Every decision, grant, spend, dispatch, receipt, verdict and operator action is an event. Events are signed by the part of Noema that emitted them, the database refuses an event whose signature does not verify, each event includes the hash of the one before it, and a nightly job re-computes every chain and stops the affected tenant if it breaks (`services/core/record`, `.github/workflows/record-verify-nightly.yml`).
- Chain heads can be published to a write-once store so that a consistent rewrite by a database administrator is detectable. **That store is built; its live operation is not confirmed yet** (task SEC-16).
- A log line is never proof of an outcome; only a verdict is.

## Keys and secrets

- Receipts, verdicts and record events are signed with Ed25519 keys, one directory per identity, mode 0400, owner-checked, never printed, never in the database (only public keys are), with a rotation overlap of at most two keys (`services/core/execution/signing`).
- **Grants and confirmations are still signed with one shared HMAC key ring.** Replacing it with separate Ed25519 keys, so that Execution can check a grant and cannot create one, is the next planned change (tasks SEC-18 to SEC-21). Until then a compromised Execution module could mint a grant.
- Keys are files on a volume. There is no key-management service and no hardware module yet; written rotation, revocation and compromise procedures are planned.

## Safe execution

- A write needs a valid, unspent grant; the grant is spent in one serialisable database transaction that also reads the kill switch, the scoped brake and the active policy version; a retry needs a new grant; a timeout or silence is recorded as "unknown", never as success (`services/core/execution/ledger/spend.go`, `services/core/execution/controller`).
- Every connector has a qualification record and a tier, and a write is refused below the capability's tier.
- The tenant kill switch and the scoped brakes are held in the database and read inside every spend. A cleared scoped brake does not yet void the grants its engage should have; the fix is in review (`status/GOV-40.md`).

## Build and delivery

- Dependencies are pinned with hashes, base images by digest, workflow actions by commit; a software bill of materials is produced for each image; a secret scan runs on every change; workflow permissions are checked (`tools/ci`, `.github/workflows/safeguards.yml`).
- Changes reach the main branch only by pull request with the reviews set by tier, and a trace from every change to a requirement; migrations are forward-only and checksummed.
- Not yet in place: a scheduled dependency vulnerability scan, a penetration test, and a check that two database migrations never share a number.

## What is not claimed

No SOC 2, ISO 27001, PCI DSS or other report or certificate exists. A plan to start collecting evidence is in [`soc2-evidence-collection.md`](soc2-evidence-collection.md); it claims nothing. The honest limits and the accepted residual risks, each with an owner, are in `threat-model.md` section 9.

To ask for evidence: every control above names the file that holds it and, where one exists, the test that proves it. Test names and the commands that run them are in `threat-to-test-map.md`.
