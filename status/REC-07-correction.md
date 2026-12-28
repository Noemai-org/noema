# REC-07: the correction anchor, recovery from a well-formed but wrong anchor (A2241, approved as A2243)

## State
Design written first; red tests, then the build. Local only (not pushed). Stacked on `feat/REC-07-malformed-error-and-result-writer` (the A2240 slice, noema PR 1): it uses its migration 0219 (was 0200), the `anchor_malformed` count and `anchorstatus`. The [OPEN] entry is OD-P-328 in the `docs` repository (branch `docs/OD-record-correction-anchor`, commit `c4e7274`); the Founder approved A2241 as A2243 (Interim, not committed until the Steward commits it).

## The rule (A2241, as ruled)
Recovery from a well-formed but wrong anchor in a write-once store. Nothing is deleted. The operator, signed in with step-up, appends a **correction anchor** that names the wrong one, gives a reason and is signed with the Record key. A Record event records it. The verifier treats a corrected anchor as void, and only once the correction itself verifies. The tenant stays halted until then.

## Design

### The document (`record/anchor/correction.go`, version 1)
```
{"version":1,"tenant_id":"ten_...","wrong_key":"anchors/v1/<tenant>/<name>.json","wrong_version_id":"<store version id>",
 "reason":"<plain text>","corrected_at":"2026-12-26T10:00:00Z","key_id":"core-record.ed25519.N","sig":"<128 hex>"}
```
- **Names the wrong anchor by key and version id** (a write-once store keeps every version of a key, so the key alone is not enough). The key must lie under the tenant's own prefix `anchors/v1/<tenant>/`; a correction of another tenant's anchor is refused at the document level.
- **The reason** is plain text of 1 to 500 characters with no control character, and passes the digit-run rule (`record/payloadguard.Check`, the one rule the Record's payloads are held to, run on the reason alone). It is never an enumeration, so the operator's words reach the audit.
- **corrected_at** is a UTC time to the second, as `anchored_at`.
- **key_id and sig**: the Record key is the newest key of the identity `core-record` (`signing_key`, PERD 41.1). The signature is Ed25519 over the domain tag `noema/anchor-correction/v1\n` (a tag of its own, `execution/signing.AnchorCorrectionTag`: a signature over a correction can never be replayed as an event, a receipt or a verdict, D6) followed by the RFC 8785 bytes of the document without `sig`. The stored bytes are exactly the canonical form of the document with `sig` (as `ParseDocument` demands of an anchor).
- **Its key in the store**: `anchors/v1/<tenant>/correction-<first 32 hex of SHA-256(wrong_key 0x00 wrong_version_id)>.json`: the same prefix, so the verifier's read-only identity and the writer's put-only identity (whose bucket policy is the anchors prefix, SEC-14) need no new right. A second correction of the same version lands as a second version of the same key (harmless, the store keeps both).

### What the checker does (`record/anchor`)
A listed object whose key has the correction shape is parsed as a correction, not as an anchor. A valid correction is not counted in `Result.Anchors` and never becomes `Newest`; a correction-shaped object that is not a valid correction of this tenant is a malformed object and is counted as an object read (so a finding never outnumbers what was read, which the result table's check requires). One that does not parse (not canonical, unknown member, wrong tenant, wrong shape, a key that is not its own) is a malformed object like any other (a finding, an ERROR, A2240). The checker verifies no signature: it has no keys. It returns the parsed corrections (`Result.Corrections`, with the key and version id they were found at) and every finding as before.

### What the verifier does (`record/verify`)
After the anchor check, in the same snapshot, for each parsed correction: it **verifies** the correction (the form was checked by the checker; here the signature and the key): `key_id` is registered in `signing_key`; the key's identity is `core-record`; the key is not revoked at or before `corrected_at` with `compromised_since` (the rule of `UNTRUSTED_KEY` for events); the signature verifies under the tag over the canonical bytes. A verified correction **voids** exactly the finding(s) whose `Key` and `VersionID` equal the ones it names, and nothing else: not another anchor, not a finding of the chain. A valid correction produces no finding, so a correction that names another correction voids nothing; a malformed object of any name, a correction-shaped one included, is a finding and can be named (otherwise anyone who can write to the store could plant an object that no correction could ever void). A correction that does not verify changes nothing, and it is itself a finding (a malformed object: an ERROR, never a halt), so a forged correction is alerted, and it is counted as an object read. The voided anchor is still read (it counts in `Anchors`) but it is no longer a finding and cannot be `Newest`. The tenant's kill switch is not cleared by a correction (clearing is its own audited action, REQ-OPS-002): the correction removes the cause, and the verifier's next run stores a result with no finding.
- *Only once the correction verifies*: until then the wrong anchor is still a finding, and the tenant stays halted.
- *A correction cannot hide a truncation by voiding a true anchor*: the signature is the Record key's, which the store's writer does not hold; a forged or unsigned correction is refused. The stronger cross-check (a correction is honoured only if the Record holds the event that recorded it) needs the event type below, and is the first thing to add when that is ruled.

### The operator action (`record/anchorcorrect`): the backend function and its test seam, no console
`Corrector.Correct(ctx, actor, req)` where `actor` is what the verified operator session gives (`PrincipalID`, `TenantID`, `Permissions`, `Assurance`): the tenant comes from the actor only (INV-12), never from the request. The function:
1. refuses unless the actor holds the permission `anchor.correct` and the assurance is `STEP_UP` (the console's A2023 mechanism; the token verifier is not built, so this is the seam: `Actor` is plain data that the route's adapter fills from the verified token);
2. validates the request (the wrong key under the actor's tenant prefix, the version id's shape, the reason);
3. reads the wrong anchor from the store (`anchor.Reader.Get`): a correction of an object that is not there is refused (a typo is not a correction);
4. builds the document and signs it with the Record key (`Signer`: `Newest()` names the key first, because the key ID is a part of what the signature covers, then `SignJCS`; a `*signing.Ring` of `core-record` in production); a signer whose key ID is not the Record key's, or whose signed bytes are not the document's, is refused;
5. **records it first** (`Recorder.RecordCorrection`; the Record comes first, PERD 32.4: if the append fails nothing is stored);
6. puts the document (`anchor.Putter`, the put-only writer).
A failure after step 5 returns an error that says the correction was recorded but not stored; calling again is safe (same key, a new version). Nothing is deleted anywhere.

### What is NOT built, and needs a ruling
- **The Record event type.** No existing event type or `SecurityKind` fits (`record/chain/types.go`: the kinds are INJECTION_DETECTED ... FIELD_TRUNCATED). A correction is recorded as a new `SecurityKind` (`ANCHOR_CORRECTED`) of record-event.v6 or a new event type. Either is a contract change (AGENT-15: a version or a minor, a migration note, regenerated models, a fixture) and a change to what the Record may hold, which is the Architect's. I built `Recorder` as the seam and **no adapter and no contract change**; a test double asserts the order (record, then put) and the refusal on a failed append. **Stopped here for a ruling** (Q1).
- **The operator token and the step-up check**, and the console screen (A2023): not in this PR by the brief.
- **The production composition** (a route in `cmd/ops`): needs the event type and the token verifier.

### Questions for the Architect
- Q1: the Record event: `SECURITY_EVENT` with a new kind `ANCHOR_CORRECTED`, or a new event type? Payload proposed: `{wrong_key, wrong_version_id, correction_key, reason}` (the reason passes the digit-run rule already).
- Q2: may a correction name a **malformed** object (a key and a version id and nothing to read)? Today it can: the verifier voids "the finding of that key and version", whatever kind. The safer reading would restrict it to well-formed wrong anchors (A2241 as ruled); the A2240 consequence is that a malformed object keeps a tenant non-CURRENT for ever otherwise. Built as: **allowed**, because the finding is named by identifiers only; say if it should not be.
- Q3: the permission name (`anchor.correct`) and the role. `operator-role.md` names `mode.change`; this one is new.
- Q4: should the correction be honoured only when the Record holds its event (cross-check)? Recommended; needs Q1.

## Session 2026-12-26 · slice owner under IO (A2241)

### Audit before build (AGENTS section 3a)
| Item | What `main` (and the A2240 branch) satisfies | Missing (built here) |
|---|---|---|
| A document that names a wrong anchor, with a reason, signed with the Record key | none | `record/anchor/correction.go`, `execution/signing.AnchorCorrectionTag` |
| The verifier voids the named anchor once the correction verifies; an unverifiable one changes nothing; the tenant stays halted until then | none (`checkAnchors` has no such rule) | `record/verify/corrections.go`, one call in `checkAnchors` |
| The operator action: step-up, a permission, the tenant from the actor, the wrong anchor must exist | none; the operator token verifier and the step-up check are not built (`docs/design/operator-role.md`, section 8) | `record/anchorcorrect` with the seams, no console |
| A Record event records it | none: no event type or `SecurityKind` fits | **not built: awaits a ruling (Q1)**; the `Recorder` seam is tested for order and refusal |

Overlap check (section 3b): no open PR touches `record/anchor`, `record/anchorcorrect`, `execution/signing` or `record/verify/anchors.go` beyond the A2240 branch this one is stacked on. #1790 (TRU-RELEASE-2, the modes) adds `trust/modes` and the operator-role note; the permission name `anchor.correct` is new and is the one place the two will have to agree (Q3).

### What I decided (for the Architect to confirm or replace)
1. The correction is stored in the **same prefix** as the anchors (no new bucket right): the IAM of the real store is outside this repository (SEC-14), and a new prefix would be a new right.
2. A forged correction is a **malformed finding** (an ERROR, A2240), not a halt: otherwise anyone who can write to the store could shut a tenant down with a bad correction.
3. A correction **voids findings by key and version ID, whatever their kind** (a malformed object included: Q2): there is nothing else to name.
4. The permission is `anchor.correct` and the assurance `STEP_UP` (the value `trust/confirm.AssuranceStepUp` already uses); both are constants of `record/anchorcorrect`, checked by exact string.
5. **Not built, by the brief and the rule:** the Record event's adapter and type (Q1), the console, the token verifier, the `cmd/ops` route. `Recorder` is the seam, and the order "record, then store" is tested against a double.
6. `execution/signing` gains one tag constant and one line in `known()`: a Tier 1 path (keys); SR reads it. No existing tag, key, or signature changed (`go test ./execution/signing` ok).

### Adversarial QA checklist (what I ran; sandbox pgsodium shim, never committed)
- [x] Red seen failing, own commit `5477365f3`: 5 tests in `record/anchor`, 10 in `record/verify` (6 subtests), 7 in `record/anchorcorrect`; scaffold signatures only. Red not observed in CI.
- [x] Green: `go test -race -count=1 ./record/anchor ./record/anchorcorrect ./record/verify ./execution/signing` (Go 1.24.13) ok. Wide `go test -count=1 ./...`: the failing set equals the base's (17 lines, the shim's), 180 packages ok.
- [x] Boundary and fault cases: wrong tenant (a correction naming another tenant's anchor is not a valid document; one stored under another tenant's prefix is a malformed object and touches no one), wrong identity (core-trust's key, an unregistered key, a key ID of another identity, a revoked key), replay (the same correction twice: same key, a second version), crash points (the Record refuses: nothing stored; the store fails after the Record: the error says so, a retry is safe), empty and huge (empty and 501-character reason, a 513-character version ID, a version ID that is a path), the digit-run rule on the reason.
- [x] Try-to-break: a forged or unsigned correction voids nothing and is alerted; a correction cannot void a truncation shown by another anchor; a correction cannot void another version of the same key; a correction does not clear the kill switch; a correction of an anchor that does not exist is refused at the operator action; a signature over a correction cannot be replayed as an event, a receipt or a verdict (domain separation, tested with every other tag).
- [x] Non-root (uid 65534): `record/anchor`, `record/anchorcorrect`, `record/verify` PASS in full.
- [x] gofmt, vet, golint `[]`, neutrality_guard exit 0, gitleaks over `4d57c546f..HEAD`: no leaks; `git diff --stat 4d57c546f HEAD`: 14 files, all in `record/{anchor,anchorcorrect,verify}`, `execution/signing`, `internal/recordsig` (a test aid: `SignDoc`) and this file.
- [ ] Not run: CI; the real pgsodium extension; Docker.

### Hand mutants (each edit, the test that killed it)
| # | Edit | Killed by |
|---|---|---|
| N1 | void by key only (ignore the version ID) | `TestACorrectionVoidsExactlyTheAnchorItNames` |
| N2 | the signature is not checked | `TestACorrectionThatDoesNotVerifyChangesNothingAndIsAnAlertedFinding` |
| N3 | the key's identity is not checked | the same test (the core-trust cases) |
| N4 | a forged correction is not reported as a finding | the same test (`want the mismatch and the forged correction`) |
| N5 | any verified correction voids every finding | `TestACorrectionVoidsExactly...`, `TestACorrectionDoesNotHideATruncationOfAnotherAnchor` |
| N6 | the revocation rule dropped | `TestACorrectionSignedUnderARevokedKeyOnlyVerifiesFromBeforeItWasCompromised` (**survived the first tests**; added, own commit) |
| N7 | a valid correction counted as an anchor | `TestTheCheckerReadsACorrectionApartFromTheAnchors` |
| N8 | the Record event after the store | `TestACorrectionIsSignedWithTheRecordKeyRecordedFirstAndThenStored`, `TestWhenTheRecordRefusesTheEventNothingIsStored` |
| N9, N9b | the permission / the step-up not checked | `TestWithoutThePermissionOrTheStepUpNothingHappens` |
| N10 | the digit-run guard removed | `TestARequestThatIsNotValidIsRefusedBeforeAnythingIsRecorded` |
| N11 | signed under the record-event tag | `TestACorrectionIsSignedWithTheRecordKeyRecordedFirstAndThenStored` |
| N12 | the existence check removed | `TestACorrectionOfAnAnchorThatIsNotInTheStoreIsRefused` |
| N13b | the key-name check dropped | `TestACorrectionThatIsNotExactlyWhatTheOperatorActionWritesIsRefused` |
| N13 | the tenant-prefix check dropped alone | **survives, equivalent**: the key-name check refuses every key the prefix check would (a key of another tenant keeps slashes after the tenant's prefix). Kept as defence in depth. |

## Index rows to add
`services/core/README.md` / `docs/architecture.md`: `record/anchorcorrect` (operator correction anchor), `record/anchor/correction.go`, `record/verify/corrections.go`; `execution/signing`: `AnchorCorrectionTag`; `status/README.md`: this file.

## Pre-work for the next agent
- Exact next step: the Architect's ruling on Q1 (the Record event), then the `Recorder` adapter in the `ops` composition and the contract change (AGENT-15), then the cross-check "a correction is honoured only if the Record holds its event" (Q4), then the route and the console screen.
- Files to read first: `record/anchorcorrect/correct.go`, `record/verify/corrections.go`, `record/anchor/correction.go`.
- Do not touch: migrations 0199 and 0228.

## SR's blockers on #1882 (head 87b08f60c), fixed 26 Dec 2026
Red commit `c1151467346a75e022cddbf96faf1cfadd555725` (tests plus a typed stub: the `CorrectionEvidence` interface and the `Verifier.Corrections` field, no behaviour). Red not observed in CI (A1737): run locally with the pgsodium shim (never committed) at that SHA; failing: `TestASignedCorrectionTheRecordDoesNotHoldChangesNothing` (all three cases; first assertion `corrections_test.go:384`, "a correction the Record does not hold voided nothing it may"), `TestTheRecordIsAskedAboutTheCorrectionOfTheTenantUnderVerification` (`asked [] for []`), `TestARevokedKeyCannotBackdateACorrection` (`dated before the compromise, read after it`: voided true, want false).
- **B1 (fail closed).** `applyCorrections` honours a correction only after it verifies AND `Verifier.Corrections.Holds(ctx, tenant, correction)` says the Record holds its event. Nil port (the default, and the only state until the Record event exists, Q1/Q4 open): nothing is voided and the correction is no finding; the wrong anchor stays a finding and the tenant stays stopped. A port that says no: same. A port that errors: the anchor report is ERROR and `Run` returns the error (never a pass). A correction that does not verify is never put to the port. No adapter is built: the Record event type is the Architect's ruling (Q1).
- **B2.** The revoked-key rule uses `readAt`, the verifier's own clock at the read (`Verifier.Clock.Now()`); the store's `anchor.Reader` gives no object time, and `corrected_at` (written by the signer) is never used for the rule. Consequence to be aware of (safer reading): a correction made legitimately before a key was revoked, read after the revocation with `compromised_since` already past, no longer verifies; the operator re-signs it with the new key. A revoked key with `compromised_since` after the read time still verifies.
- **C. Surviving mutants.** `TestACorrectionThatIsNotExactlyWhatTheOperatorActionWritesIsRefused` gains a bare `x.json` and a bare anchor file name as `wrong_key` (kills the dropped `HasPrefix(WrongKey, tenant prefix)`). `TestAnotherTenantsCorrectionAtItsOwnKeyListedForThisTenantIsMalformed` kills the checker's tenant/prefix guard pair. Each of the two clauses alone (`c.TenantID != tenantID`, `!HasPrefix(v.Key, TenantPrefix(tenantID))`) is equivalent: with `c.Key() == v.Key`, either one implies the other, so a mutant that drops only one cannot be killed by any test; dropping both is killed. I kept both (defence in depth).

### Hand mutants (edit, killing test, observed failure)
| # | edit | killed by | observed |
|---|---|---|---|
| M1 | `evidence == nil` replaced by `false` (nil port honoured) | `TestASignedCorrectionTheRecordDoesNotHoldChangesNothing/no_evidence_port...` | panic (nil interface) in the test run, FAIL |
| M2 | `if !held` made never true | same test, `the_Record_does_not_hold_the_event` | `corrections_test.go:384` voided |
| M3 | evidence error swallowed (`held, _ :=`) | same test, `the_Record_cannot_be_read` | `corrections_test.go:374: Run error <nil>, want an error: true` |
| M4 | `Holds` asked for another tenant | `TestTheRecordIsAskedAboutTheCorrectionOfTheTenantUnderVerification` | `corrections_test.go:405: asked [...]` |
| M5 | the revoked-key rule reads `c.CorrectedAt` again | `TestARevokedKeyCannotBackdateACorrection` | `dated_before_the_compromise, read_after_it: voided true, want false` |
| M6 | `readAt.After(compromised)` for `!readAt.Before` | `TestACorrectionSignedUnderARevokedKeyOnlyVerifiesFromBeforeItWasCompromised/...instant` | `corrections_test.go:342 voided true, want false` |
| M7 | drop `HasPrefix(WrongKey, tenant prefix)` in `validateBody` | `TestACorrectionThatIsNotExactlyWhatTheOperatorActionWritesIsRefused` | `a bare key name, no prefix was accepted` |
| M8 | drop both tenant guards in `checker.go` correction branch | `TestAnotherTenantsCorrectionAtItsOwnKeyListedForThisTenantIsMalformed` | `correction_test.go:220` (one correction, no finding) |
| M8a/M8b | drop only one of the two | none | SURVIVED: equivalent (see C) |
Mutants were applied one at a time with `sed` and restored; M2's first form failed to compile and was redone as `!held && false`; M5's first form failed to compile and was redone.

### Commands run (observed)
- `gofmt -l services/core/record` (Go 1.24.13 first on PATH): empty. `go vet ./record/... ./cmd/record-anchor/... ./platform/db/` and `go build ./...`: clean.
- With the shim: `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./record/... ./cmd/record-anchor/... ./platform/db/ -run 'Result|Verification|Anchor|Tenant|Reader|Correct|Revoked|Record'`: 15 packages ok; FAIL only `TestAForgedUnsignedRecordEventIsRefusedForEveryRuntimeCredential` (`record/chain`) and `TestWhenVerificationIsUnavailableTheInsertFailsClosed` (`platform/db`): both fail identically on the base `02f843661` with the shim (they expect a forged signature to be refused, which the shim accepts). Full `./record/verify/` (not filtered) ok under `-race`.
- Not run: gitleaks, the full `go test ./...`, CI.

# Session 2026-12-28 · REC-07 (correction anchor) · wave 3 pass (IO)

## Session summary
- What changed: merged `main` (dd9480c1f), #1934's pushed head and #1881's pushed head (the result writer's migration is now 0228). **Blocking SR and SR2 finding fixed:** `record/verify/correction_evidence.go` `Holds` asked only for tenant, SECURITY_EVENT, kind and object_ref. It now also requires, in the same query, `written_by = 'admin'` and an operator actor (`admin:<principal>`, a prefix of `admin:` and a principal after it), exactly what `record/anchorcorrect.RecordWriter` appends (emitter `admin`, actor `admin:<principal>`; `TestWhatTheCorrectorRecordsIsWhatTheVerifiersEvidenceReads` pins both ends). Red `d253dbd75` (tests only): `TestAnEventOfTheRightKindFromAnotherEmitterIsNotEvidence` (core-execution, core-edge, core-record) failed at its assertion "an ANCHOR_CORRECTED event written by <emitter> was taken as evidence", and `TestAnAdminEventWithoutAnOperatorActorIsNotEvidence` (the emitter's bare identity `admin`, a principal of another kind `approver:ap_synth`) likewise; the wrong-tenant case and the others were already green. Then the green commit.
- How the Record-first order is shown: the reader asks the Record at the moment of the question and keeps nothing, so a correction is honoured from the moment its event is on the chain and not before (`TestACorrectionIsHonouredOnlyFromTheMomentItsEventIsOnTheRecord`; `TestTheVerifierHonoursACorrectionOnlyOnTheRecordsEvent`: no event, the tenant stays stopped; the Record unreadable, an error).
- Hand mutants, each killed: the `written_by` condition removed; the actor prefix removed; the tenant condition removed. One survived and is equivalent: dropping `length(actor) > 6` (an empty principal), because the chain itself refuses the actor `admin:` at append (PERD 32.1), so it cannot be on the Record; the condition stays as defence in depth.
- The event omits the wrong key, version and reason: the Architect's shape stands (`object_ref` is `cor_` and 32 hex characters, an empty body, no free text, AGENT-13). The reason, the wrong key and the version stay in the signed correction document. **Open point (not built):** an "applied corrections" count in the verification result and the alert would need a new column of `record_verification_result` (a migration) and a change to the stored result and its contract; it is not small and safe inside this PR, so it is listed for the Architect.
- Key revocation (Codex on #1882): `correctionVerifies` accepts a correction signed by the `core-record` key unless the key is REVOKED with `compromised_since` at or before the verifier's read time. A routine retirement (status RETIRED, no compromise) never un-voids an old correction (`TestARoutinelyRetiredKeyStillVerifiesAnOldCorrection`; the mutant that counts RETIRED as revoked is killed). A key found compromised at or before the read does un-void its corrections, which is the safe direction: the halt returns (a loss of availability) until a new correction under a good key is made (`TestACorrectionSignedUnderARevokedKeyOnlyVerifiesFromBeforeItWasCompromised`).
- `Correct` has no non-test caller yet: the operator action and its token verifier are a later PR, after #1934 and #1881 merge. Until then nothing writes an `ANCHOR_CORRECTED` event in production, so no halt can be voided in production by this PR.
- The second-approver question and the OD-P-328 identifier collision with docs#445 are not this PR's: listed for the Steward and the Architect.
- Tests added: the four above plus the two helpers (REQ-AUD-007, INV-11, INV-12, PERD 32.4). Regression cases: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's counting read at this head (Tier 1: `record/verify` logic changed); the operator action and token verifier as their own PR after #1934 and #1881 merge.
- Do not touch: the Architect's event shape (no free text).

# Session 2026-12-28 · REC-07 (correction anchor, #1882): the correction key is pinned outside the database

## Session summary
- What changed: SR's blocking finding 1 on #1882 (12:11 UTC). Both halves of the trust were read from the database the anchor defends (the key from `signing_key`, the evidence from `record_event`), so an attacker who can rewrite the database and holds the store's put credential could register a `core-record` key of their own, plant an `admin` event and a correction, and void a truncation. Now `verify.Verifier.PinnedCorrectionKeys` (key id, identity `core-record`, public key) comes from the command's optional setting `NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE` (JSON of public keys, no default, refused by name when set but unusable). `correctionVerifies` honours a correction only when its key id is pinned, the `signing_key` row holds the same bytes (a rewritten row is refused), the row's identity is `core-record`, the key is not revoked at or before the read, and the signature verifies against the PINNED key. With nothing pinned no correction is honoured: the safe default, and existing deployments change nothing.
- What the pin changes and does not: it takes the database out of the root of trust for the correction signature. It does not defend against an attacker who controls the host of the pinned file or holds the Record key itself, and it does not by itself bind the event (that is `Holds`, unchanged). The deployment of the pin file (a compose secret mount, an operator step to pin a new key after a rotation) is not wired here.
- Tests added (REQ-AUD-007; INV-11, INV-21; AGENT-16): red `738917fb3` (4 verifier tests fail against a real database: with no pin a correction was honoured; the attacker's own registered key voided a finding; a pin that differs from the row; a pin of another identity; plus the settings reader's cases), green after. `TestAKeyAHostileDatabaseRegisteredIsNotHonouredBesideThePinnedOne` reproduces the attack with the real verifier and a real database (key_register of an attacker key as `core-record` version 2). Existing tests that exercise an honoured correction now supply the pin (`withCorrections`, and two evidence tests): adapted, none weakened.
- Hand mutants: the identity check of the pin removed: killed; the DB key trusted when nothing is pinned: killed; the settings reader accepting unknown members: killed; accepting any key length: killed. Equivalent, survived: the row-bytes comparison removed (the signature is checked against the pinned key, so a row that holds another key still cannot make a wrong signature verify; the comparison only refuses a tampered key table outright). A test that rewrote the key row hung on the test database's lock, so that check has no test of its own; stated, not hidden.
- Open points, not built: OD-P-328 (second approver; id collision with docs#445), the 'applied corrections' count in the verification result (needs a result column and a contract change), the pin file's deployment, a pin-rotation procedure.

