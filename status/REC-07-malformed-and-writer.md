# REC-07: a malformed anchor is an ERROR, and the verification result has its own writer login (A2240)

## State
Built, local only (not pushed). Stacked on `test/PLT-11-review-record-verification` (noema#1876, the first merge, ruling "#1876 stays first"): the PLT-11 guards on `main` are red for `record_verification_result` until it merges, and this change edits the same guard files.

## Session 2026-12-26 · slice owner under IO (A2240)
Rulings (Architect, 26 Dec 2026, interim until the Steward commits them; AGENTS section 2.3): A2237 (migration number: next above `main`'s highest, so 0200 at the time; now 0228), A2240 (malformed anchor is an ERROR, not a halt; a true truncation still halts; the verifier reads as `record_verify` and a separate login with INSERT on the result table only writes the rows). Design A2090 (outside checkpoints before acting alone).

### Audit before build (AGENTS section 3a)
tasks.csv REC-07 row and merged PRs: #1153 (library), #1793 (REC-07 runs the anchoring; migration 0199). Done-when for this slice, from the ruling:

| Item | What `main` satisfies | Missing (built here) |
|---|---|---|
| A malformed anchor does not halt the tenant | `record/verify/anchors.go` `halts()` (k != ANCHOR_MALFORMED) and `TestAMalformedAnchorIsAlertedAndStoredButDoesNotStopTheTenant` | pinned again by the new tests; unchanged |
| A malformed anchor is told apart from a mismatch or truncation in the stored result and the status | none: stored result had `anchor_findings` only; `anchorstatus.classify` read every FINDINGS as STALE `ANCHOR_FINDINGS` | `anchor_malformed` column (0228), `AnchorReport.Malformed`, `anchorstatus` reason/last-result `ANCHOR_MALFORMED` (UNKNOWN, never CURRENT) |
| Tenant not CURRENT; acting alone stops; every consequential write needs confirmation; reads continue | `anchorstatus` read a malformed result as not CURRENT (STALE) | `anchorstatus.PostureOf` (pure: only CURRENT acts alone, every other state needs confirmation, reads continue). **The consumer is not on `main`**: Trust's key-and-anchoring check (SEC-24 PR 7) and the mode gate (#1790, `trust/modes`) are open PRs; there is no gate on `main` to wire. Built against the `anchorstatus` contract only. |
| The operator is alerted | `verify.verifyOne` calls `Alerts.ChainBreak` for every finding including malformed; `cmd/record-anchor` prints `RECORD_CHAIN_BREAK` kind `ANCHOR_MALFORMED` | pinned by tests (alert once per run, exit 1, never "clean") |
| A true truncation (and a mismatch) still halts | `halts()`; `TestAnOfflineRewrite...`, `TestAnAnchorThatDisagrees...` | new test: truncation next to a malformed object still halts and is not stored as malformed-only |
| The verifier reads as `record_verify`; its result rows are written by a separate role with INSERT on the result table only | none: migration 0199 gave `record_verify` INSERT | migration 0228, role `record_verify_result` and login `noema_verify_result` (init.sh), `cmd/record-anchor` second connection, PLT-11 entries |

### Overlap check (section 3b)
Open PRs (two pages of `repos/noemai-org/noema/pulls?state=open`). Overlapping paths: #1876 and #1874 both edit `platform/db/tenant_matrix_spec_test.go`, `tenant_matrix_test.go` and `testdata/tenant_sql_inventory.txt` (the PLT-11 review of the table): stacked on #1876's head `803de9133` (A773). #1874 does the same review; whichever merges second changes (A771). No open PR touches `record/verify`, `record/anchorstatus`, `cmd/record-anchor`, `deploy/compose/postgres`. #1790 (modes) will need to number its migration above 0200 (A2237) and may consume `PostureOf`.

### Decisions I took (each for the Architect to confirm or replace)
1. **migration 0228** (next above `main`'s highest 0199, A2237). 0199 is not edited. The migration is Tier 1: needs an independent migration read (C1) and SR.
2. **Stored malformed count, not a new outcome value.** `anchor_outcome` stays `FINDINGS`; `anchor_malformed` (default 0, at most `anchor_findings`, only on FINDINGS by the old count rule) says how many of the findings were malformed. The status reads "all findings malformed" as ERROR. A new outcome value would have changed the 0199 CHECK that the console and the other readers rely on.
3. **"ERROR" maps to the status state UNKNOWN** with its own reason `ANCHOR_MALFORMED` (not a new fourth state: UNKNOWN already means "known not to be CURRENT, and not a stop"; STALE stays for a finding that stops the tenant). `verify.TenantResult.Status` for a malformed-only tenant stays `BREAK` with the finding kind `ANCHOR_MALFORMED` (the existing test pins it, and the command's exit 1 is the operator's alert); the tenant's kill switch is not set.
4. **`PostureOf`** treats every non-CURRENT state alike (STALE, UNKNOWN, unknown values, the zero value). That is the safer reading; the ruling names only the malformed case.
5. **Separate login in the deployment.** `deploy/compose/postgres/init.sh` creates `record_verify_result` (NOLOGIN) and `noema_verify_result` (LOGIN, its own file-mounted secret `noema_verify_result_password`, which must differ from every other login's). Migrations never create a role (`TestNoMigrationAfter0001CreatesARole`), so `deploy/` had to change (`init.sh`, `assert_roles.sql`, `test_init.sh`, `test_init_publisher.sh`, `docker-compose.yml`, `secrets_local.sh`, README). `deploy/` is Tier 1 (SR reads it). `cmd/record-anchor verify` takes a second required setting `NOEMA_RECORD_ANCHOR_RESULT_DSN_FILE`; the other verbs never read it.
6. **Preflights.** The writer's login is refused unless it is not a superuser, a member of `record_verify_result` and not of `record_verify`, holds INSERT on the result table and no other privilege on it, on `record_event`, `record_chain_head` or `tenant`. Every verb refuses a verification login that is a member of the writer's role or holds any write privilege on the result table. The same connection string for both is refused before anything opens.
7. **PLT-11 entries.** `reviewedGrants["record_verification_result"]` = `{record_verify: S, record_verify_result: I, trust_rw: S}`; `verificationAppends` names the writer's policy; a new pool class `result-writer` (the anchors.go INSERT); `cmd/record-anchor/resultwriter.go` is a reviewed pool opener (it names no tenant-table SQL in the inventory's sense, so it has no inventory line); the matrix attacks `record_verify_result` as an all-tenant actor with only INSERT.
8. **An existing test was changed, not weakened.** `TestTheVerificationLoginAppendsAResultForAnyTenantAndCanChangeNoneOfThem` asserted the verifier could INSERT (the behaviour A2240 removes). It now asserts the verifier cannot and the writer can, with the same update/delete/truncate refusals for both. The verify package's world helper writes through the writer's connection.

### Open question for the Architect
A malformed object can never be removed from a write-once store, so a tenant that has one stays not CURRENT (acting alone stops) for ever, unless A2241's correction anchor is allowed to name a malformed object as well as a well-formed wrong one. A2241 as ruled covers "a well-formed but wrong anchor". Does the correction also void a malformed object (it has a key and a version id but no content to name)? I did not decide it: A2241 is the next slice.

## Adversarial QA checklist (what I actually ran; all with the sandbox pgsodium shim, never committed)
- [x] Red seen failing, own commit `1eb32335b` (scaffold `0bfb59c65` before it holds signatures only): 12 new platform/db tests, 11 in record/verify, 4 in record/anchorstatus, 8 in cmd/record-anchor failed before the migration and the code. Red not observed in CI (no CI yet).
- [x] Green: `go test -count=1` on `./cmd/record-anchor ./record/verify ./record/anchorstatus ./platform/db ./adapters/outcome_e2e` ok; the whole `./...` run on the final tree has the same failing set as the base `803de9133` (the 17 shim-related lines; see Evidence).
- [x] Hand mutants, each killed (below).
- [x] Boundary and fault cases: wrong tenant (a login of another tenant reads nothing, the writer reads nothing), wrong identity (the verifier as the writer, the administrator as the writer, a login with only an INSERT grant, a login in both roles), same connection string for both, an unopenable writer, a result that cannot be stored (the tenant is not clean), a malformed object next to a truncation, a malformed count above the findings, replay (two runs, two rows), crash points (the writer down: verify does not run).
- [x] Try-to-break: a taken-over verifier cannot forge a result (no INSERT; `TestTheVerifiersOwnConnectionCannotStoreAResultAndTheWritersCan`); a taken-over writer cannot read the Record or touch a tenant (`TestTheResultWriterAppendsForAnyTenant...`); anyone who can write to the store cannot shut a tenant down with a junk object (it is an ERROR, not a halt), and cannot hide a truncation behind one (`TestATruncationNextToAMalformedAnchor...`).
- [x] Non-root: the four packages' test binaries run as uid 65534 (`setpriv --reuid=65534`, TMPDIR on /dev/shm): `cmd/record-anchor`, `record/verify`, `record/anchorstatus` PASS in full; `platform/db` PASS on the matching tests.
- [x] `gofmt -l` empty, `go vet`, `golint` `[]`, `neutrality_guard.py` exit 0, gitleaks over `803de9133..HEAD`: no leaks. `git diff --stat 803de9133 HEAD`: 38 files, only the allowlist (the migration, `record/{verify,anchorstatus}`, `cmd/record-anchor`, `platform/db` guards, `deploy/compose/postgres`, `internal/testpg`, `adapters/outcome_e2e/pitr_test.go`, README rows).
- [x] The deployment part, rehearsed in a throwaway local cluster (a scratch copy of `deploy/compose/postgres` with pgsodium replaced by an accepting shim, as uid 65534): `test_init.sh` passes, including the new assertions (the verifier holds no INSERT on the result table and can read it; the writer can insert and is refused every read) and the refusal of a writer secret equal to the verifier's. Docker was not available, so `make net-matrix` and the compose file itself were not run.
- [x] `go test -race -count=1` (CI toolchain Go 1.24.13) ok on `./cmd/record-anchor ./record/verify ./record/anchorstatus` and on the matching `platform/db` tests.
- [ ] Not run: CI; `-race` over the whole module (the wide runs had no `-race`); the real pgsodium extension; Docker (`make net-matrix`).

## Index rows to add
- `services/core/migrations/README.md`: the 0228 paragraph (added in this change).
- `services/core/platform/README.md`, `services/core/README.md`, `docs/architecture.md`: row for `record/anchorstatus` Posture and the `record_verify_result` role (the IO adds them).

## Pre-work for the next agent
- Exact next step: A2241 (`feat/REC-07-correction-anchor`, stacked on this branch).
- Open questions: the one above.
- Files to read first: `services/core/record/anchor/checker.go`, `services/core/record/verify/anchors.go`, `services/core/migrations/0228_record_verification_result_writer.sql`.
- Do not touch: migration 0199.

## Evidence

Red commit `1eb32335b`; first failing lines seen locally (shim applied, not committed): `TestTheResultWriterHoldsInsertOnTheResultTableAndNothingElse`, `TestTheOnlyInsertPolicyOnTheResultTableIsTheWriters`, `TestAMalformedOnlyFindingIsNotCurrentAndSaysMalformed` (`status = ... STALE ANCHOR_FINDINGS`, want UNKNOWN ANCHOR_MALFORMED), `TestVerifyWritesItsResultsThroughTheResultWritersOwnLogin`.

Wide run `go test -count=1 ./...` in `services/core` with the shim, Go 1.24.13: base `803de9133` and this branch have the identical sorted failing set (17 lines: the tests whose forged signatures the shim accepts, `TestMigrateRefusesWhileAnExtensionEventTriggerIsEnabled`, `TestNoRuntimeRoleCanTouchTheControl`, and the packages `adapters/outcome_e2e`, `cmd/policypublish`, `execution/e2e`, `platform/db`, `record/chain`, `record/keyannounce`, `trust/policystore`), and 179 packages ok. One difference was found and fixed: `adapters/outcome_e2e` `TestPointInTimeRecoveryReturnsTheMigratedSchema...` builds its own cluster and needed the new role (`4d57c546f`).

Hand mutants (each edit, the test that killed it):
| # | Edit | Killed by |
|---|---|---|
| M1 | migration 0228 leaves INSERT with `record_verify` | `TestNoOtherRoleHasAnyPrivilegeOnTheResultTable` (`record_verify holds INSERT on record_verification_result`), `TestEveryTenantTableHasOnlyTheReviewedGrants` |
| M2 | the writer also gets SELECT | `TestTheResultWriterHoldsInsertOnTheResultTableAndNothingElse` (`holds [...INSERT ...SELECT], want ...INSERT and nothing else`) |
| M3 | `classify` never reads malformed | `TestAMalformedOnlyFindingIsNotCurrentAndSaysMalformed` |
| M3b | `Malformed >= Findings` | `TestAMalformedCountLargerThanTheFindingsIsNotTakenForMalformedOnly` |
| M4 | `halts()` always true | `TestAMalformedAnchorIsAlertedAndStoredButDoesNotStopTheTenant` (`a malformed object in the store stopped the tenant`) |
| M5 | a truncation does not halt | `TestAnOfflineRewrite...` (`the kill switch must be on for ten_aa only`), `TestATruncationNextToAMalformedAnchor...` |
| M6 | `ActAlone` for UNKNOWN | `TestOnlyCurrentAllowsActingAlone...` |
| M7 | the malformed count not stored / not counted | `TestAMalformedAnchorIsStoredAsMalformedAndReadsContinue`, `TestATruncationNextToAMalformedAnchor...` |
| M8 | the verifier writes through its reading pool | `TestVerifyStoresThroughTheWritersLoginAndRefusesAnyOtherLoginAsTheWriter` (`SQLSTATE 42501`) |
| M9 | the same connection string allowed | `TestVerifyRefusesTheSameConnectionStringForReadingAndWriting` |
| M10 | the writer preflight accepts anything | `TestVerifyStoresThroughTheWritersLogin...` (`verify with the administrator as the writer: exit 0, 2 rows`) |
| M10b | the writer preflight drops the membership check | **survived the first tests**; `TestALoginWithAnInsertGrantButNoMembershipIsNotTheResultWriter` added (own commit) and kills it |
| M11 | the verifier-can-write check removed | `TestAVerificationLoginThatCanAlsoWriteResultsIsRefused` |
| M12 | the migration's malformed-at-most-findings check dropped | `TestTheMalformedCountIsAPartOfTheFindingsAndOnlyOfAFindingsResult` |
| M13 | the writer's policy also for `record_verify` | `TestTheOnlyInsertPolicyOnTheResultTableIsTheWriters` |

Index rows to add (for the IO): `services/core/platform/README.md` / `services/core/README.md`: `record/anchorstatus` gains `PostureOf`; `cmd/record-anchor` gains `NOEMA_RECORD_ANCHOR_RESULT_DSN_FILE`; `docs/architecture.md`: the role `record_verify_result` and the login `noema_verify_result`; `status/README.md`: this file.

## Red commit evidence (A1737), added 26 Dec 2026 for SR's condition on #1881
Red commit `1eb32335b5bcac5ad50e5c4861648939c38d0e0b` ("REC-07: RED ..."). No CI run exists for it ("red not observed in CI"). Run locally in a clean detached worktree at exactly that SHA with the pgsodium sandbox shim applied (the shim was never committed; the worktree was deleted afterwards): `cd services/core && go test -count=1 ./record/... ./cmd/record-anchor/... ./platform/db/ -run 'Result|Verif|Anchor|Tenant|Reader|Malformed'`.
- Failing test (first in output order): `TestTheStoredMalformedCountIsReadBack` (`record/anchorstatus/pg_test.go:87`). First failing assertion: `ERROR: column "anchor_malformed" of relation "record_verification_result" does not exist (SQLSTATE 42703)`.
- Also failing at that SHA: `TestAMalformedOnlyFindingIsNotCurrentAndSaysMalformed` (`status_test.go:211`: STALE `ANCHOR_FINDINGS`, want UNKNOWN `ANCHOR_MALFORMED`); in `record/verify`: `TestACleanAnchoredRecordVerifiesAndTheResultIsStored` (`anchors_test.go:155`: `permission denied for table record_verification_result (SQLSTATE 42501)`), `TestAMalformedAnchorIsAlertedAndStoredButDoesNotStopTheTenant`, `TestAnAnchorThatDisagreesWithTheChainIsAMismatchBreak`, `TestAMalformedAnchorIsStoredAsMalformedAndReadsContinue` and others (same 42501 or missing column `anchor_malformed`).
- I read only the first lines of each failure; the output was filtered to `--- FAIL` and the first assertion lines and the run was cut at 40 lines, so the list is not exhaustive.

## Migration number (SR condition, 26 Dec 2026)
Checked: `origin/main` highest is `0216_principal_id_one_format.sql`. Release PR #1794 (`c99235a94`) holds `0217_mode_hold_recorded.sql` and `0218_handoff_one_index.sql`; open #1896 holds `0218_confirmation_request_signature.sql`; #1887 and #1837's `0213` are not above. This migration is renumbered `0217` to `0228`, file renamed and every reference updated (migration header, `migrations/README.md`, the tenant matrix/readers/isolation tests' comments, `anchorstatus/pg.go`, `verify/anchors.go`, `verify/README.md`, `deploy/compose/{README.md,postgres/init.sh,assert_roles.sql,test_init.sh}`). The header says the number is a claim, not a reservation.

## PR body corrections (IO to apply to the body of #1881)
- Replace every "0200" and "0217" that names this migration with "0228" (file `services/core/migrations/0228_record_verification_result_writer.sql`). "0200" in the body is stale: it was the number before noema#1787 took 0200 to 0211.
- Replace the head "662daeedd" with the current head (the SHA of the commit that holds this section).
- Say that the number 0228 is a claim: main's highest is 0216, #1794 holds 0217 and 0218, #1896 also claims 0218.
- Add: red `1eb32335b` evidence is in this status file (first failing test `TestTheStoredMalformedCountIsReadBack`, `anchorstatus/pg_test.go:87`, `column "anchor_malformed" ... does not exist`); no CI run for the red.

# Session 2026-12-28 · REC-07 (malformed and the result writer) · wave 3 pass (IO)

## Session summary
- What changed: merged `main` (dd9480c1f); the migration is now `0228_record_verification_result_writer.sql` (main took 0220 to 0227, so the number moved above main's highest; whichever merges second renumbers, A2304); the writer's two privilege checks (`verifierCannotWriteResults`, `preflightWriter`) now also use `has_any_column_privilege`, so a column-level grant is seen (SR2 on #1881, non-blocking item 3): red `012e826c8` (two tests, `TestAVerificationLoginWithOnlyAColumnGrantToWriteResultsIsRefused` and `TestAResultWriterWithAColumnGrantOnTheRecordIsRefused`, which failed at their first assertion: exit 0 where 2 was wanted), then the green commit; `record/verify/README.md` says what the PR does not do (a malformed anchor keeps the tenant UNKNOWN until #1882, `PostureOf` has no non-test caller on `main`) and how to create the writer's role and login on an existing database (C1 conditions 1 and 2); `docs/runbooks/README.md` names that as not covered.
- A2261 exception, cited: the Architect's ruling A2301 (Interim, relayed; not committed until the Steward records it) keeps UPDATE for `record_verify` on `tenant.kill_switch`: it is already column-level (`GRANT UPDATE (kill_switch) ON tenant`, migration 0006) and set-only (0017, 0030). No code change.
- Risks: the stricter checks could refuse a legitimate writer; the whole `cmd/record-anchor` test package passes with the real database (the writer login is a member of `record_verify_result` alone).
- Tests added: the two above (REQ-SEC-004, INV-11, A2240). Regression cases: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's counting read at this head; C1's read of 0228 (it was 0219 when C1 read it; the number moved, the SQL did not).
- Do not touch: the restricted writer's role names.
