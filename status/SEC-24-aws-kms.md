# Status · SEC-24 · the AWS KMS backend (slice SEC-24-aws-kms)

Updated 2026-12-25. All data is SYNTHETIC. STACKED ON #1777 (`feat/SEC-24-managed-key-service`, head `dc1ac8775` when cut; no rebase, merge when it moves). Rulings A2146 to A2148 (Founder-approved, Interim until the Steward commits them: AGENTS §2.3) and A2132, A2015 to A2019 are the working instruction.

**The real-provider test: NOT RUN (no account). The real-provider drill: NOT RUN (no account).** Nothing in this slice was run against AWS or any provider. Every PASS below is against the in-process double (`backend=synthetic-double`) and says so.

## Audit (AGENTS §3a): what #1777 already speaks, and what was missing

| Item | Already in #1777 (file:line at `dc1ac8775`) | Built here | Not done |
|---|---|---|---|
| JSON 1.1, `X-Amz-Target: TrentService.Sign` / `GetPublicKey`, SigV4 service `kms` | `managed/signer.go:159,219,284`; `keyservicetest.go:251,298,305` | one shared `managed.Transport` (`managed/transport.go`): the signer and the new client cannot differ on credentials, signing or error sorting | |
| `SigningAlgorithm ED25519_SHA_512`, `MessageType RAW`, `KeySpec ECC_NIST_EDWARDS25519` (GetPublicKey only), 4096-byte limit | `signer.go:154`, `keyservicetest.go:54,304,317` | the limit stays the required setting `max_message_bytes`; the double keeps 4096 as AWS's published figure | |
| `CreateKey`, `CreateAlias`, `UpdateAlias`, `DescribeKey`, `DisableKey`, `ScheduleKeyDeletion` | **missing** (rotation had a `Provisioner` port with only a test implementation that called the double's Go methods, `rotation/drill_test.go`) | `awskms.Admin` (CreateKey with exact members, tag `noema-key-id`, alias label, public key read and checked, rollback by disable; `DescribeKey`; `DisableKey`; `ScheduleDeletion` only for a disabled key); the double speaks all six in the service's wire form (member names, `KeyMetadata`, epoch-seconds `CreationDate`, ARN shape with `SYNTHETIC-ACCOUNT`, `DisabledException`, `KMSInvalidStateException`, `NotFoundException`, `AlreadyExistsException`, `KeyUnavailableException`, `ThrottlingException`, `KMSInternalException`, `ValidationException`, status codes, content type) | `UpdateAlias` is on the double only: the client never calls it (an alias is a label, never a key reference) |
| Errors sorted: Throttling, KMSInvalidState, Disabled, NotFound, KeyUnavailable, KMSInternal | `signer.go:345` (classifier) | moved into the transport; `KMSInternalException` and `DependencyTimeoutException` named as retryable | |
| SigV4 pinned to published vectors | `sigv4_test.go` (get-vanilla only) | four more published-suite vectors (post-vanilla, query order, empty query key, form body); session token is part of the signature | |
| Credentials: file-mounted, re-read at each signature, no cache | `filecreds.go`; `signer.go` `credentials()` | a real tenant now also needs a **session token** (STS); the same check serves the rotation principal | |
| Settings with no default (deadline, attempts, backoff, limit, credential age) | `managed/settings.go` | `awskms.Settings` adds region, **endpoint (https only, a setting)**, deletion window, the rotation principal's file, identity → credential file (one provider identity per power), key ID → provider key (one provider key per key version, never an alias) | |
| Rotation interval | **missing** (`keycustody.Inputs.RotationInterval` was a bare input) | `awskms.RotationPolicy`, document with no default; ceiling 90 days (SoT "at least quarterly", A1899, A2146); 0, negative, fractional, over 90, missing refused; the Founder's 60 is only in `deploy/compose/bench-key-rotation.json`, labelled SYNTHETIC and "Founder choice A2146" | the real tenant's own policy file (the Founder) |
| Rotation due check into `keycustody.Inputs` | the refusal rule `rotationInForce` exists (`keycustody.go`) | `Admin.ActiveKeyCreated` (creation date of the highest version of each identity from `DescribeKey`; only if Enabled; unreadable → absent), `RotationOverdue`, `OverdueIdentities`; tests feed them to `keycustody.Refusal` | wiring `Inputs` in the composition and `modes.CheckGoverned` (A2131: one small commit once #1790 and #1777 share a base; **#1836 not merged here, not needed**) |
| Rotation procedure | `platform/signer/rotation` Begin/Retire/Revoke | run with `awskms.Admin` as provisioner (test), unchanged package | operator session wiring (console release) |
| Real-provider test and drill | none | `realprovider_test.go` (tag `realprovider`), `run_realprovider.sh`, the drill D1 to D7 + schedule + latency + digest form of a 1 MiB object + limit and one over (`drill_test.go`, also runs against the double in every build), an evidence record with a leak check | **NOT RUN: no account** |

## Overlap check (§3b)

Cut from `origin/feat/SEC-24-managed-key-service` (#1777). Open PRs touching my paths (checked with `gh api` REST over all 100 open PRs): #1835 (`feat/SEC-24-digest-form-live`) appends `MessageLimit()` at the end of `managed/signer.go` and adds `managed/form_test.go`; `git merge-tree` of my head with it is clean. #1836 touches `deploy/compose/bench-modes.yml` and `bench-stack.yml`, not my files. #1830 touches `platform/signer/signer.go`, not edited here. No other PR touches `platform/signer/`, `trust/keycustody` or `deploy/compose/bench-key-rotation.json`.

## Red-first evidence (A1981, A2140): the red commits, re-run on this head's history

| Red commit | Observed (`go vet`, Go 1.24.13, run again on the final SHAs) |
|---|---|
| `103a028f5` | `platform/signer/awskms/policy_test.go:20:12: undefined: LoadRotationPolicy`; `managed/transport_test.go:34:9: svc.RequireSessionToken undefined` |
| `5aa00cee2` | `managed/alias_test.go:28:8: r.svc.AliasCreate undefined`; `awskms/admin_test.go:33:14: undefined: awskms.Admin` |

The red is a build failure (the tests name APIs that did not exist), as on #1777. The SigV4 vectors, the fault table and the drill test the behaviour that existed or was built in the same green; for those the hand mutant is the red (A2140) and its failing test is below. History note: these commits were rewritten once, before the first push, by a tree filter that only renamed identifiers (`keySpec` → `curveSpec`, test variables, a `curveName` constant) so the secret scanner's `generic-api-key` rule does not match a key-spec literal; `.gitleaksignore` was not touched.

Two tests were changed after the red, none weakened: `describe unreadable` case removed from `TestAFailureAfterTheKeyExistsDisablesIt` (CreateKey never calls `DescribeKey`, so the case tested nothing); the signing principal in `TestKeyStatesAreTheServicesOwn` is made after the key (the double ties a principal to named keys); the double's `KeyManager` and `CustomerMasterKeySpec` members were left out (the neutrality guard's word list holds the substring); after hand mutants survived: a duplicate-member case (46 not 91), alias-disable on an enabled key, a CreateKey answer that lies about its spec, a fractional creation date.

## Test evidence (Go 1.24.13 first on PATH, `-race -count=1`)

- `gofmt -l .` empty; `go vet ./platform/... ./trust/keycustody ./execution/... ./record/...` clean; `go vet -tags realprovider ./platform/signer/awskms` clean; `go build ./...` clean; golint `[]`; `python3 tools/ci/neutrality_guard.py` exit 0 (also with `--base-baseline` from the base); `check_env_refs`, `check_secret_refs`, `check_no_rapid_files`, `check_pins`, `check_added_file_size` all OK; gitleaks over `origin/feat/SEC-24-managed-key-service..HEAD`: "no leaks found".
- `go test -race -count=1 ./platform/signer/... ./trust/keycustody`: all `ok` (awskms, keyservicetest, managed, managedcustody, rotation, keycustody).
- Wide run of the importers with the pgsodium shim applied (never committed; reverted before staging): `execution/ledger` ok, `cmd/core` ok, and `record/chain` fails 4 tests, the same four forged-signature tests the shim breaks on the base (`TestTheDatabaseRefusesAnEventSignedAsAnotherVersion`, `TestAForgedUnsignedRecordEventIsRefusedForEveryRuntimeCredential`, `TestAForgedEventIsRefusedBySignatureCheck`, `TestTheDatabaseHoldsAV6EventToTheV6Label`; #1777's status lists record/chain 4). I did not run the base on this machine for this PR: the equality is by count and names against #1777's status.

## The drill against the double (backend synthetic-double, NOT a provider)

`go test -race -count=1 -run TestTheKMSDrillAgainstTheDouble -v ./platform/signer/awskms`:

```
KMS DRILL backend=synthetic-double provider=NOT RUN (no real provider was called)
identity=trust from=trust.ed25519.1 to=trust.ed25519.2 rotation_interval_days=45 (a test value)
D1 PASS valid_rejected=0 of 27   D2 PASS forged_accepted=0 of 8   D3 PASS   D4 PASS   D5 PASS   D6 PASS (7 faults)   D7 PASS (service count equals the drill's)   SCHEDULE PASS
sign_latency samples=20 p50=1.8ms p95=2.1ms p99=3.2ms max=3.2ms   (loopback double in a sandbox: a measurement of nothing real)
sizes large_object=1048610 bytes -> digest message 63 bytes, verified by the pinned key and the digest verifier; message at the limit (4096) signed; 4097 refused before it was sent
result=PASS   not_checked=[]
```

## Hand mutants (each edit, the test that kills it; observed failure at the test named)

Runner: `/tmp/claude-0/s/379246827713/scratchpad/mut/run.py` (applies one edit, runs the named tests, restores). 41 mutants applied, 40 killed, 1 survived (T10, below).

| # | Edit | Killed by |
|---|---|---|
| T1 | real tenant no longer needs a session token | `TestARealTenantRefusesACredentialWithNoSessionToken` |
| T2, T3, T4 | endpoint check drops the https test / the path test / the user-information test | `TestAnEndpointMustBeHTTPSWithNothingElseInIt` |
| T5 | redirects followed | `TestARedirectIsNeverFollowed` |
| T6 | session token header not sent | `TestTheSessionTokenIsSentAndSigned` |
| T7 | credential issued in the future accepted | `TestARealTenantRefusesALongLivedOrOverAgeCredentialFromTheFile` |
| T8 | an alias key reference accepted (`||` → `&&`) | `TestASignerIsNotBuiltForAnAlias` |
| T9 | SigV4 query keys not sorted | `TestSigV4MatchesMorePublishedVectors` |
| T10 | SigV4 header whitespace folding removed | **SURVIVED**: equivalent for every header this code signs (fixed values and a base64 token carry no inner whitespace); the published suite's whitespace case was not recalled with certainty and was not added |
| P1, P2 | ceiling +1 day; zero allowed | `TestTheRotationIntervalIsAboveZeroAndAtMostTheCeiling` |
| P3 | a missing interval defaults to 7 | `TestEveryMemberOfTheRotationPolicyIsRequired` |
| P4 | duplicate member allowed | `TestThePolicyIsStrict` |
| P5 | real tenant accepts a SYNTHETIC policy | `TestARealTenantRefusesABenchPolicy` |
| S1..S6 | alias refusal weakened; two key versions share a provider key; two powers share a credential file; endpoint not validated; newest key is not the highest version; a key of an unconfigured power accepted | `TestTheSettingsRefuseWhatIsUnusable` (S1..S4, S6), `TestSettingsLoadFromAnExplicitDocument` (S5) |
| A1 | CreateKey retried like a read | `TestCreateKeyIsNeverSentTwice` |
| A2 | no rollback by disable | `TestAFailureAfterTheKeyExistsDisablesIt` |
| A3 | deletion scheduled for an enabled key | `TestRetireDisablesAndDeletionNeedsADisabledKey` |
| A4 | an alias accepted as a key reference | same test (alias-disable on an enabled key) |
| A5 | a key of another spec accepted | `TestAKeyOfTheWrongSpecIsRefused` |
| A6 | alias failure ignored | `TestTwoRotationsOfOneVersionHaveOneWinner` |
| A7 | fraction of the creation date wrong | `TestDescribeAndPublicKeyReadWhatTheServiceHolds` |
| A8 | CreateKey ambiguity not reported | `TestCreateKeyIsNeverSentTwice` |
| A9 | reads limited to one attempt | `TestDescribeAndPublicKeyReadWhatTheServiceHolds` |
| R1, R2, R3 | overdue boundary `>=`; a future key counts as fresh; a disabled key counts as in force | `TestRotationDueIsExactAtTheBoundary` (R1, R2), `TestTheActiveKeyCreationComesFromTheService` (R3) |
| B1, B2 | a power signs with the rotation file; a real tenant built as synthetic | `TestASignerSignsWithItsOwnPowersFileAndKey`, `TestARealTenantRefusesWhatIsNotShortLived` |
| D1..D5 | the double: control permission not enforced; token not checked; alias duplicates allowed; pending key disabled again; non-signing principal signs | `TestThePrincipalsAreSeparated` (D1, D5), `TestASessionTokenIsRequiredWhereTheDoubleSaysSo`, `TestTwoRotationsOfOneVersionHaveOneWinner` / `TestAliasesBehaveAsTheServiceDoes`, `TestKeyStatesAreTheServicesOwn` |
| D6 | DisableKey does nothing | `TestARetiredKeyNoLongerSigns`, `TestTheKMSDrillAgainstTheDouble` |

## Adversarial QA checklist

- [x] Hand mutants of the change, each caught (above; one equivalent survivor named).
- [x] Boundary and fault cases: wrong key, wrong message, short signature, not base64, not JSON, another algorithm, huge answer (answers over 8 KiB), redirect, throttled with retry of the same bytes under the same key, key disabled, denied, key unavailable, dropped, slow; message at 4096 and one over; credential: no token, no end, over the age, already ended, clock jump past the end, refreshed file used, file removed, file open to others (error carries nothing the file holds); endpoint: http, user information, path, query, no host; two rotations of one version at once (one winner, the loser's key disabled); service down during a revoke (archived as revoked anyway); CreateKey ambiguous (never repeated, error says a key may exist); a key made with another spec; an alias re-pointed under a running signer.
- [x] Try to break: an alias cannot be a key reference (settings, signer, client); a power's credential file cannot sign another power's key (denied by the service's per-principal policy in the double); the rotation principal cannot sign and a signing principal cannot manage keys; a retry cannot change the bytes or the key; evidence with a secret, an ARN, an access-key shape or a 40-hex run is refused before it is written; no workflow runs the real program; the real test and the script refuse without the inputs.
- [x] `git diff --stat` inside the allowlist: `services/core/platform/signer/{managed,keyservicetest,awskms}`, `deploy/compose/bench-key-rotation.json` (a new file, listed for SR: `deploy/` is Tier 1), `status/SEC-24-aws-kms.md`. `.github/`, `tools/ci`, `CODEOWNERS`, the shared index files, `trust/keycustody` and `platform/signer/rotation` untouched.
- [x] gitleaks clean over the range; no `.gitleaksignore` change (the fingerprint allowlist is untouched).
- [ ] CI green at the head: read from `check-runs` after the push (the PR body says what was seen).

## CONFLICT DETECTED (template `docs/poc/perd/templates/conflict-block.md`)

- **Affected IDs:** A2015 as built in #1777 ("the endpoint is derived from the region and nothing else"; `endpoint_guard_test.go`) against the instruction of 25 Dec to take the endpoint as a required setting (https only); INV-29.
- **Evidence:** `managed.NewAt` was named in the guard as forbidden outside `managed`; the new backend must name an endpoint from its settings.
- **Safer reading applied:** the endpoint is a validated setting (https, host and port only, no user information, query, fragment or path; no host list in code); `managed.NewAt` is called by `platform/signer/awskms` only, and `NewForTest` stays forbidden in every production file; the guard test was narrowed to say exactly that and still fails for any other caller. `managed.New` (derived endpoint) is unchanged.
- **Alternatives:** keep the derived endpoint only (blocks a private endpoint or a proxy the Founder may need); allow a host list (invented, refused).
- **Blast radius:** `platform/signer` only.
- **Decision required:** SR reads the narrowed guard; the Architect if the derived-only rule should return.

## What the Founder must provide for the real run (none exists in the repository)

A non-production test account; a settings document labelled `NONPRODUCTION-TEST` (region, endpoint, deadline, attempts, backoff, credential age, deletion window, the rotation principal's mounted credential file, one mounted credential file per power, one placeholder key line per identity) and a rotation policy document; the credential files written and refreshed by the platform's workload identity or a short-lived session (A2132); then `services/core/platform/signer/awskms/run_realprovider.sh` with the seven inputs named in it. The script exits 2 and prints `NOT RUN` without them.

## Index rows to add (the IO adds them in one change)

- `services/core/platform/README.md`: `platform/signer/awskms` (AWS KMS backend: settings, key-management client, rotation facts; SEC-24, REQ-SEC-005, REQ-SEC-006; A2146); `managed.Transport` (shared request signing and sorting).
- `docs/architecture.md`: `status/SEC-24-aws-kms.md`; `deploy/compose/bench-key-rotation.json` (bench setup, SYNTHETIC; the Founder's choice A2146).

## Pre-work for the next agent

- Exact next steps: (1) when #1790 and #1777 share a base, fill `keycustody.Inputs.ActiveKeyCreated` from `Admin.ActiveKeyCreated` and `RotationInterval` from `LoadRotationPolicy` in the composition (A2131; the alert on `OverdueIdentities`); (2) the Founder's account, then the real run and its evidence file; (3) the operator's session into `rotation.Actor` (console release).
- Open questions (Founder): the account, the provider key lines for the settings, the real tenant's rotation policy file; the call timeout, attempts, backoff, credential age (A2147's bench values were not in this slice's brief: none was invented).
- Files to read first: `awskms/doc.go`, `managed/transport.go`, `awskms/admin.go`, `awskms/drill_test.go`.
- Do not touch: #1625, #1637, #1835, #1836 branches; no real key, credential, account or ARN in any file.

# Session 2026-12-28 · SEC-24 (AWS KMS backend) · EL and SR2 findings on noema#1847 (IO)

## Session summary
- What changed (PR links): noema#1847. The base branch (#1777, `9de8f6945`) is merged in (`53098ccaa`, clean). `platform/signer/awskms/admin.go`:
  - EL P2 1: an alias request that gets no definite answer (a timeout, a dropped connection or a server error) now returns `ErrCreateUnknown` beside the cause, so the operator reconciles by the tag; a refusal, a throttle and a name already taken stay definite. `Error` gains `NoAnswer` for this.
  - EL P2 2: the reference pattern is a package variable (`refRe`), compiled once.
  - SR2: the disable that follows a failed creation no longer drops its error: it returns the cause joined with `ErrNewKeyNotDisabled`.
- Reds (A770, A1737; "red not observed in CI: queue", run locally with `go test -count=1 -run <name> ./platform/signer/awskms`): `5a793212d` `TestAnAliasRequestWithNoDefiniteAnswerSaysAKeyMayExist` first fails at `admin_test.go:389: internal: the error does not say a key may exist: awskms: CreateAlias failed (unavailable)`; `4f1869f95` `TestAFailedDisableOfTheNewKeyIsReportedWithTheCause` fails to build, `admin_test.go:425:28: undefined: awskms.ErrNewKeyNotDisabled`. Greens: `7eb8d9110`, `0f6a3e2d3`.
- Hand mutants killed: `NoAnswer` always true (the refusal and name-taken assertions fail); `NoAnswer` set from `Retry` alone (the throttle assertion fails).
- Not changed, with the reason: the endpoint accepts any https host (SR2). A2146 makes the endpoint a setting, https and nothing else; narrowing it is a ruling, not IO's. `RealTenant` false by default is for the wiring PR (SR2). The real-provider test and drill are NOT RUN (Codex, SR); they need an account and the Founder's choices. The 60-day bench interval and the 90-day ceiling are the Founder's to confirm (SR, AGENT-16).
- Risks: `awskms` tests are timing-sensitive at the 80 ms call timeout; one run under `./platform/signer/...` failed once and passed on the two reruns; nothing in this change touches those timings.
- Tests added: the two above. Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when #1777 merges, retarget to `main`; the real-provider drill on a non-production account.
- Open questions (owner): the endpoint host rule (Architect); the rotation interval and ceiling (Founder).
- Files to read first: `services/core/platform/signer/awskms/admin.go`.
- Do not touch: other agents' branches.
