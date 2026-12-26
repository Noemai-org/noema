# Status · SEC-24 · the managed key service

Updated 2026-12-24. All data is SYNTHETIC. Two phases: the design note (#1686, merged into this branch) and the build (this PR, release 4, stacked on #1692). Rulings A1894 to A1897 and A2009 to A2020 are Interim until the Steward commits them (AGENTS §2.3). No provider is chosen; **the real-provider test is NOT RUN**.

## Audit (AGENTS §3a): done-when against what exists

| Done-when item (release 4 assignment) | What the base satisfies | What this PR built | Not done |
|---|---|---|---|
| A2013: `Sign` takes a ctx on the one interface, propagated to every caller | `platform/signer.Signer` (SEC-21-2, #1692): `Sign(msg)` | `Sign(ctx, msg)`; `trustkey`, `signing.Key`, `sigtest`, `grantdrill` implement it and refuse a done context; ports: `chain.Signer.SignRecordEvent`, `controller.ReceiptSigner.SignReceipt`, `verifier.Signer.Sign`, `grants.Issue/IssueV2/IssueStepV2`, `SignRecordV2/V3`, `SignConfirmationRequest`, `signing.Ring.*`/`SignWith`/`SignJCSWith`, `custody.Open`, the sweeper (`recover.go`) | `cmd/core/wire_trust.go` and `cmd/grantdrill` pass `context.Background()` to `custody.Open` at start-up (the file backend cannot block; a managed signer carries its own required call deadline) |
| A2016: largest object per signed kind from `/contracts`; fixed-size digest form under a new label where it can exceed 4096 | nothing | the bound is computed from the schemas (`platform/sigverify/contractbound_test.go`); five kinds can exceed it (grants, confirmation request, Decision Records, receipt, verdict); each has a digest form (`crypto.DigestSigningMessage`, `sigverify` `…Digest` kinds, `signing.ReceiptDigestTag`, `OutcomeVerdictDigestTag`); old signatures verify; both forms tested; the managed signer refuses an oversize message | **no live path selects the digest form**: that needs a new contract version per kind and, for receipts, the in-database check of migration 0013 (A2014): a contract and migration decision for the Architect (see CONFLICT below) |
| Test double of the provider (A2018) | nothing | `platform/signer/keyservicetest`: in process, TLS on loopback, derived SYNTHETIC keys, no mock library, independent SigV4 check, faults: slow, dropped connection, throttled, internal, denied, disabled, short signature, not base64, not JSON, wrong key, wrong message, wrong algorithm, huge answer, other public key, redirect; plus latency, per-power principals, a guard that no non-test file imports it | |
| A2015: managed signer, plain HTTPS, in-repo SigV4, no SDK, one key per key version, one identity per power, short-lived credentials for a real tenant, every deadline/retry/tolerance a required setting | the pattern in `record/anchor/s3.go` | `platform/signer/managed` (Signer, Pin, Settings with no default, `LoadSettings`, SigV4 pinned to the published vector, no redirect, typed failures, observer), `platform/signer/managedcustody` (start-up: published and pinned key, service holds it, probe verifies through the directory) | not run against a real provider (NOT RUN); the credential source for the core's principals (Founder/EL, Q6) is a port with no implementation |
| A2018 failure semantics | `controller.Recover` (sweeper) writes `OUTCOME_UNKNOWN` | E8 failure is a refusal (grant unspent, nothing sent); E11 failure leaves the attempt open, nothing re-sent, sweeper closes it as UNKNOWN after recovery, one alert (`controller.RecoveryAlerter`); service down at every `controller.Point` never causes a second dispatch | the alert port is not wired to a real alert sink in `cmd/core` (the console/health release) |
| A2017: key + anchoring check at grant issuance in the existing modes check | `trust/modes` is not in this branch (it is in #1622, #1628, #1637) | `trust/keycustody` (`Refusal(synthetic, Inputs)`): managed, rotation in force, anchors current; each missing part is a refusal naming the part and no value; no waiver | **not wired into `modes.CheckGoverned` and `AuthorizeStep`**: merging the TRU-24 stack conflicts in generated and composition files (`registry_gen.go`, `compose.go`, `wire_worker_ports.go`, `execution_side.go`, `recorder.go`). The wiring is a small change, written out in `docs/design/managed-key-service-addendum.md` §2.4. The anchor status source does not exist (REC-07), so `AnchorFound` is false: GOVERNED is refused on a real tenant, the safe state |
| Custody + A2019 rotation by one authorised operator with a fresh sign-in; revocation and compromise procedures; RUN the drill against the double | `cmd/grantdrill` (file backend) | `platform/signer/rotation` (`Begin`, `Retire`, `Revoke`, `DirPublisher` over `keydir`), procedures in `docs/security/key-management.md`, the drill for all nine identities against the double: **PASS, evidence below** | wiring the operator's verified session to `rotation.Actor` (console release); a command (`cmd/keydrill`): the drill is a Go test |
| Measure how signing delay slows a tenant's Record append | the lock-then-sign order in `chain.Append` | `record/chain/signing_delay_test.go`, table in the addendum §2.2; no setting proposed from it | the real provider's figure (NOT RUN) |
| Update the design note with corrections | #1686 | `docs/design/managed-key-service-addendum.md` (this branch; #1686's branch is not edited): SEC-21 exists; AWS message limit 4096 bytes; shared ECC quota 1,000 requests per second; $1 per key per month; ECC example $0.15 per 10,000 requests | |
| REC-07 | | not started (separate later slice, as instructed) | everything |

## Overlap check (§3b)

Stacked on #1692 (`feat/SEC-21-3-record-signers-custody`, base of this PR) with `origin/docs/SEC-24-managed-key-service` merged (no rebase). Touched non-test paths and the open branches that also touch them: `trust/grants`, `execution/signing`, `execution/controller`, `record/chain`, `outcome/verifier`, `trust/recorder`, `trust/custody`, `cmd/core` (`compose_verifier.go`, `wire_trust.go`) and `platform/sigverify`/`platform/crypto` are also edited by the open stacks #1622/#1628/#1637, #1623 and the release-1 and release-2 PRs. The `Sign(ctx, …)` signature change is a one-line change at each call site there; whichever merges first wins and the later one takes the new signature (A771; AGENTS §3b). New behaviour is in new files (`platform/signer/managed`, `keyservicetest`, `managedcustody`, `rotation`, `trust/keycustody`, `execution/signing/service.go`).

## Red-first evidence (AGENTS §8): the red commits and what failed

Every red commit builds nothing in the package it names, observed with `go vet` at that commit (Go 1.24.13):

| Red commit | Slice | Observed |
|---|---|---|
| `27e06d128` | A2013 ctx | `vet: execution/signing/signer_ctx_test.go:41:88: too many arguments in call to signing.SignWith`; `record/chain`: `too many arguments in call to s.inner.SignRecordEvent` |
| `14a0dda66` | A2016 digest | `undefined: sigverify.GrantV1Digest`; `undefined: signing.ReceiptDigestTag` |
| `3d50b276b` | managed signer, settings, SigV4 | `no required module provides package …/platform/signer/keyservicetest` (and `managed` has no non-test files) |
| `31db85bc2` | E8 and E11 | same, `execution/ledger` (the tests were later moved into `scope_spend_test.go` because the neutrality baseline admits no new file with the word of the package name; history is not rewritten) |
| `4390753f0` | `trust/keycustody` | `no non-test Go files in …/trust/keycustody` |
| `943879907` | rotation, managedcustody, drill | `no non-test Go files in …/rotation` and `…/managedcustody` |

The red is a build failure, not an assertion failure: the tests name APIs that did not exist. The assertions were then seen to fail under hand mutants (below).

## Test evidence (what I ran, with Go 1.24.13 first on PATH, `-race -count=1`, the sandbox pgsodium shim applied for DB tests and never committed)

- `go vet ./...`, `go build ./...`, `gofmt -l .` (empty), the repo's `golint` (`[]`: clean; an earlier run flagged my tests for `time.Now`, floats in `record` and a `record/chain` import of `execution/signing`, all fixed), `python3 tools/ci/neutrality_guard.py` (exit 0).
- Touched packages and the new ones, wide run, with the shim: result in the PR body (read from the final run, not assumed).
- The 13 tests that fail under the shim on the base (`platform/db` 6, `record/chain` 4, `record/keyannounce` 2, `trust/policystore` 1: forged-signature tests, since the shim accepts every signature, and four that need the extension itself) fail identically on this branch; the two failing sets are equal by name (base run and final run of this branch, `-race`). Every other touched or new package passed: `adapters/outcome_e2e`, `cmd/core`, `cmd/grantdrill`, `execution/controller`, `execution/ledger`, `execution/signing`, `internal/recordsig`, `outcome/store`, `outcome/verifier`, `platform/crypto`, `platform/sigverify` (and `keydir`, `sigtest`), `platform/signer/keyservicetest`, `managed`, `managedcustody`, `rotation`, `trust/custody`, `trust/grants` (and `trustkey`), `trust/keycustody`, `trust/recorder`.

## Rotation drill (D1 to D7), against the double. NOT a real provider.

```
ROTATION DRILL 2026-12-24 clock=SYNTHETIC backend=synthetic-double provider=NOT RUN (no real provider was called)
identity=<each of the nine>   from=<id>.ed25519.1 to=<id>.ed25519.2
D1 valid_rejected=0 of 27   D2 forged_accepted=0 of 10 (a..f)   D3 replay_old=ok authorise_old=refused
D4 revoked: before=ok at=refused after=refused no_time=refused   D5 unpublished_key_signs=0
D6 fallback_signed=0 unsigned_accepted=0 (faults: disabled, down, error, malformed, slow, throttled, wrong_key)
D7 service_calls=19 record_objects=19 diff=0
result=PASS
```

All nine identities (`trust`, `core-trust`, `core-execution`, `core-outcome`, `core-workflows`, `core-edge`, `core-evidence`, `core-explainer`, `admin`) printed the same counts and `result=PASS`. Reproduce: `cd services/core && go test -race -count=1 -v -run TestTheRotationDrillForEveryIdentity ./platform/signer/rotation`. The drill uses the real verifier (`sigverify`) over the real public-key directory loader (`keydir`), the real managed signer over real HTTPS to the double.

## Hand mutants (each edit, the test that kills it)

Each mutant was applied to the file named, the named test run, and the file restored. M8, M12 and M16 first SURVIVED or did not apply; the tests were strengthened and re-run (M8: a missing member was tested by renaming it, which the strict decoder refused for another reason; M12: no test pinned the digest message bytes independently; M16: the first edit did not compile).

| # | Mutant | Killed by |
|---|---|---|
| M1 | `signCanon` drops the context check | `TestACancelledContextSignsNothing` |
| M2 | managed signer returns a signature without verifying it under the pinned key | `TestEveryFailureOfTheServiceGivesNoSignature` |
| M3 | managed signer does not refuse an oversize message | `TestAMessageOverTheLimitIsRefusedAndNeverSent` |
| M4 | managed signer retries a denied call | `TestAFailureARetryCannotFixIsNotRetried` |
| M5 | managed signer follows redirects | `TestARedirectIsNeverFollowed` |
| M6 | one attempt more than the setting | `TestTheRetryBudgetIsSpentAndThenThereIsNoSignature` |
| M7 | a real tenant accepts a long-lived credential | `TestARealTenantUsesShortLivedCredentialsOnly` |
| M8 | `attempts` has a default | `TestEverySettingIsRequiredAndHasNoDefault` (after the fix) |
| M9 | keycustody accepts a key dated in the future | `TestARealTenantIsAllowedGOVERNEDOnlyWithAllThreeParts` |
| M10 | anchor boundary off by one | `TestTheBoundariesOfRotationAndAnchoringAreExact` |
| M11 | a file signer reads as managed | `TestTheBackendIsTheTypeOfTheComposedSigner` |
| M12 | digest message drops the suffix | `TestTheDigestMessagesAreExactlyTheirSpecification` (after the fix) |
| M13 | digest message carries the body, not its hash | `TestTheDigestMessageIsFixedSizeAndCoversTheDigestOfTheBody` |
| M14 | rotation accepts a sign-in from the future | `TestOnlyAnAuthorisedOperatorWithAFreshSignInMayRotate` |
| M15 | retire disables before it archives | `TestRetireArchivesBeforeItDisables` |
| M16 | rotation hands out a key that is not visible | `TestAKeyNotVisibleToTheVerifiersIsNeverHandedOut` (after the fix) |
| M17 | managedcustody skips the published check | `TestAnUnpublishedKeyIsNeverGivenASignerAndNeverSigns` |
| M18 | the issuer ignores a cancelled context | `TestACancelledContextIssuesNoGrant` |
| M19 | `chain.Append` hands the signer `context.Background()` | `TestAppendPassesTheCallersContextToTheSigner` |
| M20 | the sweeper raises no alert | `TestASigningFailureAtE11LeavesTheAttemptOpenAndIsClosedAsUnknown` |

## Adversarial QA checklist

- [x] Hand mutants of the change, each caught by a test (above).
- [x] Boundary and fault cases: empty settings, zero values, huge answer, oversize message at the limit and one over, concurrent signing (16 goroutines under `-race`), replayed grant after an E11 failure, a crash or outage at each `controller.Point`, wrong identity (another principal's credential, another identity's signature under this key ID), wrong tenant (`ten_other`), clock edges (sign-in exactly at and one nanosecond past the freshness limit, key exactly one interval old, anchor at the limit, a key or anchor dated in the future), no `compromised_since` time.
- [x] Try to break: a re-pointed key reference is caught by Pin and by start-up; an unpublished key is never asked to sign; a retry cannot change the bytes or the key reference; a redirect cannot carry a credential to another host (`NewForTest`, the only constructor that names an endpoint, is guarded against production use); a provider's text never reaches an error, a log field or a metric label (enum failures only); a signature of the wrong key, the wrong message or the wrong size never leaves the signer.
- [x] `git diff --stat` inside the allowlist: this slice's paths and the signature-change call sites; `.github/`, `deploy/`, `CODEOWNERS`, `tools/ci` untouched; the shared index files untouched (rows below).
- [x] gitleaks over `origin/feat/SEC-21-3-record-signers-custody..HEAD`, run locally: see the PR body.
- [ ] CI green at the head: read from `check-runs` after the push (the PR body says what was seen).

## CONFLICT DETECTED (template `docs/poc/perd/templates/conflict-block.md`)

- **Affected IDs:** A2016 (a fixed-size digest form "for new versions"), A2014 (the in-database signature check stays), REQ-SEC-005, REQ-AUD-006, AGENT-15.
- **Evidence:** five signed kinds can exceed 4096 bytes by their contracts (addendum §2.1). A new version of each is a new contract major; receipts and Record events are verified in the database from the full tag (migration 0013 and 0072), which A2014 keeps.
- **Safer reading applied meanwhile:** the digest form exists and verifies; no live path selects it; the managed signer refuses any message over its configured limit (a typed failure), so an oversize object gets no signature rather than a hashed or split one.
- **Alternatives:** (a) new majors for grant, confirmation request, Decision Record, receipt and verdict signing the digest form, with a migration that teaches the database check the digest tag; (b) keep the full form and bound the contracts (`maxItems`, `maxLength`) so no kind can exceed the limit; (c) accept the oversize refusal as the control.
- **Blast radius:** (a) contracts, generated models, migration 0013/0072 verification, every verifier; (b) contracts and packs; (c) none, but an unusually large object stops signing.
- **Decision required:** the Architect (and the Founder for the contract change).

## Index rows to add (the IO adds them in one change)

- `services/core/platform/README.md`: `platform/signer` (the one signer interface, `Failure`, `Error`, `Observer`); `platform/signer/managed` (the managed key-service signer: SEC-24, REQ-SEC-005); `platform/signer/keyservicetest` (SYNTHETIC test double of a key service: tests only); `platform/signer/managedcustody` (start-up of a managed signer); `platform/signer/rotation` (rotation, retirement, revocation by an authorised operator: A2019).
- `services/core/README.md` / trust: `trust/keycustody` (the key-custody part of the GOVERNED check: A1894, A2017).
- `docs/architecture.md`: `docs/design/managed-key-service-addendum.md` | SEC-24 corrections, measurements and procedures | REQ-SEC-005, REQ-AUD-006, SoT §47.4; `docs/security/key-management.md` section "A managed key service".

## Pre-work for the next agent

- Exact next steps: (1) wire `keycustody.Refusal` into `modes.CheckGoverned` and `AuthorizeStep` when the TRU-24 stack lands (addendum §2.4); (2) the Architect's decision on the digest form (CONFLICT above); (3) REC-07 (a command that runs anchoring, the verifier's check, a stored result and a status the console can read), which gives `AnchorFound`; (4) when the Founder chooses a provider and the settings, run the drill and the measurement against a labelled non-production account in a protected CI Environment.
- Open questions (owner): the credential source for each power's principal (Founder/EL, Q6); the provider, rotation interval, per-call deadline, attempts, backoff, credential age, sign-in freshness, anchor interval and tolerance (Founder, no default exists); whether a summary Record event is written after an outage (Architect, Q9).
- Files to read first: `docs/design/managed-key-service-addendum.md`, `platform/signer/managed/doc.go`, `platform/signer/rotation/rotation.go`, `trust/keycustody/keycustody.go`.
- Do not touch: #1625, #1637 branches; no real key, credential or provider account in any file.

---

# Session 2026-12-25 · SEC-24 · A2017 and A2131 the key-custody check inside the one GOVERNED check, and A2132 credentials from a mounted file

All data is SYNTHETIC. Rulings A2017, A2131 and A2132 are Interim until the Steward commits them (AGENTS §2.3).

## Audit (AGENTS §3a)

| Item | What the base satisfies | What this branch built | Not done |
|---|---|---|---|
| the base contains #1790 and #1777 (A2131) | #1777 has `trust/keycustody` (a pure function) and no mode check; #1790 (TRU-RELEASE-2: `trust/modes`, `modegate`, `modesource`, `modestore`) has the mode check and no custody | merged into one branch with no rebase: `origin/feat/SEC-24-managed-key-service` (#1777, the base of this PR), `origin/feat/TRU-RELEASE-2-modes-approvals` (#1790, head `529e20c78`) and `origin/feat/REC-07-anchoring-run` (#1793, head `be1e2222a`, which holds `record/anchorstatus`, the status read). The three merges had no textual conflict; `go build ./...` and `go vet ./...` were clean on the merged tree | |
| wire `trust/keycustody` into the EXISTING mode check, no second check (A2017) | `modes.CheckGoverned`, `modes.GovernedBasis` | `GovernedBasis.Custody` (zero value = refusal on a real tenant); `CheckGoverned` ends in `CustodyRefusal`, the one place the custody is judged; the refusal wraps the missing part (`keycustody.ErrNotManaged`, `ErrNoRotation`, `ErrNotAnchored`) | |
| the same check at grant issuance (`AuthorizeStep`); a lapse treats GOVERNED as ASSISTED and raises an alert | `modes.AuthorizeStep(cfg, caps, path, now)`, `modegate.TrustGate.Authorize` | `AuthorizeStep(…, custody error)`: a lapse on a GOVERNED effective mode gives ASSISTED (the named approver is needed; `Binding.CustodyLapse`); `TrustGate.WithCustody(facts, alerter)`, `modegate.KeyCustody` (the facts: the composition's signers and intervals, the keys' creation times, REC-07's `anchorstatus.Reader` over the Trust login's own rows), `modegate.LapseAlerter`; a gate with no facts, a failing source and an unreadable class are all a lapse; a synthetic tenant is not asked | the **composition** in `cmd/core` (`compose_modes.go` still builds the gate without custody facts, so GOVERNED on a real tenant stays treated as ASSISTED, the safe state); the **alert sink** (the port is called, nothing is behind it yet: the console and health release); the keys' creation times source (a `KeyCreated` function the composition gives) |
| set-time facts | `modesource.Sources.Governed` | `modesource.Config.Custody` (optional); none supplied is a refusal | the composition does not supply one yet |
| tested with REC-07's status read | `record/anchorstatus` (#1793) | `modegate/custody_test.go`: anchors UNKNOWN (no result, the check failed), STALE (a finding, too old), another tenant's result, CURRENT, exactly at the allowed age and one second past | |
| A2132 credentials from a mounted file | `managed.CredentialSource` (a port, no implementation) | `managed.FileCredentials`: read again at every signature, owner-only permissions required, strict format, no secret in an error; a credential issued in the future or (real tenant) longer ago than the required setting, one with no end, one valid for longer than the setting: refused before any request | the composition that names the mount path of each power's credential file |

## Overlap check (§3b)

`trust/modes` (`gate.go`, `evidence.go`, `refusal.go`), `orchestrator/portadapters/modegate/trustgate.go` and `modesource/sources.go` are also edited by #1790 (merged here) and by the console stack (#1774, #1828, #1829: they read `modes`). `AuthorizeStep` gained a parameter: any open branch that calls it must pass the custody error (one call site on this tree).

## Red-first evidence

| Red commit | Observed |
|---|---|
| `541fc2fa8` (A2132, on #1777) | `undefined: NewFileCredentials` |
| `732de4559` | `b.Custody undefined (type modes.GovernedBasis has no field or method Custody)`; the 13 `AuthorizeStep` calls of `gate_test.go` take the new parameter |
| `f97448fb8` | `not enough arguments in call to modes.AuthorizeStep` (in `trustgate.go`), and `undefined: modegate.KeyCustodyConfig` |
| `c3125074f` | `undefined: modesource.Custody` |

## Test evidence

Go 1.24.13, with the sandbox's signature shim applied for database tests and never committed: `go vet ./...` and `go build ./...` clean; `gofmt -l` empty; `golint` `[]`; `-race` on `trust/modes`, `trust/modes/modestore`, `orchestrator/portadapters/modegate`, `modesource`, `platform/signer/managed` all ok. A wide run of `./trust/... ./orchestrator/... ./cmd/... ./record/anchorstatus/... ./platform/signer/...` had three failing groups, each a forged-signature or append-failure test that the shim cannot satisfy (`trust/policystore`, `cmd/policypublish`) plus one test of mine that needed a custody in its basis (`modestore`, fixed in `4500bbab8`); the first two do not touch this change. The existing `modegate` tests run on SYNTHETIC tenants now (a REAL tenant is asked for custody); `newRealWorld` is the new world.

## Hand mutants

| # | Mutant | Killed by |
|---|---|---|
| M1 | `AuthorizeStep` does not downgrade | `TestACustodyLapseTreatsGovernedAsAssistedAtIssuance` |
| M2 | `CheckGoverned` skips the custody | `TestGovernedOnARealTenantNeedsTheKeyCustodyAsWell` |
| M2b | the downgrade gives SHADOW, not ASSISTED | `TestACustodyLapseTreatsGovernedAsAssistedAtIssuance` |
| M3 | the gate never asks the custody | `TestAKeyCustodyLapseTreatsGovernedAsAssistedAtGrantIssuance` and two more |
| M4 | no custody facts passes | `TestAGateWithNoCustodyFactsOrAFailingSourceTreatsGovernedAsAssisted` |
| M5 | an unreadable facts source passes | the same |
| M6 | a synthetic tenant is not exempt | `TestASyntheticTenantAndAnAssistedCapabilityAreNotDowngradedOrAlerted` and four older gate tests |
| M7 | a STALE anchor status counts as anchored | `TestAKeyCustodyLapseTreatsGovernedAsAssistedAtGrantIssuance` |
| M8 | no alert is raised | the same, and the no-facts test |
| M9 | the set-time source drops the custody | `TestGovernedOnARealTenantAlsoNeedsTheKeyCustodyAtTheSetTime` and two evidence tests |
| A2132-a | the permission check is removed | `TestACredentialFileOthersCanReadIsRefused` |
| A2132-b | the credential age check is removed | `TestARealTenantRefusesALongLivedOrOverAgeCredentialFromTheFile` |
| A2132-c | a credential issued in the future is accepted | the same |
| A2132-d | an `expires_at` without `issued_at` is accepted | the same and `TestAnUnreadableCredentialFileIsNoCredentialAndNeverLeaksASecret` |

Not run: a mutant that makes `FileCredentials` read once and cache; `TestTheCredentialFileIsReadAgainOnEveryRefresh` would be the test that kills it.

## Adversarial QA checklist

- [x] Mutants (above).
- [x] Boundary and fault cases: no result, an error result, a finding, an old anchor, exactly the allowed age and one second past, another tenant's result, a signer on a key file, a key past its rotation interval, a key whose creation cannot be read, a facts source that fails, an unreadable class, a synthetic tenant, ASSISTED and SHADOW capabilities (no GOVERNED to downgrade, no alert), a cap below GOVERNED (not hidden by a lapse), a credential file that is empty, not JSON, has trailing data, an unknown member, a bad time, a world-readable mode.
- [x] Try to break: the lapse is judged from the composition and live status only, never from a request; the zero custody is a refusal; the alert carries the missing part and no value; no error of the file source carries what the file holds.
- [x] `git diff --stat`: this slice's paths plus the three merged branches (named above); `.github/`, `deploy/`, `CODEOWNERS` untouched on this branch (the one `tools/ci` change is on #1777).
- [ ] CI green at the head: read after the push; see the PR body.

## Pre-work for the next agent

- Exact next steps: (1) compose `modegate.NewKeyCustody` and the alerter in `cmd/core/compose_modes.go` once a managed signer is composed (the keys' creation times come from `signing_key.registered_at`); (2) the alert sink; (3) A2132's mount path per power.
- Do not touch: #1790's and #1793's branches (merged here, not edited).
## 2026-12-25 · a timing assertion replaced by a count (CI flake on #1863, `tests (1)`)
- **What flaked:** `TestASlowKeyServiceSerialisesOneTenantsAppendsAndNotAnotherTenants` asserted `two > four*17/10` (a ratio of two wall-clock run times) and failed once in CI at 25 ms and 50 ms (2.3 s against 1.07 s) on a loaded shared runner; it had passed on every other run. A flaky test is a bug (plan §12), and the ratio measured the machine as much as the lock.
- **Fix:** the property is now counted at the service double: `keyservicetest.Service` gains `PeakSigning` and `ResetPeakSigning` (the most Sign requests answered at once). With four writers on one tenant the peak must be exactly 1 (the tenant's lock); with two tenants it must be at least 2 (their signings overlap, so neither holds the other's chain). The wall-clock table stays as the MEASURED log; the lower bound (`four >= n*2*lat`, a sleep cannot be shorter than itself) stays as it was.
- **Evidence:** passes quiet and under `GOMAXPROCS=1` with four busy loops; hand mutant (one global lock around `SignRecordEvent`) fails at 25 ms and 50 ms with "peak 1", deterministically. The red is CI's own failure (not re-observed locally: a ratio does not fail on demand).
- **Not done:** the fix reaches #1835, #1836, #1847, #1853, #1854 and #1863 when each next merges this branch; I am not pushing six branches only for it (A2207).
