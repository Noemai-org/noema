# PCK-07 pack handoff route (A531): state

State: PR open; see the session section below.

# Session 2026-11-23 WAT · PCK-07

## Session summary
- What changed (PR links): the PR of branch `feat/PCK-07-handoff-route`. `pack.v1` optional `handoff_routes`; the fintech pack routes `NO_RUNNABLE_CAPABILITY` to `PAYMENTS_OPERATIONS` for every node; packcheck check `routing` covers it; manifest pin re-pinned.
- Why: A531 (interim, relayed, not yet committed): the pack declares the handoff route that `Handoffs.Routed` (noema#896) answers from.
- Risks, and how they are contained: additive and optional; a pack without the member routes nothing and Trust answers UNKNOWN as before. The queue choice is a default (see the PR), not derived from a document.
- Tests added (REQ-TRU-004, REQ-AG-002; INV-16): `HandoffRoutes` in `tools/packcheck/test_packcheck.py`; contract fixtures for the schema.
- Regression cases added: the same tests.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL's adapter answers `Routed(tenant, node, reason)` from `pack.handoff_routes` (a route matches when its `reason_code` equals the reason and its `intent_nodes` is absent or holds the node); the orchestrator raises the alert on the reason.
- Open questions (Founders): the queue for `NO_RUNNABLE_CAPABILITY` (PAYMENTS_OPERATIONS chosen as the smallest safe default).
- Files to read first: `contracts/schemas/pack.v1.json`, `tools/packcheck/checks.py` (`check_handoff_routes`).
- Do not touch: `trust/intake`.

# Session 2026-12-05 · PCK-07 · the neutrality guards (IL)

## Session summary
- What changed (PR links): `tools/ci/neutrality_guard.py` with its config `tools/ci/neutrality_guard.json` and 11 behaviour tests; two steps in `safeguards.yml` (the tests, and the guard itself). Red first: commit `19e355eb` holds the tests and no guard.
- Why: REQ-TST-011, INV-14, A850, A860: report-only from Sat 5 Dec, blocking from Tue 8 Dec.
- What it checks, by behaviour (it keeps no list of domain words; a test fails if its source names one): its vocabulary is every pack id and every namespaced identifier the packs of the scanned tree hold. Findings: a pack-id literal in non-test code (Go, Python); a classification set (three or more different pack identifiers within eight lines); a domain enum (an `enum` of a contract or an `IN (...)` of a migration with two or more pack identifiers); a forbidden import (a Go file outside the composition and the connector layer imports a connector-layer package); an executable file in a pack. Comments, docstrings, tests, `testdata` and generated files are not code.
- The mode is a date in the config, `blocking_from` (2026-12-08): before it the guard exits 0, from it a finding exits 1. Moving that date is a data change. The plan row says the blocking switch is "a dated change on Wed 23 Dec"; the Founder's order of 5 Dec and A860 say Tue 8 Dec; I set 8 Dec as ordered and the Steward reconciles the plan text.
- Today on `main` (report-only): 16 findings, 11 forbidden imports (the evidence and execution packages import `services/core/adapters`), 4 pack-id literals and 1 classification set (`execution/bridge/dispatch.go`).
- Tests added (REQ-TST-011; INV-14): 11 in `tools/ci/test_neutrality_guard.py` (the vocabulary from the packs, a neutral tree, each finding kind, the exemptions, the import rule and its allowed importers, packs as data, no word list in the guard, the mode and the exit codes); 13 hand mutants of the guard, all killed.
- Debt entries: none. Conflicts raised: none.
- Open (AGENT-02): the PERD names "a forbidden import of an L3 package" and no document I can read defines L3. I read it as the connector layer, `services/core/adapters` (INV-14: "domain connectors sit in their own layer and are reached through generic ports"), importable only from the composition (`cmd/`) and itself. EL or the Architect confirms or replaces the layer paths in the config; the 11 findings depend on it.

## Pre-work for the next agent
- Exact next step: EL reads the 16 findings and says which are real (the evidence and execution packages, the dispatch table) and which the config should exempt; the fixes are the N-packages (A850), not this PR.
- Do not touch: `neutrality_guard.json`'s `blocking_from` without the Founder's order.

# Session 2026-12-05 WAT (second) · PCK-07 · IL
- Codex P1 on noema#1185: the first 2026-12-05 commit replaced the 2026-11-23 session note. The earlier sections are restored above, unchanged; session notes are appended, never replaced (AGENTS.md section 9).

# Session 2026-12-05 WAT (third) · PCK-07 · IL (A877, N10, N11)
- Blocking is a switch (`"blocking": false` in `neutrality_guard.json`), not a date; the PR that fixes the last finding turns it on.
- N10: `cmd/grantdrill` takes its identifiers from an embedded neutral SYNTHETIC fixture. N11: five domain examples in comments reworded.
- Left: 12 findings (11 forbidden imports, 1 classification set in `execution/bridge`), other N-fixes.
- The 2026-11-23 session record was already restored.

# Session 2026-12-05 · PCK-07 · IL · fail closed
- The guards fail in either mode when packs/ is missing, empty, unreadable or names no pack_id. The mode is the `blocking` switch (A877); no date.

# Session 2026-12-10 · PCK-07 (A1051)

## Session summary
- What changed (PR links): #1185. The guard is blocking as a ratchet (A1051): a `term` rule in Go (comments too), Python (comments and docstrings), contracts and migrations; `pack_namespace_literal` and `pack_id_compared` behaviour rules; a committed baseline `tools/ci/neutrality_baseline.json` (4,634 hits in 574 files at the merge of main of 10 Dec) that can only shrink: a count above it fails, a count below it fails until the baseline is lowered, and `--base-baseline` fails when the committed file exceeds the merge base's. `services/core/adapters/<target>/` is excluded by its rooted path; generated files are not scanned (their contracts are).
- Why: A1050, A1051, A1075. One assertion changed on purpose: the pinned "report-only" test is now "blocking" (A1051).
- Risks, and how they are contained: any open PR that adds a term fails CI until it removes it or, for a hit it cannot avoid, it lowers nothing: the baseline never grows. The baseline path has its own CODEOWNERS line.
- Tests added (INV-14; REQ-TST-011): planted term in each scanned place fails; connector exclusion is rooted; ratchet new, stale and growth cases.
- Regression cases added: the same tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: each neutrality PR lowers the baseline with `python3 -I tools/ci/neutrality_guard.py --write-baseline` and commits it.
- Do not touch: the baseline's keys by hand.

## 10 Dec 2026, Voice Engineer (V): PCK-07 · E, model service domain-blind (noema#1470)
- What changed: `NormalisedSlots` and `CandidateQuery` are maps keyed by the pack's slot names; the normaliser reads the proposed node's slots from the catalogue; the one-slot-per-type limit in the assembler is gone; voice, study and noise parameters are in `benchmark/voice/`, speech provider data in `deploy/speech/`, no value changed; comments and docstrings reworded.
- Neutrality guard (noema#1185's script and baseline), `services/model`: 53 files / 283 hits before, 44 / 250 after.
- Not done: prompt strings that still say "customer" (changing them changes model behaviour and the recordings); resolution features and `account_last4` from the pack (a contract field); `explanation-facts.v3` (separate PR, A1079); the acct pack run (after noema#1170 merges).
- Next: shrink the baseline once noema#1185 merges.

# Session 2026-12-10 11:00 WAT · PCK-07 (C2 neutrality PR: A2, A8/D1, B, C, D)

## Session summary
- What changed (PR links): the PR of branch `feat/PCK-07-neutrality-c2`, stacked on #1183 (A7). A2: `anchor.LoadConfig(data, packID)` takes the pack id from the caller. A8/D1: `enums.v3` and the four classification names in `trust/reconcile`, with one alias table for the old names. B: `MaskAccountNumbers` becomes `MaskIdentifiers`; the session principal kind is `end_user` with one Record mapping (`record/chain/principal_kind.go`); `evidence/recipientmatch` becomes `evidence/partymatch`; finality and exposure are a magnitude in a unit. C: migration 0063 adds `unit` to the exposure tables. D: `record-event.v5`, `scorecard-view.v2`, and characterization tests that pin the currency gates to `contracts/currencies.json`.
- Why: A1048 to A1077 (DEC-2026-12-09-horizontal-neutrality); register rows A2, A8, B, C, D; no behaviour change.
- Risks, and how they are contained: the write paths still emit the old stored names where a merged contract lists only them (`StoredName`, `StoredKind`), so no hashed byte changes. 0063 drops and recreates five SQL functions with neutral names (an independent role reads it, A685); an upgrade test seeds rows at 0062 and checks every one after 0063.
- Tests added (INV-14, REQ-STM-002, REQ-EXE-009, REQ-AUD-001): see the PR body.
- Regression cases added: the alias, `StoredName`, `StoredKind` and 0063 upgrade tests.
- Debt entries: none. Conflicts raised: five, in the PR body (v5 signing label; the currency source of truth, A905 against A1068; the write path held at old names; the role wire value `customer`; `scoped_to_authenticated_customer`).

## Pre-work for the next agent
- Exact next step: renumber 0063 to the next free number at merge time (file name, migrations README, the test pin); retarget the PR to `main` after #1183 merges.
- Open questions (Architect): the five conflicts; the owners of `context-snapshot.v2`, `recon-rule-set.v2`, `trust-limits.v4`, `reconstruction.v4`, `pack.v3`, `integration-contract.v3`, and of the `actors.json` mock names.
- Files to read first: `trust/reconcile/legacy_names.go`, `record/chain/principal_kind.go`, `migrations/0063_exposure_unit.sql` (header), `contracts/README.md` (the 10 Dec 2026 sections).
- Do not touch: merged migrations, record-event v1 to v4, enums v1 and v2, money v1 and v2, `packs/`.

# Session 2026-12-11 06:10 WAT · PCK-07 (A1163, #1467's remaining slices)

## Session summary
- What changed (PR links): #1467. Neutral words in three comments (baseline 4277). `cmd/core` builds the candidate nodes from the pack. `factsource` reads the v3 candidate through the pack's field table. The candidates read takes "party known" from an optional port.
- Why: A1163 and #1467's three remaining slices.
- Risks: nothing composes the candidates adapter into the running core yet (its intent source, reader, ranker and labeller are not wired), and nothing implements the party-history port.
- Tests added: `cmd/core/compose_candidatenodes*_test.go`, `factsource/candidate_test.go`, `candidates_api/parties_test.go` (A1108, A676, REQ-AMB-001, REQ-AMB-002).

## Pre-work for the next agent
- Exact next step: compose the candidates adapter in `cmd/core`; give A1153's hand mutants for `candidates_api/roles_test.go`.
- Open questions (owner): who implements the party-history port, and how far back it reads (Architect, then the connector's owner).

# Session 2026-12-11 12:50 WAT · PCK-07 (A1184, A1187(3))

## Session summary
- What changed (PR links): #1467. `pack.v3` `resource_kinds.<kind>.time_bounded`; `candidates-request.v3` for a search with no window; the adapter and the read refuse a windowless result that reaches the cap; `acct` has an out-of-scope node.
- Why: A1184, A1187(3).
- Risks, and how they are contained: a search without a window is wider. It needs the pack to say `false`, is held to the session's tenant and principal, and is refused whole at the cap.
- Tests added: `compose_candidatenodes_bound_test.go`, `candidates_unbounded_test.go`, `evidence/candidates_api/unbounded_test.go` (REQ-AMB-002, INV-11, INV-12), `test_a1184_time_bounded.py`, `test_acct_out_of_scope.py`.
- Conflicts raised: `candidates-request.v2` needs at least one filter, so a windowless search could not use it; v3 added (AGENT-15). The two gwsyn pack tests named `fintech/manifest.v1.json`, which this branch replaced with v2; their path is updated, their assertions are not.

## Pre-work for the next agent
- Exact next step: retarget to `main` when #1185 merges.
- Open questions (owner): `candidatefields.Parse` still needs a time field in the pack's table (V's data PR for `acct`).


# Session 2026-12-11 · PCK-07 · IL (A1189, noema#1185)

## Session summary
- What changed (PR links): #1185. (a) `exempt_terms` in `neutrality_guard.json`: file + term + count + reason, test files only, for `neutralpack_test.go`, `test_neutralpack.py` (each plants NGN, fin, ledger, payment once, on purpose) and `writer_versions_test.go` (ledger x 8, real source paths). A new term, or a count above the entry, in those files is still a finding; an entry above what the file holds, a non-test path, an empty reason or a bad count fails the run. (b) `packs/schemas` joins `schema_roots` and is recorded once through `seeded_roots` (36 hits in 17 files); growth under a seeded root is allowed only while the old baseline holds nothing under it. (c) The 3 stale counts are lowered (`limits_test.go` fin, `budget_test.go` fin, `finality_test.go` NGN: 41 hits). `remedy_watch_test.go` (new on main) uses a neutral trigger name.
- Why: A1189. Nothing non-test is exempt and no existing count is raised.
- Risks, and how they are contained: the exemption can only hide the planted or path-bound words of three test files by exact count; the seed is one-time by construction; the baseline's CODEOWNERS line is unchanged.
- Tests added (INV-14; REQ-TST-011): 13 in `test_neutrality_guard.py` (class Exemptions, class SeededRoots), red first as `f81f4406`.
- Regression cases added: the same tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads #1185; then #1467 retargets to `main`.
- Do not touch: the exemptions' counts without lowering them in the same change.

# Session 2026-12-11 · PCK-07 · manifest.v2 and the bound manifest id (A1190, A1201; V)

## Session summary
- What changed (PR links): noema#1507. `packs/schemas/manifest.v2.json` (v1 with `manifest_id` the pattern `^[a-z][a-z0-9_]*\.manifest$`, no final newline, and a title that names no pack); packcheck reads v2, takes each kind's folder from the manifest's own pack folder and checks the id is the pinned pack file's `pack_id` with `.manifest`; `packload.LoadAs` and `ErrManifestID`; the tenant pack-set loader loads `<vertical>@<n>` only through `<vertical>.manifest`.
- Why: A1190 (the schema named `fin`, so packcheck refused the acct and gwsyn manifests) and A1201 (a pattern accepts any id of the shape, so the loader checks the id the binding names, never a fixed one).
- Risks, and how they are contained: the TRU-19 fixtures loaded the fin pack under `acct@1` and `gwsyn@1`; A1201 refuses that, so they now load each ref's own committed pack. The gwsyn pack is named only in `packs/tests/` and `compose_packset_wire_test.go` (A964, A1164), and no core literal names the directory that holds it (REQ-TST-006; it is found by its folder).
- Tests added: `packs/tests/test_manifest_schema_v2.py`, `packs/tests/test_manifest_ids.py`, `platform/packload/packload_manifest_id_test.go`, three new loader tests in `cmd/core` (REQ-TRU-016, INV-14, INV-16).
- Regression cases added: none (not a bug fix). The schema test found that `$` accepts a final newline; v2 carries `"not": {"pattern": "\n"}` as v1's other ids do.
- Debt entries: none.
- Conflicts raised: none.
- Local runs: pack tests 142/142 + 4 new; packcheck 338 OK; packload OK; cmd/core shows the same 18 failures on `main` and on this branch here, all from this container's Postgres lacking `pgsodium` (the Record insert). CI decides those, including the wire test this PR edits. Four hand mutants caught.

## Pre-work for the next agent
- Exact next step: SR's Tier 1 read at the green head; the Founder's approval.
- Open questions (owner): the pack set reads every ref's manifest at one path (`NOEMA_PACK_MANIFEST`), so a deployment must place acct's and gwsyn's manifests at fin's path inside their ref directories (C1, TRU-19).
- Files to read first: `tools/packcheck/checks.py` (`MANIFEST_KIND_LAYOUT`, `_manifest_id_problems`), `platform/packload/packload.go` (`LoadAs`), `cmd/core/compose_packset_load.go`.
- Do not touch: `packs/schemas/manifest.v1.json` (kept unchanged for the record).

# Session 2026-12-11 (second) · PCK-07 · IL (A1204, noema#1185)
- `exempt_files` is gone. A merged migration and a published contract are exempt by file + term + count with `locked` (`merged_migration` under `services/core/migrations/`, `published_contract` under `contracts/schemas/`) and a reason; any other non-test file is refused. `fault-plan.v4.json`: ledger 1, customer 1. `0050_connector_qualification.sql`: ledger 1. Red `d1bc77c09`.
- Main (#1507) added hits the guard had not seen: `packs/schemas/manifest.v2.json` described the old constant by name (one word reworded; V's file, schema unchanged) and `compose_packset_load_test.go` names real manifest ids to prove an error does not leak them (a test-file exemption, fin x 1).

# Session 2026-12-28 · PCK-07 · re-cut audit after the no-case system (HO)

## Session summary
- What changed (PR links): this section only. [noema#1464](https://github.com/Noemai-org/noema/pull/1464) (A1, A3, A4, D7) was closed on the Founder's order of 28 Dec; this is the audit AGENTS section 3a asks for before anything is re-cut. No code.
- Why: the case system left the core ([noema#1942](https://github.com/Noemai-org/noema/pull/1942), A2309), which resolved some of #1464's findings by deletion. What is still open must be re-cut from `main`, not from the old branch.
- Audit against `main` (a27d88f95 and later), by file:

| Finding (neutrality-register) | State on `main` | Evidence |
|---|---|---|
| A1, `bridge.CaseDispatcher` switching on four `fin.cap.*` ids | **Resolved by deletion.** The dispatcher is gone; archetype binding per capability is `cmd/core/compose_archetypes.go` over `capability-descriptor.v3`. | `services/core/execution/bridge/dispatch.go` absent |
| A4, `adapters/case.go` (`Case`, `CaseRecords`, `ComplaintRecord`) in the core port layer | **Resolved by deletion.** | `services/core/adapters/case.go`, `evidence/caseread`, `execution/casesource` absent |
| A3, the banking model (`adapters/fin.go`: ledger, switch, settlement, destination, `Transactions`, raw codes) in the core port layer | **Open.** 426 lines in `services/core/adapters/fin.go`; about 25 non-test and test files import it, including `evidence/candidates_api/reader.go`. `evidence/standinsource` is also still under `evidence/`. | `adapters/fin.go`, `evidence/standinsource/` present |
| D7, `integration-contract.v3` with `capability_classes` (TRANSFERS_VALUE, ORIGINATES_VALUE_TRANSFER, NO_VALUE_TRANSFER) | **Open.** Only v1 and v2 exist; no `capability_classes` and no class table anywhere. | `contracts/schemas/integration-contract.v*.json` |

- Recommended order (each its own small PR from `main`, failing test first, no behaviour change for A3):
  1. D7: `integration-contract.v3` with `capability_classes`, valid and invalid fixtures, INVENTORY and README migration note, regenerated Go and Pydantic types (AGENT-15). It needs a consumer that refuses a capability with no class or one that originates a value transfer (INV-05, BD-08); that consumer has no home on `main` yet, so the first PR decides where the class table lives. I will not build the contract without it (AGENT-03).
  2. A3: move the banking model under `adapters/<target>/` (A1085) behind a generic read port, so `evidence/candidates_api` stops importing it. A real design change in Tier 1 evidence code: it needs EL's read and the Architect's answer on the port's shape.
  3. `evidence/standinsource` under `adapters/<target>/`.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.
- Attack: I checked each "resolved" claim by file presence on `main`, and the "open" ones by grep for the class names and the importers. I did not run the neutrality guard's per-finding counts beyond its blocking run on `main` (3,820 findings, all in the baseline).

## Pre-work for the next agent
- Exact next step: decide where the capability class table lives (D7), then write its failing test.
- Open questions (owner): the shape of the generic read port that replaces `adapters/fin.go` (Architect, EL).
- Files to read first: `docs/poc/execution/neutrality-register.md` rows A1, A3, A4, D7; `services/core/adapters/fin.go`; `cmd/core/compose_archetypes.go`.
- Do not touch: `tools/ci/neutrality_baseline.json` (it only shrinks).

# Session 2026-12-29 · PCK-07 · D7: integration-contract.v3 and its loader (HO)

## Session summary
- What changed ([noema#1979](https://github.com/Noemai-org/noema/pull/1979) is the audit): `contracts/schemas/integration-contract.v3.json` with a required `capability_classes` (A1073, A2384), its fixtures, generated Go and Pydantic types (`make codegen`), the INVENTORY row and README migration note (AGENT-15), v2 marked legacy (A1383), and `services/core/platform/integrationdoc`: `Load` refuses a capability listed twice, a `WRITE` capability with no class, and one of class `ORIGINATES_VALUE_TRANSFER`; `Callable` is false for a capability with no class and for one that originates a value transfer (BD-08, INV-05).
- Built from the closed [noema#1464](https://github.com/Noemai-org/noema/pull/1464)'s schema (`feat/PCK-07-neutrality-a1-a3-a4-d7`), with two changes the case system's removal needs (A2309): no `CASE_MANAGEMENT` credential and no `case.created` event (so `credentials` is one `READ` and at most one `WRITE`, and `signed_events` are two). Shared definitions come from `common.v3` (a v3 schema may not depend on a legacy version, A1383). OD-P-183 item 4 said "the credential kinds are kept": this departs from it; an [OPEN] entry follows in `docs`.
- The class table lives in the contract; no core package holds one (A2384).
- Tests (REQ-CAP-002, REQ-CAP-007; INV-05, BD-08): `integrationdoc_test.go`: no class means not callable; ORIGINATES has no callable path, TRANSFERS_VALUE stays callable; a `WRITE` capability with no class is refused at load; a `WRITE` credential naming an ORIGINATES capability is refused; a duplicate is refused; major 2, no table and an empty table are refused; every valid fixture loads. Written before the package existed (build failure first, then green). The test names no pack id (INV-14): it reads ids from the fixture.
- Hand mutants, each caught: `Callable` ignoring the class; the no-class write check off; the duplicate check off; the ORIGINATES write check off; the empty-table check off.
- Checked: `tools/contracts/validate.py`, `tools/contracts` and `tools/codegen` tests, `codegen --check`, `shape_refusals --check`, neutrality guard (no new finding), `go vet`.
- Not done, said plainly: no consumer in `cmd/core` reads an integration contract yet, so `Callable` is not wired into the archetype table. The wiring is the next PR that gives core an integration contract to read; B2 (the generic ports) does not depend on it.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: B2 of PCK-07 (the generic ports in package `ports`), stacked on this PR.
- Do not touch: `integration-contract.v1.json` and `.v2.json` (bytes are pinned).

# Session 2026-12-29 · PCK-07 · B2: the generic ports, and the banking read model out of the port layer (HO)

## Session summary
- What changed: new package `services/core/ports` (A1052): `SourceReader` (alias of `platform/sourceread.Reader`, A1083), `ActionConnector` (one apply of action-connector.v1) and `TargetRecordReader` (`ReadState`, `FindEffect`); `execution/bridge.Applier` is now an alias of `ports.ActionConnector`. Then, one mechanical commit, the package `adapters` (`fin.go`, `readerror.go`, `sourceread_bridge.go`, `tushe_log.go` and their tests) moved with `git mv` to `adapters/finread`: package name `finread`, 29 importers say `finread.X` where they said `adapters.X`, no line of logic edited. `adapters/` keeps `doc.go`, the README and `no_case_system_test.go`.
- Why: A1052 takes the payments types out of the core's port layer. A file directly in `adapters/` is scanned by the neutrality guard and counted; a file in `adapters/<target>/` is a connector's and is not. The baseline shrank by 25 lines (only lowered, `--write-baseline`).
- Tests (REQ-CAP-002, REQ-CAP-007, REQ-NFR-006; INV-14): `ports/ports_test.go` first, seen not to build before `ports.go` existed; it pins that `connectorsdk.Connector` satisfies both ports, that the bridge's port and the ports' are one type, and that one call of each port reaches one operation. The moved tests ran unchanged.
- Checked at this head, locally: `go vet ./...` clean; `go test` over `adapters/...`, `evidence/...`, `execution/...`, `platform/...`, `ports/...` all ok; `gofmt` clean; neutrality guard and `guards.sh` OK. Full CI not read.
- Hand mutants: the ports are interface shapes, so a mutant (drop `FindEffect` or change `Apply`'s type) fails to compile in `ports_test.go` and in `connectorsdk`; no runtime mutant applies. The move is checked by the compiler and by the moved tests.
- Not done, said plainly: the core's evidence layer (`evidence/portread`, `evidence/layer`, `evidence/candidates_api`) still imports `adapters/finread`: B3 moves it onto the sources the pack declares. `finread` is a name I chose for the target directory (A1052 says `adapters/<target>/`, not which); a rename is mechanical. The `FIN:` raw-code prefix is unchanged (OD-P-183 item 6). The case-handling half of A1052 (`adapters/case.go`) is already gone on main (A2309).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: B3, stacked on this PR: the evidence layer off the old model (`Ledger`, `Switch`, `Destination`) and onto the sources the pack declares through `platform/sourceread`.
- Files to read first: `adapters/finread/sourceread_bridge.go`, `evidence/portread/reader.go`, `evidence/layer/classify.go`.
- Do not touch: `benchmark/oracle_client`, `bench-smoke-pr.yml`, `smoke.py`.

# Session 2026-12-29 · PCK-07 · B3: the candidates reader off the old model, onto the role-keyed search port (HO)

## Session summary
- What changed: `evidence/candidates_api.Reader` asks `sourceread.Searcher` (the role-keyed search of A1108) and no longer imports `adapters/finread`: bounds by role (`OCCURRED_AT` window, `QUANTITY_MINOR` range), records read as values by role. `Config.Source` is a `sourceread.Searcher`; `Config.SourceID` is new and required. `adapters/synthetic_tushe/candidate_source.go` is the stand-in's connector for the port (`CandidateSource`): a role becomes a field of the stand-in's query, a row becomes values by role, a row the stand-in's own port refuses is a MALFORMED answer. `evidence/standinsource.Source.CandidateSearch()` hands it to the composition, so `cmd/core` imports no connector (the `import-adapters` lint). `sourceread.SourceRole.Known` now includes `PARTY_CONTAINER_SUFFIX` (it was missing from the closed list the pack names).
- Behaviour that changed on purpose: an answer is held to `sourceread.CheckSearch` (a provenance that does not validate, a record of another kind, a record twice, a value of an unknown role are refused as malformed); a source error whose failure is MALFORMED is `ErrMalformed`, any other is `ErrRead`; a candidate's quantity must be above zero (it was held by the stand-in's own port). Unchanged: `ErrTooMany`, `ErrIncomplete` and the A1184 open-search rule are decided before the port's check, with the same inputs.
- Decision recorded: the candidate search's source id is the deployment's primary evidence source when one is set, else the resource kind (an opaque label): OD-P-352 in [docs#469](https://github.com/Noemai-org/docs/pull/469).
- Tests (REQ-CTX-006, REQ-CTX-007, REQ-ENV-001; INV-12, INV-14, INV-19): `adapters/synthetic_tushe/candidate_source_test.go` (written first: it did not build before `CandidateSource` existed), `platform/sourceread/roles_test.go` (failed before the one-word fix), `evidence/candidates_api/search_port_test.go` (a role-keyed fake: what is asked, as whom, twelve refusals). The existing reader tests now read through the connector and passed unchanged in their assertions.
- Hand mutants, each caught: the port's check off; the malformed-error mapping off; the quantity above-zero check off; the limit asked off by one; the completeness check off; in the connector: bound ends swapped, an unsupported role accepted, the row validation off, the limit off by one.
- Checked locally at this head: `go vet ./...`, `gofmt`, the neutrality guard (baseline lowered by 3), `guards.sh`, `go test` over `evidence/...`, `adapters/...`, `platform/...`, and `cmd/core` (one run had `TestEVD07US01...` fail on a stand-in port clash while two runs overlapped; it passes alone). Full CI not read.
- Not done, said plainly: `evidence/portread` and `evidence/layer` read through `sourceread.Reader` already; their tests still build rows with the `finread` types through the bridge, which is a connector's fixture in a test, not a dependency of their code. The old `finread.Transactions` port stays as the stand-in's own interface. No limit, threshold or TTL was touched.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for PCK-07 B1 to B3 beyond review. Wiring `integrationdoc.Callable` into the composition waits for a consumer of an integration contract.
- Files to read first: `evidence/candidates_api/reader.go`, `adapters/synthetic_tushe/candidate_source.go`.
- Do not touch: `benchmark/oracle_client`, `bench-smoke-pr.yml`, `smoke.py`.

# Session 2026-12-29 · PCK-07 · the integration contract's classes gate the write route (HO)

## Session summary
- What changed: `cmd/core/compose_integration_gate.go` reads the integration contract named by the optional `NOEMA_INTEGRATION_CONTRACT_FILE` through `platform/integrationdoc`. With it set: the file must load or the process does not start (the refusal names the setting, never the path); a governed capability the contract does not make callable stops the start; a dispatch of a capability that is not callable (no class, or ORIGINATES_VALUE_TRANSFER) returns a defect `CAPABILITY_NOT_CALLABLE` and nothing is sent. Unset: unchanged. Wired in `completeGovernedSeamsFor`, in front of the pack's governed route. Decision: OD-P-353 in [docs#469](https://github.com/Noemai-org/docs/pull/469).
- Tests (REQ-CAP-002, REQ-CAP-007; INV-05, INV-14): `compose_integration_gate_test.go`, written first (did not build); ids read from the contract fixtures, none from a pack. Four hand mutants caught: gate off, start check off, never forwards, code changed. `go test ./cmd/core` ok in full.
- Not done: the setting is not yet set in any deploy file (`deploy/` is Tier 1 and not on this card); an end-to-end start test through `completeGovernedSeamsFor` is not added (the unit seams are tested).
- `evidence/portread` and `evidence/layer` tests: left as they are. They exercise the stand-in's connector through the bridge into evidence; a role-keyed rewrite is a design change to those tests, not a mechanical one, and would lose the connector-path coverage. No production code there imports `finread`.
- #1622's migrations 0080/0081: already on main as 0200/0201 (renumbered by the release, A2151); the SQL is identical apart from comments. Nothing to build.

## Pre-work for the next agent
- Exact next step: review. Set the setting in the deploy files in a Tier 1 PR once the Architect accepts OD-P-353.
- Do not touch: `benchmark/oracle_client`, `bench-smoke-pr.yml`, `smoke.py`.

# Session 2026-12-30 · PCK-07 · core-frozen-diff exemptions for the two stacked pull requests

- Read the job log of [noema#2013](https://github.com/Noemai-org/noema/pull/2013): `core-frozen-diff` fails the scope rule (A1053) on 24 files, all under `services/core/adapters` (counted as a connector, A1169), `services/core/ports`, `evidence/` or `execution/bridge`. [noema#2022](https://github.com/Noemai-org/noema/pull/2022) fails the same rule on its 15 files. [noema#2028](https://github.com/Noemai-org/noema/pull/2028) fails only `pr-base-guard`.
- Choice: (2), a coupled change. The ports package is new core code and the finread move is connector code that implements it; neither compiles without the other, and splitting them would add another stacked branch. The same shape is in the exemption file for 1292, 1464, 1467, 1511, 1942 and 1945.
- The check reads the exemptions from the BASE branch (`load_exemptions(root, base)`), never the change's own head. So the two entries live here, in the base of the chain, and the stacked branches take them by merging this branch in (no rebase). After this pull request merges and each stacked one retargets to `main`, `main` carries them. The pinned list in `test_core_frozen_diff.py` gets the two new entries.
- The ruling cited is A2384 (the PCK-07 order); SR to confirm or replace it.
