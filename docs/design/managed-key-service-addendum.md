# Addendum to the managed key service design note (SEC-24, release 4)

Date: 2026-12-24 · Status: PROPOSED, derived and non-normative. It corrects and extends `docs/design/managed-key-service.md` (PR #1686, not edited here: that branch is not this PR's). Where this addendum and a committed document disagree, the committed document wins. Authority: SoT §47.4 (v1.18, Interim), PERD REQ-SEC-005 and REQ-AUD-006, and the Architect's interim rulings A2009 to A2020 (not committed until the Steward commits them: AGENTS §2.3). All data is SYNTHETIC or a `<placeholder>`; no provider is chosen (the Founder chooses).

## 1. Corrections to the design note

| Note says | Correction |
|---|---|
| §0, §7 and Q1: "SEC-21 does not exist on any branch" | SEC-21 exists: `feat/SEC-21-1-confirmations`, `feat/SEC-21-2-receipts-verdicts` and `feat/SEC-21-3-record-signers-custody` (#1692). `platform/signer` is the one signer interface (SEC-21-2). SEC-24 stacks on #1692; no second interface was made. |
| §1.2: the interface is `grants.Signer` | It is `platform/signer.Signer`, and `trust/grants.Signer` is an alias of it. The placement question (Q3) was settled by SEC-21-2, as the note recommended: option (a). |
| §5: "AWS KMS message cap 4096 bytes per one source, 2048 per a mirror" | The AWS limit on the message of a raw `Sign` call is **4096 bytes** (the figure the Architect gave on 24 Dec 2026; the 2048 figure is withdrawn). A message over the limit is refused by the signer before it is sent. |
| §5 and §4.4: quota "not read" | The shared quota for ECC asymmetric signing requests is **1,000 requests per second** per account and Region (Architect, 24 Dec 2026). It is shared by every key of that kind, so the nine identities and every tenant draw on one rate. |
| §5 and F5: price "not read" | **$1 per key per month**; an ECC example price of **$0.15 per 10,000 requests** (Architect, 24 Dec 2026). With one key per key version, up to two keys per identity during an overlap. These are the Architect's figures, not read from a page by this author: re-check the provider's price page before a decision. |

## 2. What the build proved against the key-service double

The signer, the double and every test are in this PR. None of it has been run against a real provider: **the real-provider test is NOT RUN** until the Founder chooses one. The measurements below are of a loopback double in a sandbox. They are not a provider's and not production's.

### 2.1 The largest object each signed kind can be (A2016)

Computed from `/contracts/schemas` by `platform/sigverify/contractbound_test.go` (maxLength, maxItems, maxProperties, a pattern's longest match; a member the schema leaves open makes the kind unbounded; no fixture is measured). The limit is 4096 bytes.

| Signed kind | Largest the contract allows | Over 4096? | Digest form |
|---|---|---|---|
| Decision grant v1, v2 | unbounded (`target_versions` has no `maxItems`; `version_token` has no `maxLength`) | can exceed | `noema/decision-grant/v1+sha256`, `…/v2+sha256` |
| Confirmation request v1 | unbounded (`display.action`, `display.target`) | can exceed | `noema/confirmation-request/v1+sha256` |
| Decision Record v2, v3 | unbounded (`reason_codes`, `evidence_freshness`) | can exceed | `noema/decision-record/v2+sha256`, `…/v3+sha256` |
| Execution receipt v1 | unbounded (`external_ack`, `transport_result`) | can exceed | `noema/receipt/v1+sha256` |
| Outcome verdict v1 | unbounded (`evidence_reads`, `watch.triggers`) | can exceed | `noema/outcome-verdict/v1+sha256` |
| Record event body, majors 3 to 6 | 1107 bytes with a one-digit minor; the one open member is the minor of `schema_version` (digits) | no, unless the minor has about 2989 digits | none: the signer refuses any message over its configured limit |
| Record event v1, v2 | unbounded (`reason`) | not written since: the chain refuses these versions (`record/chain/version.go typesOf`) | none |

So by A2016's rule **five signed kinds can exceed the limit**, and each has a fixed-size digest form: the label with `+sha256`, a `0x00` byte, then the 32-byte SHA-256 of the canonical bytes (at most about 80 bytes). The two forms never verify as each other, and a signature made before the digest form existed verifies as it always did. What is built: the message construction (`crypto.DigestSigningMessage`), the verifier kinds (`sigverify` `…Digest`) with their identity rules, and the receipt and verdict tags (`signing.ReceiptDigestTag`, `OutcomeVerdictDigestTag`).

**What is NOT done, and why:** no live path selects the digest form. Selecting it for a new version of a kind means a new contract version of that kind (a major with its migration note and generated models, AGENT-15) and, for receipts and Record events, the in-database verification of migration 0013, which A2014 keeps and which today builds the message from the full tag. That is a contract and migration change across four kinds and is a decision for the Architect, not a side edit. Until it lands the managed signer enforces the limit by refusing an oversize message (typed failure `oversize`), so an object too large for the service gets no signature and is never silently hashed or split.

### 2.2 What a slow key service does to one tenant's Record append (measured)

`record/chain/signing_delay_test.go`: `Append` takes the tenant's chain-head lock and signs inside the same transaction, so one tenant's appends are serialised behind the signing latency. Measured on the double with synthetic latencies (sandbox; the cost per append is the latency plus a few milliseconds; with four writers on one tenant the p50 of one append is about four times that; a second tenant's chain is independent: two tenants doing the same work took the same time as one).

| Injected latency | 1 tenant, 1 writer, 8 appends | 1 tenant, 4 writers, 16 appends | 2 tenants, 4 writers each, 32 appends | per-append p50 / p99 with 4 writers |
|---|---|---|---|---|
| 0 | 36 ms | 49 ms | 64 ms | 7 / 20 ms |
| 10 ms | 110 ms | 213 ms | 215 ms | 53 / 54 ms |
| 25 ms | 234 ms | 461 ms | 459 ms | 115 / 144 ms |
| 50 ms | 434 ms | 865 ms | 860 ms | 216 / 218 ms |

What follows, and no number is proposed from it: a tenant's append rate is at most one over the signing latency (plus the database's few milliseconds), however many writers there are; the per-call deadline of the signer must be well under the transaction and lock timeouts so that a slow service ends a transaction and releases the lock; and a deadline, a retry count and a tolerance stay **required settings with no default** (`managed.Settings`, `LoadSettings`). Those values are the Founder's and the engineering lead's, to be set from a measurement against the chosen provider (NOT RUN). The shared quota (§1) is a second limit: 1,000 requests per second across everything that signs.

### 2.3 The failure semantics (A2018)

Proved by `execution/ledger/signing_failure_test.go` against the double, with a real HTTPS call that fails (down, slow, throttled, denied, key disabled, wrong key, short signature):

- **Signing fails before dispatch (grant issuance, E8):** a refusal. No grant is issued; at E8 the transaction rolls back, nothing is sent, the grant is unspent, no `GRANT_SPENT`, `DISPATCH_ATTEMPTED` or `RECEIPT` event exists, and the same grant works when the service is back.
- **Signing fails at E11, after dispatch:** the attempt stays open (`DISPATCHING`), nothing is re-sent (a replay is refused as a replay), no unsigned receipt is stored; the sweeper cannot close it while the service is down; when it is back the sweeper writes `OUTCOME_UNKNOWN` (never an invented outcome), nothing is re-sent, and **one alert** is raised (`controller.RecoveryAlerter`, one call per attempt the sweeper closed).
- **The service fails at every step of PERD §27.1** (the boundary hook goes down at each `controller.Point`): never more than one dispatch, no attempt left open after the sweep, at most one `GRANT_SPENT`.

### 2.4 GOVERNED needs managed keys, a rotation in force and anchored heads (A2017)

`trust/keycustody` decides the three facts from the composition and the live status, never from tenant data (a signer is `managed` by its **type**, `Backended`). Each missing part is a refusal whose reason names the part and no value; the intervals and the tolerance are required inputs with no default; there is no waiver. It is **not yet called** from `trust/modes.CheckGoverned`, because `trust/modes` exists only in the TRU-21 to TRU-24 stack (#1622, #1628, #1637), which this branch does not contain (merging it conflicts in generated and composition files). The wiring is the following small change, to be made in that stack or on top of it:

- `GovernedBasis` gains `KeyCustody keycustody.Inputs` (filled by the composition from the composed signers, key creation times and the anchor status).
- `CheckGoverned`, after the evidence checks and before `return nil`: `if err := keycustody.Refusal(synthetic, b.KeyCustody); err != nil { return refuse(CodeGovernedEvidence, err) }`.
- `AuthorizeStep` calls the same `CheckGoverned` with the live basis for a capability whose effective mode is GOVERNED; a refusal there treats the capability as ASSISTED and raises the alert. One check, two call sites; no second function.
- Until REC-07 gives a stored anchor status, `AnchorFound` is false for every tenant, so GOVERNED is refused on a real tenant: the safe state.

## 3. Rotation, revocation and compromise on a managed service (A2019)

One authorised operator with a fresh sign-in may begin a rotation, retire a key or revoke one (`platform/signer/rotation`). The operator comes from the verified session (the permission, and the signed sign-in time); the freshness window is a required setting with no default; a refusal happens before any call to the service, the directory or the archive and writes no audit entry. The wiring of the operator's session to this package belongs to the console release (it holds no key and calls the control plane through this package).

**Rotate (per identity, each step safe to stop after):**
1. `Begin` creates the new key version in the service (rotation principal only: it cannot sign), publishes `<identity>.ed25519.<N+1>.pub` to the public-key directory (mode 0444, never overwriting another key), and checks the verifiers see exactly that key. A key that is not visible is not handed out.
2. Restart or reload so the newest version signs (`managedcustody.Open` refuses to start a signer whose public key is not published and pinned, and checks the probe through the directory). Two keys verify during the overlap (`MaxActive` 2, a setting).
3. Wait one grant lifetime plus the longest receipt-to-verdict window.
4. `Retire` archives the old key's public half (`archive.jsonl`, `RETIRED`), unmounts its file, and then disables the key in the service (never deletes). A failed archive leaves the key enabled. Old signatures verify in replay; the key authorises nothing new.

**Revoke / compromise:** engage the kill switch (the existing compromise runbook), then `Revoke`: the key is **disabled first**, then archived `REVOKED` with `compromised_since`, even if the disable failed (a compromise untrusts the key whether or not the service answers). Objects at or after `compromised_since`, and objects with no time, are refused; objects before it verify in replay. Then read the service's log from `compromised_since` for signing calls with no matching object in the Record (the count reconciliation, drill D7). Never reuse a key ID.

**The drill** is `go test ./platform/signer/rotation -run TestTheRotationDrillForEveryIdentity -v`. It ran for all nine identities against the double (the real verifier over the real directory loader, the real managed signer over HTTPS). Evidence of the run is in `status/SEC-24.md`. It is **not** a drill against a real provider (NOT RUN).

## 4. Settings the Founder and the engineering lead must provide (no default exists)

Per-call deadline, number of attempts, backoff, the signer's message limit, the credential maximum age, the sign-in freshness for a rotation, the rotation interval, the anchor interval and its tolerance. The tests use SYNTHETIC values that are not proposals.
