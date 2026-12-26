# Design note: the managed key service (SEC-24, phase one)

Date: 2026-12-24 · Status: PROPOSED, design only. No code, no dependency, no key. Derived and non-normative: the authority is SoT §47.4 (v1.18, F-5 and the A1894 gate; Interim until docs#432 and its predecessors merge), PERD REQ-SEC-005 and REQ-AUD-006, and the rulings A1894 to A1897 (Interim, relayed, not yet committed: AGENTS §2.3). Where this note and a committed document disagree, the committed document wins.

Author: the Integration Owner's SEC-24 design agent. Reviewer: SR. The Founder chooses the provider, the rotation interval and the per-call deadline; this note recommends and chooses none of them.

All data and every name below is SYNTHETIC or a `<placeholder>`. No key, credential, account number, key reference or endpoint of a real tenant or provider account appears here.

## 0. Reading guide and the state this note rests on

| Fact | Where it is | State on 24 Dec 2026 |
|---|---|---|
| The `Signer` interface (`KeyID`, `Algorithm`, `Sign(msg) (string, error)`), `IsTrustKeyID`, the file backend `trust/grants/trustkey`, `trust/custody` (the only importer of `trustkey`), `platform/sigverify/keydir` (the public-key directory and the append-only archive), `cmd/grantdrill`, `docs/security/key-management.md` | noema#1625 (`feat/SEC-20-ed25519-grants`) | OPEN, not merged. `docs/security/key-management.md` does not exist on `main`. |
| An earlier, HMAC-only `Signer` and a `Verifier` interface (`VerifyBytes`) | noema#1609 (`feat/SEC-19-signer-interface-on-1586`), base `claude/ben-39-p5b-trustactor` | OPEN. In #1625 `grants.Verifier` is a concrete struct over `sigverify.Authoriser`, not that interface (a naming overlap the two PR owners must settle; this note needs no change to either verifier type, §1.3). |
| SEC-21 | no branch and no pull request exists | NOT BUILT. This note's build plan stacks on #1625 (§7). |
| The mode check: `trust/modes.Decide` calls `CheckGoverned(synthetic, capabilityID, GovernedBasis)`; `AuthorizeStep` and `RevalidateDispatch` hold the issuance and dispatch checks | noema#1622 (TRU-21), #1628 (TRU-22), #1637 (TRU-24, head of the stack) | OPEN. Not on `main`. |
| Anchoring of chain heads: library `record/anchor` (publisher, put-only S3 writer with an in-repo SigV4 client, checker) | `main` | Library built; **no command runs it, and `record/verify` does not call the checker** (`record/anchor/README.md`, 2026-12-06; REC-07 slices 2 and 3 not done). SEC-16 ("anchoring confirmed running") is Unassessed. No "anchoring status" read exists. |
| Per-power signing sites | `record/chain.Append` (locks the chain head, then signs); `controller.ReceiptSigner.SignReceipt` (E11); `compose_verifier.go` `ring.SignJCS(OutcomeVerdictTag, …)`; `execution/signing.Ring` (file backend of every identity except `trust`); `cmd/ops` and `cmd/policypublish` (admin and policy signers, run by an operator) | read on #1625's head |

## 1. Requirements

### 1.1 What A1894 and the Architect's order require

1. **Each signing power uses its own key, and the private key never leaves the key service.** The signing identities (SoT §47.4; the list is the code's, as read on #1625):

   | Power | Signs | Identity (key ID `<identity>.ed25519.N`) |
   |---|---|---|
   | Trust | grants, confirmation requests, Decision Records | `trust` |
   | Trust | Record events it emits | `core-trust` |
   | Execution | receipts; Record events it emits | `core-execution` |
   | Outcome | verdicts; Record events it emits | `core-outcome` |
   | each other emitter | Record events | `core-workflows`, `core-edge`, `core-evidence`, `core-explainer`, `admin` |

   That is nine identities, and with the rotation overlap up to eighteen keys exist at once. "Its own key" means: no key is shared by two identities, a key signs only the kinds its identity may sign (`sigverify` rule `edIdentity`, already enforced by the verifier), and the service's own policy lets a power's credential use only that power's keys (§2.4).
2. **One interface, not two.** The interface is `grants.Signer` as it stands in #1625. §1.2 shows the one change this note proposes to it.
3. **One refusal, in the existing mode check.** §1.4.
4. **Fail closed.** No signature means no grant, no dispatch, no verdict and no Record event (§4).
5. **No new dependency before approval** (AGENT-14); synthetic keys only; no key in the repository, a log, a PR, a fixture or chat.

### 1.2 The Signer and Verifier interface: exact methods and the minimal delta

Today, on #1625 (`services/core/trust/grants/signer.go`):

```go
type Signer interface {
	KeyID() string
	Algorithm() string
	// Sign returns the signature of msg as lower-case hex.
	Sign(msg []byte) (string, error)
}
```

The file backend `trustkey.Ring` implements it; its comment already says "a managed key service is another implementation of this interface". The verifier side is `grants.Verifier` over `sigverify.Authoriser`, which holds public keys only.

**The delta this note proposes is one change: `Sign` takes a context.**

```go
Sign(ctx context.Context, msg []byte) (string, error)
```

Why: a call to a service over a network must carry a deadline and be cancellable (AGENTS §7: "a context deadline on every call"). The present signature has nowhere to put one, so a remote implementation would have to invent a deadline of its own that the caller cannot see or bound. The file backend ignores the context except to refuse an already-cancelled one. Nothing else in the method set changes: the key ID, the algorithm name and the message-in, hex-signature-out shape are exactly what a KMS-shaped signer needs, and the message is already the domain-separated byte string (§2.1).

The same one-line change follows into the per-power **ports** that are not interfaces of their own but adapters from a document to `Sign`: `chain.Signer.SignRecordEvent(body)` (called inside `Append` with a ctx and a transaction in hand, `record/chain/chain.go:144`), `controller.ReceiptSigner.SignReceipt(doc)` (`controller.go:458`), and the verdict's `SignJCS`. They add a `ctx` first argument and nothing else. They stay the places where a document is canonicalised and tagged; below them is the one `Signer`.

**One open placement question (Architect, Q3):** `execution/signing.Ring` signs for every identity but `trust`, and Execution and Outcome may not import `trust/grants` (SoT §51: `trust`, `execution` and `outcome` do not import each other's internals). So the one interface cannot be declared where it is declared today and also be used by Execution's wiring. The honest options are (a) move the declaration to a neutral package (for example `platform/sigverify`'s sibling) and leave a type alias in `trust/grants`, which is still one interface; or (b) leave it in `trust/grants` and have the composition root, which may import all three, adapt. This note recommends (a). Either way no second interface is declared.

**The Verifier side needs no change.** A managed key service changes where the private key lives; verification remains Ed25519 over public keys held in the public-key directory (`keydir`) and, for Record events and receipts, in the `signing_key` table that the database check of migration 0013 reads. A verifier never calls the key service.

### 1.3 Key backends and where `managed` is declared

A key backend is one of `file` or `managed`. It is a property of a signing identity's key set, read **from the signed or deployed configuration of the core process** (the same trust level as the pack manifest and the environment's mounted files), never from tenant data, never from a request, never from anything an operator can type into the console. The core reports the backend of each identity it composed; a core that composed a `managed` signer for an identity has not read that fact from a tenant row.

Where that declaration lives is an [OPEN] entry to file (§7): the safer reading, applied until decided, is that an identity is `managed` only if the composition root built its signer from the managed implementation, so the fact is the type of the object, not a string that could drift from it.

### 1.4 The GOVERNED refusal goes into the existing mode check

The check is `trust/modes.CheckGoverned(synthetic bool, capabilityID string, b GovernedBasis) error`, called from `modes.Decide` on a raise to GOVERNED (as of #1637; it is the single place A1792 (d) and A1895 are enforced). The delta:

- `GovernedBasis` gains one member, `KeyCustody`, filled by the composition from committed or deployed data and from live status, never from the request:
  - `Backend` per signing identity on a GOVERNED path (every identity of §1.1; the set is closed and is the composition's), each `managed` or `file`;
  - `RotationInForce`, true only if for every one of those identities the active key version's age is within the rotation interval (the interval is the Founder's value; the quarter in SoT §47.4 is "at least quarterly" and no number is set here);
  - `AnchorsCurrent`, true only if the newest stored anchor of the tenant's chain head is no older than the anchor interval times a Founder-set tolerance (no number here).
- `CheckGoverned` keeps its first line (`if synthetic { return nil }`) and adds, after the evidence-record checks and before `return nil`, three refusals with the existing code `CodeGovernedEvidence` (or a new closed code, `GOVERNED_KEY_CUSTODY_REQUIRED`, if the Architect prefers a distinct reason; a new code is a refusal-set change and goes through AGENT-15): not `managed`; rotation not in force; anchors not current. The reason text names the missing part and never a value.
- **It is one check.** The same function answers at the set-time (`Decide`) and, as proposed in §1.5, at issuance. No second function, no second place.
- A real tenant in ASSISTED (and a synthetic tenant in any mode) is not touched: the file backend is allowed there (A1894).
- No waiver: the function has no path that skips the part (A1895).

### 1.5 A GOVERNED setting that outlives its custody (Architect review, Q4)

A1894 says "before any GOVERNED setting". A setting made when keys were managed stays GOVERNED if the keys later fall back to `file`, a rotation lapses or anchoring stops. If the check ran only at set-time, the capability would stay GOVERNED on a lapsed custody (a silent downgrade of the hardening, the reverse of "no silent downgrade"). The safer reading, proposed: `AuthorizeStep` calls the same `CheckGoverned` for a capability whose **effective** mode is GOVERNED, with the live basis, so a lapse stops new grants with `MODE_INSUFFICIENT`-class refusal and a plain reason, and the operator sees why. `RevalidateDispatch` is not changed (a spent grant is not asked again; INV-17, and a downgrade must never leave a dispatched write in OUTCOME_UNKNOWN). This needs the basis passed to `AuthorizeStep`, a signature change in `trust/modes`; I mark it for the Architect and do not assume it.

## 2. Signing without key export

### 2.1 The remote-sign protocol, per power

The key service is asked for a signature over bytes the caller has already built. Nothing else is sent, and nothing but a signature comes back. The bytes are exactly those the file backend signs today, so a verifier cannot tell the backends apart:

| Power | Bytes sent to the service | Built by | Domain-separation tag (the existing one) |
|---|---|---|---|
| Trust, grants | tag, a `0x00` byte, the RFC 8785 bytes of the grant without `sig` | `crypto.SigningMessage(label, canon)` through `sigverify.SigningMessage(kind, canon)` | `crypto.GrantLabel`, `GrantLabelV2`, `ConfirmationRequestLabel`, `DecisionRecordLabelV2`, `DecisionRecordLabelV3` |
| Execution, receipts | `noema/receipt/v1\n` then the RFC 8785 bytes of the receipt without `sig` | `signing.Ring.sign` (`message(tag, canon)`) | `signing.ReceiptTag` |
| Outcome, verdicts | `noema/outcome-verdict/v1\n` then the canonical bytes | `SignJCS(OutcomeVerdictTag, …)` | `signing.OutcomeVerdictTag` |
| every emitter, Record events | `noema/record-event/v1\n` (or `…/v6\n` for schema_version major 6) then the canonical body that `hash` covers, including `prev_hash` and `seq` | `signing.RecordEventTagFor(schemaVersion)` | `RecordEventTag`, `RecordEventV6Tag` |

Rules of the call:

- The service signs **the message as given** in pure Ed25519 (RFC 8032), so the signature verifies with the existing `crypto/ed25519` verifiers and `pgsodium.crypto_sign_verify_detached` unchanged. A provider mode that signs a hash of the message first (Ed25519ph) produces a signature those verifiers do not accept; this note treats it as **not usable** without a new algorithm identifier and a new verifier rule, which is a contract change outside SEC-24.
- The tenant is inside the signed body (the verifier already checks it). The service never sees a tenant as a separate argument and holds no tenant data.
- What returns is the 64-byte signature. The caller makes it lower-case hex (128 characters) and, **before returning it**, verifies it with the public key it holds for that key ID (§4.3). A wrong-key or malformed answer is a failure, never a signature.
- The caller never asks the service for a key, a seed or key material. The only key-shaped thing it reads is the **public** key (§2.2).

### 2.2 Key IDs and key versions

`<identity>.ed25519.N` stays the key ID on every signature. The configuration of the composition maps each key ID to one provider key reference (`<provider-key-reference>`, a placeholder here): **one key ID is one immutable provider key (or key version), never an alias that can be re-pointed at another key.** A mapping that changes after a start is a change of configuration and a restart; a key ID is never reused (the existing rule: "never reuse a seed or a key ID").

The public key of each version is read from the service once, **at publish time**, and written to the public-key directory as `<identity>.ed25519.N.pub` (the file `custody.Open` writes today for the file backend, never overwriting a file that holds another key, so a re-pointed reference is caught: the file says the old key, the service says another, the core does not start). It is also registered in the `signing_key` table by `key_register` (the migration role's, today's procedure) so the database can verify Record events and receipts. The core never trusts the service to tell it, at each signature, which key it used: it checks the signature against the public key it pinned.

The **append-only archive** of retired and revoked public keys (`archive.jsonl`, format and transitions as built in `keydir`) stays what it is: old signatures verify through it, whatever the provider does later with the retired key, including deleting it. A retired key's public half is therefore copied into the archive at retirement, from the directory, and does not depend on the service still having it.

### 2.3 What stays exactly as built

`keydir`, `sigverify` and the archive format; the in-database verification of migration 0013 (its withdrawal is a separate Founder question, a CONFLICT recorded by the Integration Owner); `KEY_ROTATED` and `keyannounce` (not wired into `cmd/core` today; wiring it is a decision recorded in `docs/security/key-management.md` "Open" and is not decided here); the removal of HMAC from the live path.

### 2.4 Identity binding: which power may call which key

Least privilege, in the service's own policy, not in Noema's code alone:

- **One service principal per power**, each allowed to use (sign with) only that power's keys and to read their public keys. No principal may sign under another power's key. A signing principal has no permission to create, disable, schedule deletion of, re-policy or import keys.
- **A separate rotation principal** (the control plane, REQ-SEC-006) may create keys, publish their public halves and disable or schedule deletion of retired keys, and has **no** permission to sign. The operator's console cannot reach it (the console's "cannot reach a connector, issue a grant or write the Record" test extends to "cannot hold a key-service credential").
- **The model service holds no credential for the key service** (INV-29: "holds no credential for ... grant keys"). A static check in CI (as for the other INV-29 credentials) is part of the build plan.
- **The Record and Outcome identities** sign Record events through the same per-identity principals.

**The honest limit, stated in full.** SoT §47.4 says Trust and Execution share a process and an OS user. If the core holds one service credential for all powers, any code in the process can use it to sign under any key it names, so the per-power key split in the service adds nothing against a compromised module. If the core holds a separate credential per power, those credentials all sit in one process's memory and any code in that process can read them. So:

What a managed key service **adds** for the shared-process core:

1. The private keys are **not in the process's memory or on its disk.** Reading the process, a core dump, a backup or the file system yields no portable key. A compromise cannot take a key away for use after it is contained.
2. Revoking the credential (or disabling the key) **ends the attacker's ability to sign** at once, which a stolen seed file never allows.
3. **Attribution and a count:** the service's audit log records each signing call by principal and key. Reconciling the number of calls per key with the number of signed objects in the Record (grants issued, receipts, verdicts, events per identity) exposes signatures that were made and never stored. This is a proposed control (build plan PR 6), not something that exists.

What it does **not** add: a compromised core process, while its credential lives, can still ask the service to sign any bytes (a signing oracle), including a forged grant under Trust's key. The service cannot tell a legitimate request from a forged one because it does not understand the document. Real isolation (separate processes or a signing service of our own that checks what it signs) remains the later decision SoT §47.4 names. This note makes no claim beyond the three gains above.

## 3. Rotation

### 3.1 The order (each step safe to stop after)

Rotation is per identity. With a provider whose keys do not rotate in place (§5: AWS KMS does not rotate asymmetric keys automatically; a rotation there is a **new key**), a new version is simply a new key with the next `N`.

1. **Create** the new key version in the service (rotation principal). Nothing signs with it yet.
2. **Publish** its public half before it can sign: write `<identity>.ed25519.<N+1>.pub` to the public directory of every verifier process and register it in `signing_key` (`key_register`). Verify, by reading the directory back as Execution does and by the database, that the new public key is present everywhere. **A key that is not published to every verifier is never given a signer** (the composition refuses to start a signer whose public key `keydir` does not hold: today's `custody` probe).
3. **Overlap:** two verifying keys are active (`MaxActive` = 2, a setting with no default). Restart or reload so the newest version signs. Both verify.
4. **Wait** one grant lifetime plus the longest receipt-to-verdict window before retiring (as `key-management.md`: a retire before the last grant under the old key has expired voids unspent grants).
5. **Retire:** append the old key to `archive.jsonl` as `RETIRED` (with its public key), set `MaxActive` back to 1, restart. The service key is then **disabled** (not deleted: deletion destroys the means to re-verify through the service in a dispute, though the archive already holds the public half). Deletion is scheduled later by the rotation principal, a decision for the Founder.
6. Old signatures stay verifiable through the archive (`PurposeReplay`); nothing authorises under a retired key.

### 3.2 Revocation and compromise

Revocation adds a `REVOKED` line with `compromised_since` (UTC) to the archive; the key authorises nothing from then on, and objects from `compromised_since` are untrusted. In a managed service the response to a compromise adds two actions the file backend lacks: **disable the key** (or deny the credential) in the service at once, and read the **service's log** from `compromised_since` for signing calls with no matching object in the Record (§2.4 item 3). Engage the kill switch first (the existing compromise runbook). Never reuse a key ID.

### 3.3 The rotation drill (a test procedure)

`cmd/grantdrill` exists on #1625 for the file backend on a simulated clock. The drill for SEC-24 extends it (a new command `cmd/keydrill`, or a mode of the same command: PR 6) and runs the same sequence for each identity against **the synthetic key service double** in CI, and, once the Founder has chosen a provider, once against a labelled non-production account in a protected CI Environment (as `anchor-aws.yml` does for anchors). What the drill proves, each as a counted number with a pass condition:

| # | Claim | Pass condition |
|---|---|---|
| D1 | During the whole rotation no valid object is rejected | `valid_rejected = 0` over every grant, receipt, verdict and Record event signed before, during and after the overlap |
| D2 | No forged or wrong-key object is accepted | `forged_accepted = 0`, over forgeries made by (a) a random key, (b) a retired key's own signature after retirement for a new object, (c) another identity's key, (d) a signature under a key ID the service does not hold, (e) a tampered body |
| D3 | An old-key signature verifies after retirement, in replay | `replay_old_key_verified = true` for objects signed before retirement; `authorise_old_key_new_object = refused` |
| D4 | A revoked key is refused at and after `compromised_since`, and accepted before it in replay | boundary tested at `compromised_since - 1 ms`, `=`, `+ 1 ms`; an object with no time is refused |
| D5 | A key not published to every verifier is never used to sign | the composition refuses to start a signer for it; zero signatures under it |
| D6 | Under each failure of §4 during the drill, nothing is signed under another key and nothing is accepted unsigned | `signed_under_fallback = 0`, `accepted_unsigned = 0` |
| D7 | The service's call count reconciles with the Record | calls per key equal signed objects per key, or the drill lists the difference |

**Evidence format** (a block in the PR and in `status/SEC-24.md`; SYNTHETIC; no key, seed or signature value, only counts, key IDs and times):

```
ROTATION DRILL <date UTC> <commit> <backend: synthetic-double | provider=<name>, account=<placeholder>>
identity=<id> from=<id>.ed25519.N to=<id>.ed25519.N+1 clock=SYNTHETIC
D1 valid_rejected=0 of <n>   D2 forged_accepted=0 of <n> (a..e)   D3 replay_old=ok authorise_old=refused
D4 revoked: before=ok at=refused after=refused no_time=refused   D5 unpublished_key_signs=0
D6 fallback_signed=0 unsigned_accepted=0 (faults: slow, down, throttled, error, malformed, wrong_key, disabled)
D7 service_calls=<n> record_objects=<n> diff=0
result=PASS|FAIL  first_failing_check=<id>
```

A drill that has not run says `NOT RUN`, never PASS.

## 4. Failure: the key service is slow, down or wrong

### 4.1 The rule

**No signature means no grant, no dispatch, no verdict and no Record event signed under a fallback key.** There is no fallback key, no cached signature, no deferred signing of a document that already took effect, and no switch to the file backend while managed is declared. A signer that cannot sign returns a typed error that wraps one sentinel (`ErrSigningUnavailable`); every caller treats any error from `Sign` as "not signed" and stops.

### 4.2 Each failure, and what it does

| Failure | Detection | Result |
|---|---|---|
| Slow (no answer by the deadline) | the call's context deadline | `ErrSigningUnavailable`; nothing signed |
| Down, connection refused, DNS, TLS failure | transport error | the same |
| Throttled or rate-limited | the provider's throttle answer | the same; **not retried beyond the budget**; counted as `throttled` |
| Error answer (denied, internal, key state) | any non-success answer | the same; a **denied** answer (policy) is also an alert, because a legitimate caller should not be denied |
| Disabled or deleted key, or wrong key state | provider key-state error | the same; plus a standing alert; the identity cannot sign until a person acts |
| Malformed signature (not 64 bytes, not hex-encodable) | length and form check | the same |
| **Wrong-key or wrong-message signature** (a valid-looking signature that does not verify under the pinned public key) | the caller verifies with the pinned public key before returning | the same, **and** a `SECURITY_EVENT`-class alert path (§4.5): it may mean a re-pointed key reference |
| Unknown key ID, or a public key that differs from the pinned one | at start-up probe and at each publish | the core does not start |
| Message larger than the provider accepts | provider limit (§5) | refused, never split, never hashed down (hashing changes the algorithm, §2.1) |

### 4.3 The call

- **Per-call deadline.** A value, **not proposed here**: it is a Founder (and EL) number (AGENT-16). The code carries no default; an unset deadline makes the core refuse to start with a managed signer. The overall time a single transaction may spend signing is bounded too (§4.4), also a Founder value.
- **Retry.** Ed25519 is deterministic: the same bytes always give the same signature, so a retry of **the identical bytes** within the same deadline budget can only produce the same signature, and cannot double-sign a different payload. The retry lives **inside the signer**, takes the bytes the caller gave it, never re-runs the caller's logic, never re-reads state, and ends at the call's overall deadline. The number of attempts is a Founder/EL value, no default. A retry **above** the signer (the caller trying a new document) is not a retry: it is a new decision with a new grant (AGENT-08). Nothing retries a write.
- **Verify before return** (§2.1): the signer checks the signature against the pinned public key, so a wrong answer never leaves it.
- **Start-up probe.** `custody`'s existing probe (sign a grant-shaped message for a tenant no real tenant has and verify it through the public directory) runs against the service for every identity; a failure stops the process. A periodic probe while running (interval a Founder value) feeds `/readyz` and the health screen; a failing probe makes `/readyz` report the dependency down (OBS-05).

### 4.4 A slow service holds a lock: the throughput cost that must be measured

`record/chain.Append` takes the chain-head row lock for the tenant (`record_lock_head_t()`) and **then signs inside the same transaction** (it cannot sign before the lock: the signature covers `prev_hash` and `seq`, known only under the lock; `chain.go:132` to `144` on #1625). With a file key, the signature takes microseconds. With a network call, **every Record append of a tenant is serialised behind the service's latency**, so a tenant's append rate is bounded by one over the signing latency, and a slow service holds the head lock and a database transaction open. Consequences this design must enforce:

- the call deadline must be well under the transaction and lock timeouts, so that a slow service ends a transaction and releases the lock (a failed append already rolls everything back: REQ-AUD-001, "a grant is never spent without its event");
- one tenant's slow signing never blocks another tenant's chain (the lock is per tenant);
- the throughput bound is a **measured** number: PR 2's tests record the p50 and p99 of the synthetic double under injected latency and the append rate that results; the provider's real latency is measured in the drill. **I state no latency or rate figure**: none was read from a source for this note (§5), and the budget (PERD §47) is the Founder's and EL's to set.

### 4.5 What the operator sees

- **Metrics** (names proposed; PERD §44.1 decides; enum labels only): `noema_signing_call_total{identity,result}` with results `ok`, `timeout`, `unavailable`, `throttled`, `denied`, `key_disabled`, `bad_signature`, `oversize`; and a latency histogram per identity.
- **Alert:** any non-`ok` result raises an alert; `denied`, `key_disabled` and `bad_signature` raise a standing, higher alert (a person must act). The alert is a metric and a log through the redactor, **not a Record event**: when signing is down, no Record event can be signed, so a `SECURITY_EVENT` cannot be written (the same reason PERD REQ-AUD-006 gives for a verification that cannot run). Whether a summary event is written after recovery, and of which kind, is a question (Q9); no event kind is invented here.
- **Console, System health screen** (the operator console's TRU/UI work reads, never writes): per identity, the key ID in use, the state of the last probe, the time of the last good signature, and a plain sentence ("Signing is unavailable: new decisions, grants and dispatches are stopped. Nothing already done is changed."). Never a key, a reference or a provider error text.
- With signing down, **nothing new is dispatched by construction** (E8 cannot sign), so the outage stops itself; the kill switch is available to a person and is not triggered by the outage.

### 4.6 Signing failure and OUTCOME_UNKNOWN (INV-07, AGENT-07, PERD §32.4)

The write path is PERD §27.1: E8 (one transaction: spend the grant, record the idempotency key, reserve the slot, append `GRANT_SPENT` and `DISPATCH_ATTEMPTED`), E9 dispatch, E10 classify, E11 (one transaction: insert the signed receipt, update the idempotency record, append `RECEIPT`, outbox to Outcome).

**A signing failure before dispatch is a refusal, never an unknown outcome.**

- *Grant issuance* (Trust signs the grant): no signature, no grant. The decision stands; no write is possible; the case waits or is told plainly.
- *E8* signs `GRANT_SPENT` and `DISPATCH_ATTEMPTED` (Record events) **inside** the transaction, before E9. If either cannot be signed, the transaction rolls back (REQ-AUD-001), the grant is **not spent**, nothing was sent, and there is no unknown outcome: it is a refusal with the typed reason. The grant, if still unexpired, remains usable when signing returns; if it expires, it is void (EC-T07), and the case goes back to Trust. This is "the Record comes first": no dispatch without its signed Record event (PERD §32.4, EC-E16).

**A signing failure after dispatch is the hard case, and the note proposes the safer handling for Architect review (Q7).** At E11 the write may have taken effect, and the receipt cannot be signed. What is true: E8 committed, so the idempotency record is `DISPATCHING` and the slot is held; nothing may be re-sent (AGENT-08); the transport answer of E10 exists only in the process. Proposed handling:

1. **Never** sign the receipt under another key, never write an unsigned receipt, never mark the case achieved or failed from the lost answer (an HTTP 200 is not an outcome: INV-04, AGENT-21).
2. Leave the idempotency record `DISPATCHING`. It is durable, committed in E8, and it blocks every re-dispatch.
3. The existing recovery sweeper (EC-E09: finds `DISPATCHING` records without a receipt) is the only actor: when signing works again it writes the receipt as **`OUTCOME_UNKNOWN`** and hands it to Outcome, which reads the target by idempotency key and decides (US-06). It never re-dispatches. The sweeper retries signing with bounded attempts and, while it cannot sign, raises the standing alert; it does not give up silently.
4. Cost, stated plainly: the E10 classification (for example a clean `REJECTED_STALE_VERSION`) is lost if the process ends before the receipt is signed, so a rejected write is judged by Outcome's read instead. It is slower and never wrong. **The alternative** (a durable, unsigned, non-authoritative "pending receipt" row holding the E10 result, so the sweeper can sign the real receipt later) keeps the classification but adds a table, a migration and a new unsigned record next to signed ones; this note does not recommend it and marks it for the Architect.
5. While signing is down, Outcome cannot sign a verdict either (its key is in the same service): the case shows "waiting to be verified" and is not closed. Nothing is reported as achieved.

## 5. Provider options, compared with sources

**How the sources were read.** Date read: 2026-12-24. The session's network did not allow fetching the providers' own documentation hosts (`docs.aws.amazon.com`, `aws.amazon.com`, `docs.cloud.google.com` returned a name-resolution refusal), so every claim below was read from **web-search result summaries of the official pages**, not from the pages. Each claim carries its URL; "not verified" marks what no result confirmed. **Before the Founder chooses, SR or the Founder must read the cited pages directly**, above all the message-size limit, the quotas and the regional list. No price was read, so none is quoted. Nothing below is from memory.

| | (a) AWS KMS | (b) Google Cloud KMS | (c) Azure Key Vault / Managed HSM | (d) HashiCorp Vault Transit | (e) Self-hosted signer (HSM, PKCS#11, SoftHSM) |
|---|---|---|---|---|---|
| **Ed25519 signing** | Yes. Key spec `ECC_NIST_EDWARDS25519`, "signing and verification only"; algorithms `ED25519_SHA_512` (message type RAW) and `ED25519_PH_SHA_512` (message type DIGEST), not interchangeable. Announced 7 Nov 2025; the key spec appears in the KMS document history on 24 Nov 2025. | Yes. `EC_SIGN_ED25519`, "EdDSA on the Curve25519 in PureEdDSA mode, which takes raw data". | **Not verified.** The Managed HSM and Key Vault key-type pages' snippets list RSA and EC (P-256, P-256K, P-384, P-521) with ES256, ES256K, ES384, ES512; no EdDSA row appeared. | Yes. Transit lists `ed25519` ("asymmetric, supports derivation"); Vault Enterprise 1.19 added `ed25519ph` (pre-hash). | Possible by construction (CloudHSM documents a PureEdDSA sign command; EJBCA notes most HSMs support Ed25519), but it is a service we would build and run. |
| **Pure Ed25519 over our message** (§2.1) | `ED25519_SHA_512` with RAW is the pure mode. **Message cap: 4096 bytes** per the Sign API summary; a mirrored copy of the page gave 2048, a conflict, **not verified**. | Pure mode, raw data. Size: a Hebrew-locale page summary gave "64 KiB" for the raw `data` field; not confirmed for Ed25519 and not in the English page results: **not verified**. | n/a | Pure `ed25519` is the default. A Vault-signed Ed25519 verification failure in one Go verifier is reported in a third-party issue: interoperability to be tested, **not verified**. | Yes if the mechanism is pure EdDSA. |
| **Key versions and rotation** | **Asymmetric keys have no automatic or on-demand rotation; AWS points to manual rotation (a new KMS key).** Fits §2.2: one key ID is one immutable key. | Versions inside one key: not read; **not verified**. | not verified | Rotation creates a new key version; rotation endpoint described for encrypt/decrypt keys in v1.5 docs: whether it applies to signing keys **not verified**. | Ours to build. |
| **Private key export** | Not exportable from KMS (not read from a source in this session: **not verified** as a quote). | not verified | not verified | Export only if the key was created `exportable`, and that setting cannot be disabled once set. Created non-exportable, it cannot be exported. | Depends on the HSM and our policy. |
| **Audit** | CloudTrail logs KMS operations, with a documented `Sign` log entry; excluding KMS events from a trail obscures use of the keys. | not verified | not verified | Vault's own audit device: **not verified** in these results. | Ours to build. |
| **Per-key access control** | `kms:Sign` is a permission on the key; key policy and grants are the mechanism. | IAM on the key: **not verified** here. | not verified | Vault policies per path: **not verified** here. | Ours to build. |
| **Regions** | The announcement summary says available in all AWS Regions including GovCloud and China. **Not verified** against the region list. | not verified | not verified | self-hosted or HCP: HCP availability **not verified** | where we run it |
| **Rates and quotas** | The doc history says the default cryptographic-operation request rate was raised; **no per-second figure was read**: **not verified**. A Founder/EL measurement is required (§4.4). | not verified | not verified | bound by our own cluster | ours |

**Sources.** AWS KMS: Sign API reference https://docs.aws.amazon.com/kms/latest/APIReference/API_Sign.html and key-spec reference https://docs.aws.amazon.com/kms/latest/developerguide/symm-asymm-choose-key-spec.html (read via search summary, 2026-12-24); the EdDSA announcement https://aws.amazon.com/about-aws/whats-new/2025/11/aws-kms-edwards-curve-digital-signature-algorithm (search summary, 2026-12-24); the KMS document history https://docs.aws.amazon.com/kms/latest/developerguide/dochistory.html (search summary); rotation of asymmetric keys https://docs.aws.amazon.com/kms/latest/developerguide/rotate-keys-manually.html and the `EnableKeyRotation` reference https://docs.aws.amazon.com/kms/latest/APIReference/API_EnableKeyRotation.html (search summary); CloudTrail for `Sign` https://docs.aws.amazon.com/kms/latest/developerguide/ct-sign.html. Google: https://docs.cloud.google.com/kms/docs/algorithms and https://docs.cloud.google.com/kms/docs/create-validate-signatures (search summaries). Azure: https://learn.microsoft.com/azure/key-vault/managed-hsm/about-keys-details and https://learn.microsoft.com/azure/key-vault/keys/about-keys-details (search summary; negative result only: no EdDSA row seen in the snippets). Vault: https://developer.hashicorp.com/vault/api-docs/secret/transit and https://developer.hashicorp.com/vault/docs/secrets/transit (search summary). Third-party, lower weight: the Eclipse XFSC issue https://gitlab.eclipse.org/eclipse/xfsc/tsa/signer/-/issues/8 on a Vault-signed Ed25519 verification failure.

### 5.1 The no-new-dependency angle: how the core would call each option

The core manifest must not gain a provider SDK without an [OPEN] entry and approval (AGENT-14). SoT §51's CI rule, as written, bars "any model or speech provider SDK" from the core manifest; a key-service SDK is not a model or speech provider, so the rule does not name it, but AGENT-14 does, and INV-29's spirit ("the core contains no provider SDK") argues for the stricter reading. **I read it strictly (the safer reading) and flag it (Q5).**

| Option | Call without an SDK | Notes |
|---|---|---|
| AWS KMS | Plain HTTPS from `net/http` with AWS Signature Version 4 and the JSON `X-Amz-Target` protocol, signed in-repo. **The repository already does this for S3**: `record/anchor/s3.go` implements SigV4 with the standard library (SEC-14 §10 item 4), derives the endpoint from the region and never follows a redirect, so a credential cannot go to another host. KMS would reuse the pattern (service name `kms`, a fixed endpoint form per region). The existing `signV4` is unexported and S3-shaped: **extracting it into a shared internal package is its own refactor PR** (AGENTS §4: a refactor is never silent). | Credentials: a long-lived access key in a file is the weak form (a secret on disk, the thing we are removing). Short-lived credentials from a role need the in-repo call of the provider's token service and a source of identity: both are more code and a decision (Q6). **Not verified here:** which credential source is available in the deployment. |
| Google Cloud KMS | REST over HTTPS with an OAuth2 access token from a service account: signing a JWT and exchanging it needs RSA signing, token refresh and a token endpoint; doable with the standard library, more code than SigV4. | not verified in detail |
| Azure | n/a (no EdDSA verified) | |
| Vault Transit | REST over HTTPS with a Vault token; the simplest wire protocol; but **we would run Vault** (HA, unseal, upgrades, its own storage), a new service and datastore (AGENT-14) with its own approval. | HCP Vault: not verified. |
| Self-hosted | A small signing service of ours that holds keys in an HSM through PKCS#11; the core calls it over mTLS (already our service-to-service rule). The Go standard library has no PKCS#11: the service needs a library (a new dependency) or a vendor's REST. | Largest build; the honest answer to "keys in a service we control". It would also be the route to a signer that **checks what it signs** (§2.4), which no provider offers. |

**Cost:** no documented price was read; none is stated.

### 5.2 Recommendation (one)

**Recommend AWS KMS, with `ECC_NIST_EDWARDS25519` keys, `ED25519_SHA_512` in RAW mode, called over plain HTTPS from the standard library with the repository's own SigV4 (no SDK), one KMS key per key version, one principal per power.**

Reasons: (1) it is the one option, among those with a source in hand, that signs **pure** Ed25519 over our domain-tagged bytes, so every existing verifier (Go, the database's `crypto_sign_verify_detached`, the archive) works unchanged; (2) a rotation is "a new key", which is exactly the model we already have (`<identity>.ed25519.N`, never reused, archive of retired public keys); (3) the repository already speaks SigV4 from the standard library for the anchor store, so no SDK is needed and the pattern has been reviewed; (4) per-key policy and a log of every `Sign` give the least-privilege and reconciliation controls of §2.4; (5) the anchor store is already an AWS service in SEC-14 and REC-07, so one provider relationship serves both A1894 conditions.

What would invalidate it: (a) the **message cap** (4096 bytes per one source, 2048 per a mirror) is below the canonical size of some Record event or receipt: then the option fails for that object, and "hash first" (Ed25519ph) is not available without a new algorithm and verifier rule; **PR 1 measures the largest canonical size of every signed kind in the fixtures and the real payload guard limits before anything else is built**; (b) the throughput or quota proves too low for the per-tenant append serialisation (§4.4) at the Founder's volume; (c) a data-residency or customer requirement that excludes the provider; (d) the page reading SR does shows a different key spec, size or region fact; (e) the Founder prefers keys under a service we control (then option (e) and its dependency approval); (f) a credential route (Q6) that does not avoid a long-lived secret on the core's disk.

**The Founder chooses:** the provider; the rotation interval (SoT §47.4 says "at least quarterly" as the floor of A1894; the value is Founder data); the per-call deadline; the retry count; the anchor-currency tolerance; the probe interval; whether an SDK is ever allowed (default: no).

## 6. The bench and the demo

- **The file backend stays** for synthetic tenants and for ASSISTED on a real tenant during the pilot (A1894). The bench and the demo run exactly as today; nothing in them calls a provider.
- **A synthetic key service double** for tests, behind the same `Signer` interface, in a `_test.go`-only or `*test` helper package (the repository's guard says a harness dir holds only `_test.go` files; the double is a test helper in the style of `sigtest` and `granttest`). It holds **derived synthetic keys** (a seed derived from a fixed label at test start, never stored, never printed; the same rule `sigtest` follows), labelled SYNTHETIC. It has the failure modes of §4.2, each switchable and deterministic on the injected clock: **slow** (a latency that exceeds the deadline), **down**, **throttled**, **error** (denied, internal), **malformed signature**, **wrong-key signature** (signs with another identity's key), **disabled key**, **oversize message**, and **public-key mismatch**. Each mode is exercised against grant issuance, E8, E11, the sweeper and the verdict. The double is not a mock of a failure (AGENT-12 forbids mocked failure modes for Tushe faults; this is a **test double of the provider**, a boundary we do not own, which Tushe and the hostility proxy do not cover): this reading is stated so SR can overrule it (Q8).
- **No real provider in default CI.** The real-provider drill runs only in a protected CI Environment with a labelled non-production account, as `anchor-aws.yml` does, and its absence leaves the evidence at `NOT RUN`. Nothing in this repository holds a provider credential; the Environment does.
- **No real key anywhere**, in any fixture, log, PR or chat.

## 7. Build plan

Each PR is one slice, draft, red test first (seen failing in its own commit), fault cases, hand mutants, and the PR-body trace. Tier is by path (AGENTS §11): all code below is **Tier 1** (keys, identity, `trust/`, `execution/`, `outcome/`, `record/`, `contracts/`, `deploy/`, `tools/ci/`); this note is Tier 2 by path (docs) and SR reads it at the Architect's order.

| PR | Slice | Stacks on | Proves |
|---|---|---|---|
| 0 | This design note | `main` | review and the [OPEN] entries below |
| 1 | Measure and context: the largest canonical size per signed kind; `Sign(ctx, msg)` in `grants.Signer` and the `ctx` argument of the three ports; file backend behaviour unchanged; `ErrSigningUnavailable`; no caller ignores a signing error (a test over every call site) | #1625 (SEC-20); SEC-21 if it appears | no behaviour change; every site fails closed on a signer error (red first: a failing signer makes each site return, not proceed) |
| 2 | The synthetic key service double and the fault matrix: slow, down, throttled, error, malformed, wrong key, disabled, oversize, over grant issuance, E8, E11, sweeper, verdict, Record append; the throughput measurement under latency (§4.4); a test that a signing failure at E8 leaves the grant unspent and nothing dispatched, and one at E11 leaves `DISPATCHING` and no receipt | PR 1 | §4 end to end; D6 |
| 3 | Shared in-repo SigV4 extracted from `record/anchor/s3.go` into a small internal package, **behaviour-preserving, no change to the anchor tests** (refactor, own PR; `record/` is Tier 1) | `main` | existing anchor tests unchanged |
| 4 | The managed signer for the chosen provider (HTTPS, no SDK), the public-key fetch and pin, response verification, deadline and bounded same-bytes retry; the integration test in a protected Environment | PR 1, PR 3, **the Founder's provider choice and the SDK decision** | §2.1, §4.3 |
| 5 | Custody for managed keys: the declared mapping of key ID to provider key, publishing of the public half and `key_register`, the start-up probe, refusal to start on any mismatch; the CI rule that only `trust/custody` builds a managed signer for `trust`, and that the model service and the console hold no key-service credential | PR 4 | D5; INV-29 static check |
| 6 | The rotation drill command (`cmd/keydrill` or a mode of `cmd/grantdrill`), the reconciliation of service calls with the Record (D7), the runbook for rotation, revocation and compromise on a managed service | PR 5 | D1 to D7, posted as §3.3's evidence |
| 7 | The GOVERNED gate: `GovernedBasis.KeyCustody`, `CheckGoverned` extended, the status sources (key backend per identity from the composition; key age; the anchor status), and, if the Architect agrees (Q4), `AuthorizeStep` | PR 5, #1637 (and its stack), **the anchoring status source below** | the refusal in one place; real tenant refused without all three; synthetic and ASSISTED untouched; no waiver |
| 8 | The health feed and `/readyz` dependency for the console's System health screen | PR 5 and the console base | §4.5 |

**Dependencies.**

- **SEC-20/SEC-21:** SEC-21 does not exist on any branch. Everything stacks on #1625 (the `Signer`, `custody`, `keydir`); if SEC-21 appears with the verifier work, PR 1 merges it in (no rebase, A769).
- **Anchoring (SEC-14, SEC-16, REC-07):** the library is on `main`, but no command runs the publisher, `record/verify` does not call the checker, and no status read exists. PR 7 needs a status source of the form "newest stored anchor of tenant T and when". Until REC-07 slices 2 and 3 and SEC-16 are done, `AnchorsCurrent` is **false for every tenant**, so the gate refuses GOVERNED on a real tenant: the safe state. SEC-24 does not build the publisher.
- **The mode check** in #1622, #1628 and #1637 must merge (or PR 7 stacks on #1637).

**[OPEN] entries to file** (AGENT-02; proposed here, not yet in `docs/open-decisions.md`: that file is generated from the SoT and I do not edit it):
1. the key service provider (Founder); 2. the rotation interval (Founder; floor "at least quarterly" per SoT §47.4); 3. the per-call deadline, the signer's retry count, the transaction signing budget and the probe interval (Founder/EL); 4. the anchor-currency tolerance (Founder); 5. SDK or no SDK (Founder; this note: no SDK); 6. where `managed` versus `file` is declared per identity (Architect; safer reading: the composed signer's type); 7. the credential source for the core's service principal (Founder/EL; Q6); 8. whether the qualification record's HMAC ring (`qualsig`, A1024) is a "signing key" for A1894.

## 8. Open questions

For the **Founder**:

F1. **Provider.** AWS KMS is recommended; do you choose it, or another (§5.2)? **Region and account:** a placeholder here.
F2. **Rotation interval.** The SoT floor is "at least quarterly"; what value?
F3. **Per-call deadline, retry count, the transaction signing budget, the probe interval, the anchor-currency tolerance.** No default is proposed for any.
F4. **SDK or no SDK.** This note proposes none, with the provider's request signing implemented in-repo, as the anchor store does.
F5. **Quota and cost.** Please have the quota and price pages read before you decide: this note read neither.

For the **Architect**:

Q1. **SEC-21 does not exist.** Confirm that SEC-24 stacks on #1625 (SEC-20) and that no second interface is to be waited for.
Q2. **Where `managed` versus `file` is declared** per identity (§1.3). Safer reading applied: the type of the composed signer, not a string.
Q3. **Placement of the one interface.** Execution and Outcome may not import `trust/grants` (§51). Move the declaration to a neutral package with an alias in `trust/grants` (recommended), or adapt in the composition root? (§1.2). Also settle the naming overlap between #1609's `Verifier` interface and #1625's `Verifier` struct.
Q4. **Does the GOVERNED key gate also run at issuance** for a capability whose effective mode is GOVERNED, so a later lapse of custody stops new grants (recommended), at the price of a signature change to `modes.AuthorizeStep`? (§1.5.)
Q5. **INV-29 and §51.** Does "no provider SDK in the core" extend to a key-service SDK? Safer reading applied: yes, no SDK.
Q6. **Credential for the core's service principal.** A long-lived key on disk is the weak form; a short-lived credential from a role needs an in-repo token call and a source of identity. Which is acceptable in the deployment?
Q7. **Receipt signing failure after dispatch.** The proposal (§4.6): the idempotency record stays `DISPATCHING`, the sweeper writes `OUTCOME_UNKNOWN` when signing returns, no unsigned pending-receipt row. Do you accept it, or want the durable pending-receipt alternative?
Q8. **The test double of the provider.** Is a provider double consistent with AGENT-12's rule against mocked failure modes? This note reads the rule as covering Tushe faults and the hostility proxy, not a third-party service we cannot fault.
Q9. **A signed record of the outage.** No Record event can be signed during one. After recovery, is a summary written, and as which kind? No kind is invented here.
Q10. **The 4096-byte (or 2048) message cap** versus the size of our largest canonical Record event or receipt: unmeasured (PR 1 measures it). If an object is larger, is a new algorithm identifier (Ed25519ph, with a verifier rule) an acceptable change, or must the object shrink?
Q11. **`qualsig` (the connector qualification HMAC ring).** Is it a signing key under A1894?
Q12. **Who may publish and rotate.** The rotation principal is control plane (REQ-SEC-006); which role holds it, and is two-person approval required for key creation and disabling?
