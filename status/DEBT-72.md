# DEBT-72 · context-snapshot.v2 (ruling A1099; owner C2 by A1487)

Date: 2026-12-18 · Owner: C2 · Status: step 1 done (audit and design, read-only; no code, schema, migration or test changes) · Step 2 not started

This file defines no requirement, contract or decision. It records what was read, what was found, the proposed v2 shape and the plan for step 2. The debt entry is DEBT-72 in `docs/poc/execution/debt.md` (docs repository). Ruling A1487 gave the owner and the plan; it is relayed and not yet committed (AGENTS §2.3), so nothing here is authority.

## 1. What was read

- Main at `ae9161e2a`; `integ/gw1` (noema#1516) at `7d759010e`, read only with `git diff --name-only origin/main...origin/integ/gw1` (734 files) and `git show`; nothing checked out from it and nothing pushed to it.
- `contracts/schemas/context-snapshot.v1.json`, `enums.v1/v2/v3`, `common.v1/v2`, `contracts/README.md` (enums.v3 note), `contracts/LEGACY.md`, `contracts/legacy-versions.json`, `tools/ci/neutrality_guard.json` and `neutrality_baseline.json`, and every non-generated consumer found by `grep -rn 'context_snapshot\|ContextSnapshot\|CONTEXT_SNAPSHOT_SEALED\|reconciliation_classification\|StoredName\|ParseClassification'` over `services`, `contracts`, `benchmark`, `deploy`, `packs`, `tools` and `ui`.
- Nothing held out or oracle (INV-22) was read.

## 2. The domain-shaped members of context-snapshot.v1, from the baseline

| Member of v1 | Domain-shaped? | Evidence |
|---|---|---|
| `reconciliation.classification` (`context-snapshot.v1.json:35`, `$ref` `enums.v1.json#/$defs/TransactionClassification`) | **Yes, by value, not by name.** Four of its twelve values carry industry words: `DEBIT_POSTED_CREDIT_UNCONFIRMED`, `SETTLEMENT_PENDING`, `REVERSAL_PENDING`, `REVERSED_CONFIRMED`. The same four are renamed in `enums.v3` (A1067): `ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED`, `FINALITY_PENDING`, `COMPENSATION_PENDING`, `COMPENSATION_CONFIRMED`. | `enums.v3.json` (`TransactionClassification`), `contracts/README.md:586-600`, `trust/reconcile/legacy_names.go:13-18` |
| every other member (`schema_version`, `tenant_id`, `correlation_id`, `snapshot_id`, `evidence_ids`, `reconciliation.reconciliation_id`, `evidence_set_hash`, `sealed_at`) and v1's title and description | No. The guard's term list (`tools/ci/neutrality_guard.json`, 13 fin terms and 10 other-industry terms) finds nothing in the file. | scan of the file against both term lists: no hits |

**What the baseline says about it, stated exactly.** `tools/ci/neutrality_baseline.json` has **no entry** for `contracts/schemas/context-snapshot.v1.json`, for its generated models (`internal/contracts/context_snapshot_v1_gen.go`, `noema_model/contracts/context_snapshot_v1.py`), for `evidence/snapshot/seal.go` or for `trust/reconcile/legacy_names.go`. The old names are held in `enums.v1.json` (DEBIT 1, REVERSAL 1, SETTLEMENT 1, customer 1) and `enums.v2.json` (the same plus settlement 1), which stored Record events still use and which v2 does not change. So the ruling's "baseline hits for it removed" has **nothing to remove today**: no baseline count falls when v2 merges. What v2 does remove is the reason for three things, which I will remove or mark in step 2: the one writer path of old names (`StoredName`, `trust/reconcile/legacy_names.go:34`, called at `evidence/reconciler/reconciler.go:113`), v1's entry in `allowed_references` (`contracts/legacy-versions.json`, `context-snapshot.v1.json` to `enums.v1.json`), and the rule `contracts/README.md:600` ("Not repointed ... `context-snapshot.v1`"). I report this to the Founders so that nobody counts a baseline drop that will not come.

## 3. The v2 shape

`context-snapshot.v2.json` is v1 with exactly three kinds of change, and nothing else. The diff of v1 against the proposed v2 (built by script, checked below):

| Line of v1 | Change in v2 | Why |
|---|---|---|
| `$id` (line 3) | `.../context-snapshot.v2.json` | a new file; v1 is never edited (AGENT-15, A889) |
| `schema_version` (line 9) | `{"description": "Contract version of this snapshot: major 2. A v1 snapshot carries major 1 and is not valid here.", "type": "string", "pattern": "^2\\.[0-9]+$"}` instead of the `SchemaVersion` `$ref` | the pattern every v2 and v3 contract in this repository uses (`decision-grant.v2`, `decision-record.v3`, `explanation-facts.v3`) |
| `$ref` to `common.v1.json` (8 places) | `common.v2.json` | `common.v1` is legacy (NEU-06, A1383): a new schema may not `$ref` it. `common.v2` holds every definition v1 uses (`TenantId`, `CorrelationId`, `SnapshotId`, `EvidenceId`, `ReconciliationId`, `Hash`, `Timestamp`), byte for byte (its own description says so) |
| `reconciliation.classification` `$ref` (line 35) | `enums.v3.json#/$defs/TransactionClassification` | the one domain-shaped member |

Unchanged: the member names, `required`, `additionalProperties: false`, the empty-set `if/then/else` on `evidence_set_hash`, and the whole description of `evidence_set_hash` (the construction of DEC-2026-10-16 C1: only the `(evidence_id, payload_hash)` pairs, sorted, length-prefixed, SHA-256). **The classification is not an input to the hash.**

Checked now (a script over the repository's own schemas with `jsonschema` 4.26, not committed): the proposed v2 accepts all twelve `enums.v3` names with `schema_version` `2.0`; it refuses each of the four old names; it refuses `schema_version` `1.0` for every name; v1 still accepts the four old names and refuses the four new ones. Result for the sixteen names: 12 accepted by v2, 4 refused by v2; 12 accepted by v1 (eight shared, four old), 4 refused by v1. The guard's term scan of the proposed v2 finds nothing, as for v1.

## 4. Every consumer

| Consumer | Where | What it does with the snapshot | What v2 changes |
|---|---|---|---|
| Sealer: the writer | `evidence/snapshot/seal.go:21` (`schemaVersion = "1.0"`), `:37` (`Input.Classification` is a plain string), `:42-52` (`Reconciliation`, `Sealed` structs), `:107-108` builds the document, `:110` appends `CONTEXT_SNAPSHOT_SEALED`, `:114-115` INSERTs the row | writes the payload and the row in one transaction | version string, classification values for four classes. **It does not check the closed set**: `Input.Classification` is checked only by the regex `^[A-Z][A-Z0-9_]*$` (`readseal/readseal.go:93,156`; migration `0020_context_snapshot.sql:53`), and the DB test seals `"CONSISTENT"` (`seal_test.go:35`), which is in no enum. v2 names a closed list, so the writer should hold it (see §7, Q4). |
| The classification the writer is given | `evidence/reconciler/reconciler.go:112-113` (`res.Classification.StoredName()`), `trust/reconcile/legacy_names.go:31-39` | writes the old name for the four renamed classes "until a snapshot version that names enums.v3 exists" | the only caller of `StoredName` in non-test code; it goes away when the writer writes v2 (test: `legacy_names_test.go:69-70,81-83`) |
| Reader of the stored row: Trust's re-classification | `orchestrator/portadapters/trust/reconciler/store.go:64,93`, `reconciler.go:183,246` | `reconcile.ParseClassification` reads old and new names as the same class | none: it reads both |
| Freeze row | `orchestrator/portadapters/trust/freeze_row.go:52,209-227` | compares the stored classification with `CONTRADICTORY_STATE`, a name v2 does not change | none |
| **Explanation facts and templates** | `explanation/factsource/rowreader/read.go:122,193` (reads the column), `source.go:163,187-188` (`s.advice[rows.Classification]`, `Classification: rows.Classification`), `explanation/explanation.go:174,207,299` (template key `<locale>/<outcome_id>/<classification>`) | uses the stored string as the key of the pack's templates and advice, by string equality, with no alias | **breaks for the four classes** when new snapshots store new names. See §5. |
| Column | `migrations/0020_context_snapshot.sql:53` | `CHECK (... ~ '^[A-Z][A-Z0-9_]*$')`, no closed list | none. New names store without a migration. |
| Record chain | `record/chain/types.go:59`, `record/chain/verify.go:131-139` | the event type is in the list; the verifier checks the event's own `schema_version` (record-event), not the payload's | none. `record-event.v5` does not list a payload for this type (`grep` of `record-event.v5.json`: the name appears only in the type enum, line 25), so no new record-event version is needed. |
| Reconstruction | `record/reconstruct/project.go:84` (`observedKeys`), `:337-341` | serves only the top-level payload keys `classification`, `fact_status`, `source`. The snapshot payload nests the classification under `reconciliation`, so **reconstruction serves nothing from it**. | none |
| Export (the benchmark `audit_record`) | `record/export/table.go:16` | names the event's action, no payload | none |
| Replay (REC-11) | `record/replay/replay.go:30-38` (`Recorded.SnapshotID`), `trust/intake/ports_t10_t12.go:44-55` (`PolicyQuery`) | the policy stage is asked the snapshot's ID and facts; the classification is not a member of `PolicyQuery` or of `Recorded` | none for the verdict; see §6 |
| The state event | `trust/recorder/state_events.go:115,76-84`, `orchestrator/portadapters/trust/recorder.go:377-383` | `STATE_RECONCILED` carries the classification from T10's `Reconciliation`, which is the **new** name (`reconciler.go:183,195` returns `sealed`, a `reconcile.Classification`) | none. See finding F2. |
| Benchmark observed classification | `benchmark/runner/reconstruction.py:125`, `benchmark/replay/compare.py:13` | the last `OBSERVED_STATE` item's `classification` fact, which is `STATE_RECONCILED`'s | none: not read from the snapshot |
| Generated models | `internal/contracts/context_snapshot_v1_gen.go`, `internal/contracts/registry_gen.go`, `noema_model/contracts/context_snapshot_v1.py`, `registry.py:37,333`; no TypeScript type (`ui` does not read it) | v1 only | v2 adds `context_snapshot_v2_gen.go` and `context_snapshot_v2.py`, registry rows, and `tools/codegen/shape_refusals.json` rows |
| Fixtures | `contracts/fixtures/valid/context-snapshot/{empty_set_hash,three_items}.json`, `invalid/context-snapshot/` (7 files plus `expectations.json`), `tools/codegen/shape_refusals.json:188-190` | pin v1 | v1's stay unedited; v2 gets its own directory |
| Goldens | none holds this payload. `evidence_set_hash` vectors (CON-04) hash the pairs only. No file under `testdata`, `tools` or `benchmark` carries `CONTEXT_SNAPSHOT_SEALED` or `reconciliation_classification`. | n/a | none to regenerate in step 2, **stated as checked** (grep over the whole tree). |
| DB tests and the init script | `deploy/compose/postgres/test_init.sh:112`, `evidence/snapshot/db_test.go`, `orchestrator/portadapters/trust/{evidence_db,routescopes_db,reconciler/*_db}_test.go` | insert rows with free classification strings | none needed |
| Docs naming the snapshot | `contracts/INVENTORY.md:120`, `contracts/README.md:246,252,600`, `contracts/LEGACY.md:50`, `contracts/legacy-versions.json:99,103,336`, `contracts/schemas/README.md:113`, `evidence/snapshot/README.md`, `packs/fintech/explanation/facts-inventory.md` | | step 2 updates the first five; the last three are other owners' |

## 5. Findings the Architect and the Founders need

- **F1. v2 removes no baseline count.** See §2. The neutrality gain is real but is not a baseline drop: the writer stops writing four old names, and one code path (`StoredName`) and one `allowed_references` entry leave.
- **F2. The Record already holds two names for one decision.** `STATE_RECONCILED` is written with the new name (`reconciler.go:195` returns `sealed`, the parsed class) and `CONTEXT_SNAPSHOT_SEALED` with the old (`StoredName`). A reader who joins the two events of one decision sees `FINALITY_PENDING` and `SETTLEMENT_PENDING` for the same class. v2 ends that for new decisions; old Record rows stay as written.
- **F3. The explanation path does not read old names as aliases of the new, although `contracts/README.md:599` says the core does.** The README says an explanation template key or an advice key that still carries an old name "stays readable: the core reads each old name as an alias of its new name through one table". `ParseClassification` is called in `trust/reconcile/ruleset.go:253,300`, `cmd/core/compose_reconciler.go:35`, `trust/recorder/state_events.go:115` and the Trust reconciler, and **nowhere under `explanation/`** (`grep -rn 'ParseClassification\|A1067\|legacyClassification' explanation`: no match). Pack data holds only the old keys: `packs/fintech/templates/en-NG.json` has `SETTLEMENT_PENDING` (5 keys) and `REVERSED_CONFIRMED` (5 keys) and none of the four new names; `packs/fintech_v1.json:2478` `explanation_advice` has `DEBIT_POSTED_CREDIT_UNCONFIRMED`, `SETTLEMENT_PENDING` and `REVERSAL_PENDING`, and none of the new. Today this is harmless because the snapshot stores the old name. **The day a writer stores `FINALITY_PENDING`, the explainer finds no template (`ErrNoTemplate`, `explanation.go:27`) and no advice for that class, and the explanation is blocked (fail closed, nothing guessed).** That is a user-visible regression in the four classes. It is why step 2 must not switch the writer before the explainer reads both names. Both packs' files (`packs/fintech_v1.json`, `en-NG.json`) are also in noema#1516's diff, and pack data and its pins (DEBT-77) are not mine to change.
- **F4. The sealer holds no closed set.** See §4, first row. This is not new, and it predates v2; v2 is the first contract that can state the set in a generated type, so the fix belongs with step 2 (Q4).

## 6. Replay determinism (INV-21) under v2

**Byte-identical, by construction and to be shown by tests:**
- `evidence_set_hash` for the same evidence set (the classification is not in the hash; `snapshot.SetHash` takes pairs only; migration 0020 recomputes it in the database from the stored rows).
- `evidence_ids`, `snapshot_id` minting, `sealed_at` truncation, the row's other columns, the `STATE_RECONCILED` payload, the decision record, the policy query (`SnapshotID`, no classification), the replay verdict (`SAME`), the benchmark's observed classification and `audit_events` list (`compare.py:13`).
- Every snapshot, event and row already stored. The Record is append-only: v1 events stay as written and stay readable; nothing is migrated. The unchanged eight classes keep their names.

**Changes, for new snapshots only:**
- the payload's `schema_version` (`1.0` to `2.0`), so **the payload bytes, the payload hash and the chain hash of every new `CONTEXT_SNAPSHOT_SEALED` event differ** from what v1 would have written for the same evidence, including for the eight classes whose name does not change;
- the classification value for the four renamed classes, in the payload and in the row.

**What this means for a replay or a rerun.** A replay of a decision recorded under a v1 snapshot reads the stored rows and the stored hash, which do not change, so it is `SAME`. A fresh rerun after the switch produces a chain whose `CONTEXT_SNAPSHOT_SEALED` events differ in payload hash from a rerun before the switch. Any comparison of two runs that includes a payload hash or a chain hash across the switch is DIFFERENT by design (the benchmark's own compare does not read them: `compare.py` `LIMITATIONS`). I will say so in the PR of step 2, and I will not claim IDENTICAL across the switch.

The main risk is the one in F3. The second is a mixed table: after the switch the column holds old names (old rows) and new names (new rows), so every reader must accept both. The Trust reader and the freeze row do (§4); the explainer does not yet.

## 7. Step 2: plan, slices and the questions for the Architect

**Overlap with noema#1516** (`git diff --name-only origin/main...origin/integ/gw1`). Paths step 2 touches that are in its diff: `contracts/INVENTORY.md`, `contracts/README.md`, `contracts/LEGACY.md`, `contracts/legacy-versions.json`, `tools/codegen/shape_refusals.json`, `internal/contracts/registry_gen.go`, `noema_model/contracts/registry.py`, `orchestrator/portadapters/trust/reconciler/reconciler.go`, `evidence/readseal/readseal.go`, `tools/ci/neutrality_baseline.json` (released by A1420, lowering only), and the pack files named in F3. So **step 2 stacks on `integ/gw1`** (first line of the PR body "STACKED ON #1516. Do not merge until #1516 has merged."), merging `integ/gw1` into the branch with no rebase, and never pushing to it. Paths that are clear of its diff: `evidence/snapshot/*`, `evidence/reconciler/reconciler.go`, `trust/reconcile/legacy_names*.go`, `explanation/factsource/rowreader/*`, `tools/contracts/legacy_versions.py`.

**Slice A: the contract (no behaviour change).** Red tests first, pushed alone and seen failing in CI:
1. `tools/contracts/test_context_snapshot_v2.py`: the proposed matrix of §3 (12 accepted, 4 old refused, `1.0` refused, null, unknown member, empty set with another hash, a receipt state `OUTCOME_UNKNOWN`), and a test that v2 differs from v1 in exactly the three ways of §3.
2. A Go test that the generated v2 classification enum equals `reconcile`'s twelve (as `TestTheClassificationsOfTheReconciler...` does for v1).
3. The fixtures `contracts/fixtures/{valid,invalid}/context-snapshot.v2/` and the `shape_refusals.json` rows.
Then green: `contracts/schemas/context-snapshot.v2.json`; `tools/codegen/generate.py` output (Go, Pydantic, registry); `INVENTORY.md` row; a `README.md` section (migration note: what changed, what stays valid, who maps what, tests); `legacy-versions.json`: v1 in `not_legacy` with a reason while the core still writes it (the same treatment as `approval-packet.v1` in noema#1516, A1449; the check forces one of the two). The core still writes v1, so every written byte is as before.

**Slice B: the writer and the readers (behaviour change; needs Q1 answered).** Red first: the sealer writes `schema_version` `2.0` and the twelve names; the old four are never written; a table with both name sets is read by the Trust reader, the freeze row and the explainer; replay of a decision on a v1 snapshot and on a v2 snapshot of the same evidence is `SAME` with the same `evidence_set_hash`; the same evidence set hashes the same under both writers; a snapshot sealed with a name outside the twelve is refused by the writer. Green: `seal.go` writes v2 (and `Sealed` is the generated type, with `snapshot`'s hash code unchanged); `StoredName` and its test are removed (`legacyClassificationNames` stays: `ParseClassification` still reads old stored values); the explainer reads both names (Q1); v1 moves from `not_legacy` to `legacy` and v1's `allowed_references` entry goes (LEGACY.md table and the README note updated); `contracts/README.md:600` is updated (the line "not repointed: `context-snapshot.v1`" is no longer true).

**Hard limits kept:** no recording or model-pipeline file edited (A1386); no threshold, TTL, budget or limit touched (AGENT-16); no migration (the column's check is generic, §4); no pack file edited by me; no oracle or held-out path; neutral names only (INV-14).

**Both Founders approve a contract change (AGENT-15; A1487).** The slice A PR body will say so. This status PR changes no contract.

### Questions (smallest safe default for each; none is decided by me)

- **Q1 (blocks slice B). How does the explainer read the four renamed classes?** The README promises the aliasing (§5 F3) and the code does not implement it. Default: one mapping from a stored name to the pack's key, applied where the explanation facts are built (`rowreader/source.go:163-188`), using the same single table that already exists (`legacyClassificationNames`), so a template or advice key written under either name is found. This needs the explainer to import the name table without importing Trust's decision code (SoT §51: explanation output is never imported by decision, grant or verdict code, and `trust`, `execution` and `outcome` do not import each other's internals); the table can move to a small neutral package that both read. The alternative, pack keys renamed to the new names in `packs/fintech/templates/en-NG.json` and `packs/fintech_v1.json`, is pack data (a Founder-owned lane, pin and manifest hash changes, DEBT-77) and is not mine to make. Evidence that would invalidate the default: a pack whose template or advice key is a name in both sets for different classes (there is none: the eight unchanged names are the same in both).
- **Q2. Does slice A merge before slice B?** Default yes: slice A changes no byte written and gives the Founders something to approve; slice B follows once Q1 is answered. Evidence that would invalidate it: a decision to write v2 and read both names in one change.
- **Q3. `contracts/README.md:599` says something the code does not do.** Default: the first PR that touches that note (slice A's migration note) states what is and is not implemented today, so nobody else relies on it. I do not edit the older section in place.
- **Q4. Should the writer hold the closed set?** Default: yes, in slice B, by the writer taking the generated type (the enum `TransactionClassification` of `enums.v3`), not by a new regex. It needs the existing DB tests that seal `"CONSISTENT"` to use a real class (a test change, not a threshold change). Evidence that would invalidate it: a test whose point is that the database accepts any upper-case word.
- **Q5. Who approves the explainer change?** The explanation path is the Voice and Explanation lane; I will ask the Steward to name the reviewer before slice B starts.

## 8. Not done, stated plainly

- No contract, schema, fixture, model, migration, test or pack file is changed by this PR.
- Step 2 is not started. It waits for the Architect's answer to Q1 (slice B) and for noema#1516 to merge or for the stack (slice A can start on `integ/gw1` at once).
- I did not run the replay, the explainer or any DB test against v2, because there is no v2 yet; the claims in §4 and §6 about what v2 changes are from the code (file and line cited) and from the data, and slice B's red tests are where they become tests.

## Session 2026-12-18 17:45 WAT · DEBT-72

## Session summary
- What changed (PR links): this file only (the audit and the design of step 1).
- Why: ruling A1487 (relayed), debt entry DEBT-72, AGENT-15.
- Risks, and how they are contained: documents only. The risk the audit found (F3) is contained by not switching the writer until the explainer reads both names.
- Tests added: none. Regression cases added: none. Debt entries: none new; DEBT-72's owner is C2 (the Steward corrects the entry, which names V).
- Conflicts raised: none (F3 is a documented behaviour that is not implemented, reported as a finding; it is not a conflict between sources).

## Pre-work for the next agent
- Exact next step: Slice A. Branch from `integ/gw1`, merge it in with no rebase, write the red tests of §7 (`test_context_snapshot_v2.py`, the Go enum-equality test, the fixtures), push the red alone, then the green.
- Open questions (owner): Q1 to Q5 above (Architect; Q5 the Steward).
- Files to read first: `contracts/schemas/context-snapshot.v1.json`, `contracts/README.md:586-600`, `trust/reconcile/legacy_names.go`, `explanation/factsource/rowreader/source.go`, `contracts/legacy-versions.json`.
- Do not touch: `integ/gw1`, the five frozen model-pipeline files, recording files (A1386), `packs/fintech_v1.json` and `en-NG.json` (pack data), the oracle and held-out paths, `contracts/schemas/context-snapshot.v1.json` and `enums.v1/v2` (published; never edited).

# Session 2026-12-19 · DEBT-72 · slice A (contract only; rulings A1099, A1487, A1544)

## Session summary
- What changed (PR links): noema#1567 (stacked on #1516, base `integ/gw1`): `contracts/schemas/context-snapshot.v2.json` and its fixtures; `tools/contracts/test_context_snapshot_v2.py`; the neutral package `services/core/platform/classname`; `trust/reconcile/legacy_names.go` now reads it (same answers); regenerated Go and Pydantic types and registries; `contracts/INVENTORY.md`, `contracts/README.md` (migration note), `contracts/legacy-versions.json` (`not_legacy` entry for v1, A1449). This file carries the step 1 audit (noema#1557) merged in, with no rebase.
- Why: A1544 accepted a neutral old-to-new name package that both Trust and the explainer will read, and ordered the contract slice first, red first.
- Risks, and how they are contained: nothing writes v2, so no byte written today changes (INV-21); `ParseClassification` and `StoredName` give the same answers (their tests are unchanged and pass). The package is not yet imported by the explainer, so F3 is still open for slice B.
- Tests added (REQ, INV, US or EC IDs): REQ-CTX-004, REQ-STM-002, INV-14, INV-21: `test_context_snapshot_v2.py` (13 tests: v1 bytes pinned; v2 equals the exact transform of v1; twelve names accepted, four old names refused, major 1/3 and "2" refused; empty-set hash rule; no legacy ref; no industry word; fixtures present); `platform/classname/classname_test.go` (both directions, the unchanged eight, closed set, idempotence).
- Regression cases added: the six valid and twelve invalid fixtures of `context-snapshot.v2` (one per old name among them).
- Debt entries: none new. DEBT-72 stays open (slice B).
- Conflicts raised: none. One correction to my own red test, disclosed: the red asserted that v1 refuses major 2; v1's `SchemaVersion` is any `major.minor` (common.v1), so that was wrong about v1. The test now states the real fact (only v2 pins the major) and asserts v1 still accepts its own version. The assertions on v2 were not weakened.
- Red: `3161f6a7d` (13 contract tests: 12 errors and 1 failure because the schema did not exist; Go `TestCurrentReadsEachRenamedNameUnderBothSpellings` first failure `Current("DEBIT_POSTED_CREDIT_UNCONFIRMED") = "", false; want "ORIGIN_APPLIED_COUNTERPART_UNCONFIRMED", true`).
- Hand mutants, all caught: swap two names in the table (28 failures); `Current` accepts anything (4); `Current` drops the old spelling (22); `Old` returns the new name (8); v2 pattern loosened to any major (2); v2 points at enums.v1 (10).

## Pre-work for the next agent
- Exact next step: slice B after noema#1516 merges and reviewer V is named (A1544): the explainer (`explanation/factsource/rowreader/source.go`, `explanation/explanation.go`) reads both names through `platform/classname` first, red first; then the writer (`evidence/snapshot/seal.go`, `evidence/reconciler/reconciler.go`) switches to v2 and `StoredName` goes; migration 0020's regex needs no change. Pack keys are not renamed (DEBT-77).
- Open questions (owner): Founder value for none. Q5 reviewer V (Steward).
- Files to read first: this file, `contracts/README.md` section "context-snapshot.v2", `services/core/platform/classname/`.
- Do not touch: `integ/gw1`, the five frozen model-pipeline files, recording files (A1386), pack data.

# Session 2026-12-24 15:10 WAT · NEU-10 · slice A merged with main, slice B (HO, A1979)

## Audit against the plan row's done_when
| Item | On `main` | In slice A (noema#1567) | In slice B (noema#1741) |
|---|---|---|---|
| Slice A merged with a Founder's approval | No | Merged with `main` at `ccdaf0189`; every file outside the slice is `main`'s | No schema change |
| No byte written changes in slice A | n/a | Yes: nothing writes version 2 | n/a |
| Replay of a v1 and a v2 snapshot of one evidence set is SAME, one `evidence_set_hash` | No | No | `record/replay/snapshot_versions_test.go`, `TestAMixedHistoryVerifiesAndTheOldSnapshotIsUntouched` |
| The old four names are never written | No | No | `TestTheSealerWritesVersionTwoUnderTheNeutralName`, `TestTheSealerRefusesAnOldNameAndAWordOutsideTheTwelve` |
| A table with both name sets is read by the Trust reader | Old names only | Same | `TestDBTrustReadsATableThatHoldsBothNameSets` |
| ... by the freeze row | Same | Same | `TestASnapshotOfEitherVersionIsReadByTheFreezeRow` |
| ... by the explainer | No | No | `TestDBATableHoldingBothNameSetsIsExplained` |

Overlap: noema#1601 (`record/reconstruct/project.go`) reads `snapshot_id` and `evidence_set_hash` of the sealed payload. Both versions carry both. The trial merge has no conflict.

## The open questions of the audit
- **Q1 was answered by A1544** (`DEC-2026-12-19-rulings-a1543-a1559`, docs): one neutral alias package, read by Trust and the explainer; the packs' keys are not renamed (DEBT-77). Built so.
- Q4: the sealer holds the closed twelve, through the generated `context-snapshot.v2` type.

## Does this change a recorded model request?
No. A recording is found by the SHA-256 of the request's bytes (`providers/llm/replay.py`). The one model request the core causes is `understanding:compile`, which is made before any evidence is read; an explanation is rendered from templates with no model. Slice B changes no file under `services/model`, `packs`, `benchmark` or `deploy`. The repository's own checks at this head: `test_g1_stack_replay_serves_every_request.py` (five G1 cases, 40 of 40 requests served, and the ten GW1 cases), `test_gw1_stack_compile_route_serves_ten_cases.py` and `test_replay_transport.py`: 44 passed. Nothing was re-recorded. The explanation facts are byte for byte the same under both names, and so are the text, `template_id` and `template_version` of `EXPLANATION_RENDERED`.
The GW1 workflow was not dispatched.

## What does change
A new `CONTEXT_SNAPSHOT_SEALED` payload says `2.0`, so its payload hash and the chain hashes after it differ from a run before the switch. No comparison across the switch may claim IDENTICAL. `DECISION_MADE`, `STATE_RECONCILED` and `evidence_set_hash` do not change.

## Red and green
- The green was pushed 25 minutes after the red (A770); see the pull request for what CI had read of the red by then.
- Red `10f7def92` (tests alone, with a stub `ParseSealed` that refuses every document). First local failures: `TestTheSealerWritesVersionTwoUnderTheNeutralName`; `TestTheFactsAreTheSameUnderTheStoredOldAndNeutralName`, "the facts differ"; `TestATemplateIsFoundUnderEitherNameOfARenamedClass`, "no template"; `TestADecisionReplaysTheSame...`, "UNKNOWN"; `TestARenamedClassIsStoredUnderItsNeutralName`, `stored as "SETTLEMENT_PENDING", want "FINALITY_PENDING"`. The Trust and freeze-row tests passed on the red: those readers read both names already.
- Tests changed with the behaviour, none weakened: `seal_test.go` and `input_key_test.go` sealed `CONSISTENT`, a word in no contract, and now seal `SUCCESS_CONFIRMED`; the test of an INSERT refused after the append now uses a reconciliation id the database refuses, because a wrong class is now refused before the append; the tests of `StoredName` went with it; the Reconciler's test now expects the neutral name, for both spellings of the rule set.

## Hand mutants (21, all built and all killed at the final code)
Reader: any major; version not anchored; version 2 not read; each version read as the other; contract check ignored. Sealer: writes 1.0; writes unchecked; another class in the row. Reconciler: a constant class. Templates: only the old name; only the neutral name; the facts' own name not first; a word outside the twelve finds a key with no class; the validator compares the raw name; a part uses the raw name. Facts: the stored name carried; advice by the stored name; advice under both names; advice keyed as written; a word outside the twelve dropped. In the first round one mutant survived (which of two texts wins when a pack holds both names) and two did not build. The rule became "the name the facts carry comes first", with its own test, and the six template mutants were run on the new code.

## Boundary and try-to-break
Empty, truncated, doubled and list documents; a repeated or differently cased key; `10.0`, `20.0`, `2`, `2.0-x`, a trailing newline; a neutral name under version 1; an old name under version 2; a failed append; another tenant's login; one class listed under both names. A word outside the twelve in an old row passes to the explainer as before and is blocked with no template. A replay over an unknown version is UNKNOWN, never SAME.
The neutrality guard (INV-14) refused the first form of the tests, which spelled old names out; they now use the generated `enums.v1` constants. The guard, its baseline and its exemptions are unchanged. The red commit fails that guard too.
A core from before this change blocks the explanation of a new row in the four classes: it must not run beside the new writer.

## Session summary
- What changed (PR links): noema#1567 (main merged in), noema#1741 (slice B, stacked on it).
- Why: DEBT-72, NEU-10, A1979.
- Risks, and how they are contained: above.
- Tests added (REQ, INV, US or EC IDs): REQ-CTX-004, REQ-STM-002, REQ-AUD-001, REQ-EXP-001, REQ-EXP-002, REQ-RES-003; INV-14, INV-16, INV-21.
- Regression cases added: none (no bug fixed).
- Debt entries: DEBT-72 can close when both pull requests merge (the Steward's edit, in `docs`).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: Voice's independent read of slice B (A1585).
- Open questions (owner): none for this task. One observation outside it, not changed here: `cmd/core/compose_governed.go:143` looks the neutral classification up in the fintech effect lattice, whose rows use the old names, so the four renamed classes are never found there. It fails closed (never eligible), and it is so on `main` today.
- Files to read first: `evidence/snapshot/document.go`, `platform/classname`.
- Do not touch: a stored snapshot, a recording, a pack key.
