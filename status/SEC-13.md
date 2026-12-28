# SEC-13 · DEBT-01 closure evidence

Task: SEC-13 (owner SR; REQ-AUD-006; needs EXE-08). Done when: "DEBT-01 closed by EL with the evidence, or kept open with the gap named" (G3).

# Session 2026-12-26 · SEC-13 (BO1 fork; Tier 1 paths: key and identity, SR reads)

## Audit (AGENTS 3a) against `main` at `8cdc71000`, DEBT-01's six closure criteria
| Criterion (docs/poc/execution/debt.md, DEBT-01) | What `main` satisfies | Missing |
|---|---|---|
| (1) Founders decide the receipt-signature design, a PERD version and a decision record adopt it | `DEC-2026-11-01-receipt-and-record-signing` (docs#80, merged 3 Nov per the register). Whether PERD v1.20 carries it was not re-read here | Confirm PERD amendment is merged (Steward) |
| (2) Receipts reach `execution_receipt` only through a verifier holding a public key, INSERT out of `execution_rw`'s reach | migration `0013_receipt_signature.sql`: `receipt_insert`, `execution_receipt_verify` trigger `ENABLE ALWAYS`, `noema_sig.verify`; direct INSERT refused: `platform/db/sig_test.go` `TestAForgedReceiptIsRefusedByEveryPath` | A catalog pin that nothing else can write a receipt: **added here** (`platform/db/debt01_closure_test.go`, 2 tests) |
| (3) Failing-first test: `execution_rw` cannot void a grant with a forged well-formed receipt, by INSERT or any function | `sig_test.go` `TestAForgedReceiptCannotVoidASpentGrantOnTheHeldGuard`; `grant_void_test.go` `TestAForgedReceiptDoesNotVoidASpentGrant`, `TestMoreThanOneReceiptDoesNotVoidASpentGrant`, `TestAGenuinelySignedAcknowledgementDoesNotVoidASpentGrant` | CI run link at the head (not read here) |
| (4) Rotation test of REQ-SEC-005 for the receipt key | `sig_test.go` `TestRotationAcceptsTwoActiveKeysAndRefusesARetiredOne`, `TestARevokedKeyIsRefusedAndRemembered`, `TestConcurrentKeyRegistrationNeverLeavesThreeActiveKeys` | Receipt-key rotation drill (SEC-09) evidence: a run, not named here |
| (5) Outcome verifies the receipt's signature too (SoT 13.1, OUT-01) | `outcome/receiptsig/receiptsig.go` and its tests; `outcome/request/reader.go:38,100` calls `Signatures.Check` and refuses a store with none (`:87`) | CI link at the head |
| (6) EL closes the entry with the evidence | not done | **EL's act**: this task cannot close it |
| (7) `noema#94` and `noema#90` merge only after (1) to (6) | both are CLOSED, not merged. The `SPENT -> VOID` transition is in migration `0014_grant_spent_void.sql` on `main` | EL/Steward: record that #94/#90 were superseded by `0013`/`0014` |

Reading: criteria 2 to 5 have code and tests on `main`; 1, 6 and 7 are recorded decisions or EL acts. **The entry stays open until EL closes it**, with the gap named: the CI run link at the final head of each test above, the SEC-09 rotation drill run, and the Steward's note that #94/#90 were superseded.

Overlap (3b): no open PR touches `platform/db/debt01_closure_test.go`; the file is new, tests only, no migration.

## Session summary
- What changed: `services/core/platform/db/debt01_closure_test.go` (`debt01Violations`, one catalog reader, and the clean-database test) and `debt01_mutants_test.go` (19 planted second paths and extra privileges, each in a fresh migrated database), this file.
- Why: criterion 2 had tests for the forged insert, but none that a second writer or a privilege grant would fail. SR2 showed the first pin stayed green with a SECURITY DEFINER procedure, a BEGIN ATOMIC function, a quoted table name, an updatable view, `WHEN (false)` on the trigger and others. The pin now reads full function definitions in every non-system schema, views, rules, the ACLs (table, column, PUBLIC), the runtime powers' membership of `noema_migrator`, EXECUTE on `receipt_insert` and the key functions, and the trigger's function, timing, event, WHEN and enablement. What it checks, and no more: a later migration that adds one of those 19 kinds of path fails `TestDebt01TheReceiptTableHasOneWriterAndOnlyTheVerifierFeedsIt`; a path of a kind not listed (SQL assembled from pieces that never name the table, for example) is not caught.
- Closure gap EL should know (SR2 finding 3): `noema_migrator`, and so anyone holding the migration login, can `key_register` a `core-execution` key and can disable the trigger. That is the trust root of the control, not `execution_rw`'s threat; DEBT-01's closure note must say so.
- Proof the pin can fail (A2323): red commit `ef4fb7141` (the 19 cases against the old logic, which stayed green on the first 13), green commit after it. Run links are in the PR body.
- Risks: tests only; no production code. They need the pgsodium test cluster (CI); **no PostgreSQL server in this container, so they were compiled and vetted (`go vet`) but not run here, and no red was observed.** They pin an existing control, so they are expected green at once; a mutant (a second `INSERT INTO execution_receipt` function, or `GRANT INSERT ... TO execution_rw`) should fail them, but that was not run.
- Tests added: REQ-AUD-006, REQ-EXE-004, INV-04.
- Regression cases added: the two tests. Debt entries: none new; DEBT-01 stays open. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read CI on this PR's head and link it in DEBT-01's closure evidence; run the mutants above in CI or on a cluster with pgsodium; EL decides closure.
- Open questions (EL): does the PERD amendment (criterion 1) merge state satisfy; supersede record for #94/#90.
- Files to read first: `services/core/migrations/0013_receipt_signature.sql`, `platform/db/sig_test.go`.
- Do not touch: held-out/oracle, migrations 0013/0014.

# Session 2026-12-28 · SEC-13 · BO1: review sweep of noema#1911 (Codex, SR2, SR)

## Session summary
- What changed (PR https://github.com/Noemai-org/noema/pull/1911): SR2's blocking condition 1 (four faults the pin missed: A, B, E, L). Red `ef9028de9` adds four planted faults to `debt01_mutants_test.go` (24 cases now); green `893b62a0b` (pushed by another agent on this branch; my own duplicate green was dropped, A771) changes the pin: of the triggers that fire on INSERT there must be exactly one, running `public.execution_receipt_verify()` itself (A and B); the verifier's text must hash to the text migration 0013 created (E; replaces the regex over `prosrc`); no table inherits from or is the parent of the receipt table (L). The claim in the test header, this file and the PR body is narrowed to what is checked.
- Not proven here: no PostgreSQL 17.11 with pgsodium in this container, so neither commit ran locally beyond `go vet`; CI is the first run. The red run was queued at the time of writing (A770: "red not observed in CI: queue" comment posted on the PR).
- Finding table:

| Reviewer, date | Finding | State at the current head |
|---|---|---|
| SR2 26 Dec 1 | the pin stays green with the property false (procedure, BEGIN ATOMIC, quoted name, view, WHEN (false), RETURN NEW, column grant, role membership, EXECUTE grants) | fixed; SR2 confirmed cases 1 to 15 red as planted at `f41a9d4c0` |
| SR2 26 Dec 2 and 17:51 3 | the claim is false as written | narrowed in this sweep (header, this file, PR body): the pin catches the 24 planted kinds only |
| SR2 26 Dec 3 | `noema_migrator` can register a key | named in the closure note (above); fixed |
| SR2 27 Dec new 1 | mutant case poisons the cluster | fixed at `baf1a176f` (probe roles, cleanup); SR2 confirmed |
| SR2 17:51 condition 1: A, B, E, L | four faults still pass the pin | red `ef9028de9`, green `893b62a0b` (pushed by another agent on this branch; my own duplicate green was dropped, A771); CI proof pending |
| SR2 17:51 condition 2 | body links the green run at `baf1a176f` and drops failed/pending lines | done in the body |
| SR2 17:51 condition 3 | case 16 no variant on `execution_rw` itself | OPEN, non-blocking: case 16 still plants on the probe role `debt01_probe_member`; the pin's check on the named role `execution_rw` is not exercised by a planted membership. Reason: a membership on `execution_rw` outlives the case in the shared cluster and poisons two other tests |
| SR2 condition 4 | SR does the SEC-13 validation itself before EL closes DEBT-01 | SR's |
| Codex 27 Dec 00:36 and 10:47 | all paths from the live catalog; closure pending until EL/SR reproduce effective grants on a real database and the rotation drill passes; CI on the exact head | DEBT-01 stays OPEN; the pin reads the catalog of the migrated test cluster, not a deployed database; the rotation drill has not run |
| SR 27 Dec 20:44 | counting read NOT READY: Draft and substance | open by design |

## Pre-work for the next agent
- Exact next step: read CI at the head (the DB tests run in `core`); if a new case is red as planted, the red is the proof; if the clean-database test is red, read the violation text (the trigger row format or the verifier hash are the likely causes).
- Do not touch: held-out and oracle material; migrations 0013 and 0014 (a migration that changes the verifier must change the hash pin in the same pull request).
# Session 2026-12-28 · SEC-13 · IO: SR2's blocking findings on noema#1911 at `baf1a176f`

| SR2 finding | Action | Evidence |
|---|---|---|
| Blocking 1: the pin stays green with A (same-named verifier in another schema), B (second BEFORE INSERT trigger), E (verifier text in a comment), L (inheriting child table) | the trigger check compares the function's identity (`tgfoid = 'public.execution_receipt_verify()'::regprocedure`) and requires exactly one non-internal INSERT trigger on the table; the verifier body check compares `md5(prosrc)` with the body migration 0013 created (read from the embedded migration); a new check refuses any `pg_inherits` row on either table | cases A, B, E, L in `debt01_mutants_test.go`: red `ef9028de9` (BO1's four cases, run locally against the old pin on PostgreSQL 16 with the local pgsodium stand-in: each "the pin stays green with this fault planted"), green the commit after it; all of `TestDebt01*` pass locally |
| Blocking 1 (claims): narrow the claim in the test header, status file and PR body | the header of `debt01_closure_test.go` now lists what is read and says what is not: dynamic SQL that never names the table, an extension, and the migration login | header text |
| Non-blocking 3: case 16 no longer plants on `execution_rw` | a new case plants `GRANT noema_migrator TO execution_rw WITH INHERIT FALSE, SET TRUE`, revokes it in cleanup and asserts the pin reports nothing afterwards | `TestDebt01EachPlantedSecondPathMakesThePinFail/execution_rw_itself_is_made_a_member...` (red `8f09b3152` added it with the cleanup; it passed at once, because the pin already read `execution_rw`) |
| Non-blocking 2: PR body links the green run | PR body updated with the CI state read at the new head | PR body |
| Non-blocking 4: SR does the SEC-13 validation | not fixable by IO: SR's act | none |
| Codex: independent reproduction on the real database and the rotation drill (SEC-09) | not fixable by IO: needs EL/SR to reproduce and the drill to run; DEBT-01 stays open | none |

# Session 2026-12-28 17:05 WAT · SEC-13 · BO1 fork (Founder order of 28 Dec 2026)

- What changed ([#1911](https://github.com/Noemai-org/noema/pull/1911)): this section only. Ruling 7 (migration numbers): this PR adds no migration file (its files are two Go tests and this status file), so it holds no number to renumber.
- The PR is marked Ready under the Founder's order of 28 Dec 2026, which overrides the "Draft until green" line of AGENTS section 11 for this wave. DEBT-01 stays open: the pin reads the catalog of the migrated test cluster, not a deployed database, and the rotation drill has not run.
- Attack pass (this session): read the PR's file list (`debt01_closure_test.go`, `debt01_mutants_test.go`, this file; nothing under `migrations/`); checked that the claim in the test header names what is not read (dynamic SQL that never names the table, an extension, the migration login). Not run here: the database tests (no PostgreSQL 17.11 with pgsodium as a non-root user); CI is their first run. The 24 planted kinds of the mutants test are the attacks on the pin itself.
- Still open, with owners: SR's SEC-13 validation (SR); EL or SR reproducing the effective grants on a real database (EL); the rotation drill (SEC-09).
