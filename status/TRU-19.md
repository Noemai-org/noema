# TRU-19 · N16 pack set per tenant

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · TRU-19

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/migrations/0054_tenant_pack_set.sql` (Tier 1 migration, number taken here), `services/core/cmd/core` composition, `services/core/orchestrator/portadapters/trustpack`, `services/core/cmd/tenantinit` (the provisioning command is the only writer).
- Tests first (seen failing before the code): DB tests against the real database (CI-only): a `fin` and an `acct` pack load in one tenant; an unverified pack in the set fails the load; the binding is written by the provisioning command only; another tenant is untouched (RLS); the cross-pack case: a recent contact change recorded by `acct` is readable by the `fin` profile.
- Faults: an unverified manifest in the set; a pack whose `pack_ref` collides.
- Record events asserted: `PACK_LOADED` per pack (check it exists in record-event v3; if not, an additive version is a CON-10 matter).
- Requirement IDs: REQ-TRU-016; SoT: INV-14, INV-12, AGENT-16.

## Blocker and input
- `pack.v2` and `record-event.v4` (CON-10 part 2, due Sun 13 Dec) for the exact set shape; until then the card builds against the plan row and REQ-TRU-016.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-TRU-016; the plan row of TRU-19 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).

---

# Session 2026-12-05 09:45 WAT · TRU-19

## Session summary
- What changed (PR noema#1188): `trust/packset` (`Resolve`, `Set`), migration `0054_tenant_pack_set.sql` (`tenant_pack_set`, `bind_tenant_pack`), README paragraphs, tests. Red `51aa4229` is the two test files alone and failed (no non-test Go file; relation and function missing); the green adds the package and the migration and two assertions the mutants asked for (the returned signals are copies; `bound_by` is the calling login).
- Why: REQ-TRU-016; two packs must run in one tenant, each verified, keyed by pack_ref, with no cross-pack leakage.
- Risks, and how they are contained: additive migration, no role created, no existing table touched; the number 0054 is a claim (A34). Packs that are not bound are never loaded; an unverified pack fails the whole load; no default set. The database holds shape and hash only; verification stays in the loader.
- Tests added (REQ-TRU-016, REQ-SEC-004, REQ-AUD-001, INV-14, INV-16): 8 packset tests and 4 database tests; 15 of 15 hand mutants of `packset.go` killed (the first run left two: a redundant duplicate-ref check, removed, and an uncovered copy of the signals, now tested); 12 of 15 hand mutants of the SQL killed (the first run left `bound_by`, now asserted), the three survivors are redundant layers (the primary key beside the vertical key; the INSERT grant beside the missing INSERT policy; the `bound_by <> ''` check beside the function that always writes `session_user`).
- Regression cases added: the unverified, ambiguous, malformed and leakage tables.
- Debt entries: none. Conflicts raised: none (the noema copy of AGENTS.md carries stale dates, see noema#1179; the docs original wins).

## Pre-work for the next agent
- Exact next step (EL, composition): read the bindings as the tenant's Trust login, load each pack with `platform/packload`, build `packset.Verified`, call `Resolve`, append `PACK_LOADED` for each of `Loaded()`, and add the cross-pack evidence case with a second pack.
- Open questions (Founders): the shared risk-signal vocabulary; how a binding is retired (insert-only today).
- Files to read first: `trust/packset/README.md`, `migrations/0054_tenant_pack_set.sql`, `cmd/core/compose.go` (one verified pack today).
- Do not touch: `platform/packload` (the loader is unchanged).

# Session 2026-12-05 13:20 WAT · TRU-19 (CI fix)

## Session summary
- What changed (PR noema#1188): the green head `49ee38e5` failed `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`: 0054's insert policy `tenant_pack_set_provision` (`WITH CHECK (true)`) is not bound to a login's tenant. Reproduced locally first, then removed the policy (a provisioning write names any tenant and cannot be bound; the migrating role is a superuser, as the migrations README states, and is not subject to row security; a migrating role that is not one is refused, which fails closed). The guard test is untouched.
- Why: the failing guard is the red; my earlier local run named only my own tests and missed it.
- Tests added: none (the existing guard is the regression case). Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Lesson proposed for AGENTS section 15: before pushing a migration, run `go test -run TestEveryTenantTable ./platform/db` as well as the new tests.


# Session 2026-12-06 06:40 WAT · TRU-19 (A920: the non-superuser migrator)

## Session summary
- What changed (PR noema#1188): SR's P1 and C2's independent migration read (A906): `bind_tenant_pack` failed with 42501 when the migrating role is not a superuser (`init.sh` creates `noema_migration_login` NOSUPERUSER), because the forced policy admitted no insert. Red `1fae76d7`: `platform/db/migrator_nonsuper_test.go` migrates a database as such a login (a member of `noema_migrator`, no superuser, no CREATEROLE, no BYPASSRLS) and calls `bind_tenant_pack`; the first assertion is the 42501. Every migration up to 0054 already applied as that login (the first test passes and stays as a guard). Green: `tenant_pack_set` becomes a registry table like `tenant_login` (no row security, no privilege for any power role; `registryTables` and `powerReadOnlyTables` name it) and Trust reads its own tenant's rows through `tenant_pack_set_of_login()` (SECURITY DEFINER, no tenant argument, filtered on the tenant of `session_user`, EXECUTE for `trust_rw`).
- Why: A920 (6 Dec 2026): a statement that needs superuser rights is not allowed; every migration runs as the non-superuser migrator.
- Risks, and how they are contained: the table loses forced row security. The guard that every tenant table forces it exempts only `registryTables`, and the entry says why; the existing loop over `powerReadOnlyTables` refuses any privilege for any power role on the table; the reader takes no tenant argument. 0054 is not merged, so it is edited in place (not after merge). The assertion `relrowsecurity and relforcerowsecurity` in `TestBindingsAreInsertOnlyAndTenantScoped` is replaced by the no-privilege assertion for six roles, because the property it pinned (forced row security) no longer exists by design; this is stated in the PR.
- Tests added (REQ-TRU-016, REQ-SEC-004, REQ-AUD-001): `TestEveryMigrationAppliesAsTheNonSuperuserMigrationLogin`, `TestBindTenantPackWorksForTheNonSuperuserMigrationLogin` (binds as the login and reads as Trust through the reader).
- Regression cases added: the two above. Debt entries: `nonSuperMigrated` is also needed by #1184 (0052); it is duplicated there under another name until this PR merges, then deduplicated. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the composition reads bindings with `SELECT ... FROM tenant_pack_set_of_login()` as Trust's login; it never selects from the table.
- Files to read first: `migrations/0054_tenant_pack_set.sql`, `platform/db/migrator_nonsuper_test.go`.
- Do not touch: the guard `TestEveryTenantTable...` beyond the `registryTables` entry.

# Session 2026-12-07 18:35 WAT · TRU-19 (A1011: negative grant tests)

## Session summary
- What changed (PR noema#1188): one test-only push, `TestNoRoleButTheOwnerBindsAPackAndOnlyTrustReadsTheSet` in `platform/db/tenant_pack_set_test.go`. For `bind_tenant_pack` (owner only) and `tenant_pack_set_of_login` (`trust_rw` only) it asks `has_function_privilege` for `trust_rw`, `execution_rw`, `outcome_rw`, `evidence_rw`, `orchestrator_rw`, `record_append`, `record_read`, `record_verify`, `record_emitter`, `evidence_verify` and PUBLIC; it asks `has_table_privilege` for the same list on the table.
- Why: A1011 and C2's findings 2 and 7: only two roles were tried, so a GRANT to `outcome_rw`, `orchestrator_rw` or `evidence_rw` would have passed every test.
- Risks, and how they are contained: test only, no migration touched. The test passes on the unchanged 0054 (nothing to fix), so no red was possible; instead five hand mutants (a GRANT of `bind_tenant_pack` to `outcome_rw`, of the reader to `record_verify` and to PUBLIC, of SELECT on the table to `evidence_verify` and to PUBLIC) each fail it, and the migration was restored after each.
- Tests added (REQ-TRU-016, REQ-SEC-004): the one above.
- Regression cases added: the same.
- Debt entries: the binding-change debt entry is filed in the `docs` register in its own pull request (A1011: "a changed binding is a new row with a later epoch, never an update; it comes after G1"). The migration is unchanged and A1011 adds none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: #1188 merges after #1184, keeping both registry entries (`migrations/README.md`, `tenant_isolation_test.go`); the branch is far behind `main` and merges cleanly against it.
- Open questions (owner): none.
- Files to read first: `services/core/platform/db/tenant_pack_set_test.go`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-08 13:40 WAT · TRU-19 (noema#1165: SR's P1, C1 as co-author under A1021)

## Session summary
- What changed (PR links): noema#1165. The bindings reader reads `tenant_pack_set_of_login()` (migration 0054 as merged: A920 removed the direct SELECT), and takes no tenant from the caller: the argument is ignored and the tenant is the login's. The branch already carries the current 0054 through `main` (the Steward's merge `c4c130de`), and this PR adds no migration.
- Why: SR's P1 at `e725d9aa`: against the merged 0054 the reader's direct query is refused by the database. The tests had never applied the migrations (`relation "tenant" does not exist` on a clean run), so they could not have shown it; they now do (`migratedDatabase`).
- Risks, and how they are contained: a caller that names another tenant now gets its own login's set, not an empty one. The caller (`composePackSet`) passes the session's tenant, so the two agree in production; the test pins that another tenant's set is never returned.
- Tests added (REQ-TRU-016, INV-12): the three DB tests now run on the migrated schema; red `cdbd0b08` (all three read-through-the-table cases fail with the fixed read-failure text) and `eb332457` (one assertion edited: a login asked for another tenant's set gets its own two bindings, not none).
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the per-ref manifest loader and the PACK_LOADED appender (EL); SR re-reads at the new head.
- Open questions (owner): none.
- Files to read first: `services/core/cmd/core/compose_packset_pg.go`, `services/core/migrations/0054_tenant_pack_set.sql`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-10 18:05 WAT · TRU-19 (noema#1165: the per-ref manifest loader, C1 as co-author under A1021, ruling A1122 item 2)

## Session summary
- What changed (PR links): noema#1165. `platform/packload.Pack` carries `ManifestSHA256` (`sha256:` and 64 hex digits of the manifest bytes it read and verified). New `cmd/core/compose_packset_load.go`: `dirPackLoader` (the `packSetLoader` of EL's seam) loads `<NOEMA_PACK_SET_ROOT>/<pack_ref>` through the manifest and returns `packset.Verified`; a ref that is not a plain `<vertical>@<version>` is refused before any path is formed. A duplicate PR (noema#1485, cut from `main` with a same-named composition) was dropped in favour of this branch.
- Why: A1122 item 2 (one live core serves `fin` and `acct` for one tenant); EL's composition and bindings reader were already here, and its "next" was this loader.
- Risks, and how they are contained: one new setting, `NOEMA_PACK_SET_ROOT`, no default (a gap that names what is missing, never a value; [OPEN] text sent to the Steward). The loader returns a pack or none; no error carries the root or a path. `go list -deps ./cmd/core` lists `platform/packload` and `trust/packset` (A882).
- Tests added (REQ-TRU-016, REQ-TRU-013, REQ-OPS-003, INV-16, AGENT-13, AGENT-16): `TestAPackIsLoadedByItsRefAndCarriesTheHashOfItsManifest`, `TestTwoPacksLoadedFromTheirRefsResolveIntoOneSet`, `TestABindingWhoseHashIsNotTheLoadedManifestsGivesNoSet`, `TestAPackThatDoesNotVerifyIsRefusedAndTheErrorNamesNoPath`, `TestARefThatIsNotAPlainRefIsNeverUsedAsAPath`, `TestThePackSetSettingsAreAGapWhenMissingAndNameWhatIsMissing`, `TestAVerifiedPackCarriesTheSHA256OfTheManifestItWasLoadedFrom`.
- Regression cases added: the same. Red `90e94b781`.
- Debt entries: none. Conflicts raised: none (the overlap with noema#1485 is closed by dropping that PR).

## Pre-work for the next agent
- Exact next step: the `PACK_LOADED` appender (`packSetRecorder`; payload and emitter are an [OPEN] item) and wiring `composePackSet` into `cmd/core` once the root is set.
- Open questions (owner): `Verified.RiskSignals` has no pack member to read yet (pack.v3, Architect).
- Files to read first: `services/core/cmd/core/compose_packset.go`, `compose_packset_load.go`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-10 20:40 WAT · TRU-19 (noema#1165: A1141, the appender and the wiring, C1 as co-author under A1021)

## Session summary
- What changed (PR links): noema#1165. New `cmd/core/compose_packset_wire.go`: `buildPackSets` (bindings as each tenant's own Trust login, `dirPackLoader`, `composePackSet`, `packLoadedRecorder` appending `PACK_LOADED` as `core-trust` in the tenant's transaction), `wirePackSets` called from `wireTrustInputs` (`trustWired.PackSets`), only with `NOEMA_PACK_SET_ROOT`. A tenant with no binding has no set. No migration.
- Why: A1141 (finish TRU-19: the appender, `composePackSet` wired into `cmd/core`, a test where one core serves `fin`, `acct` and `gwsyn` for one tenant).
- Risks, and how they are contained: PACK_LOADED has no payload contract (PERD names version and checksum only); the payload is `pack_ref` and `manifest_sha256`, the precedent of POLICY_PUBLISHED, and an [OPEN] entry says so. If the append fails no set is built (EC-E16). A failing tenant stops the whole build, so no partial sets are used. The real `acct` and `gwsyn` packs carry no manifest of their own yet, so the test serves three refs from SYNTHETIC copies of the fintech pack.
- Tests added (REQ-TRU-016, REQ-AUD-001, REQ-SEC-004; INV-12, INV-14, INV-16; EC-E16; AGENT-16): `TestOneCoreServesFinAcctAndGwsynForOneTenantAndRecordsPackLoadedForEach`, `TestNoSetIsBuiltWhenPackLoadedCannotBeAppendedOrAPackDoesNotVerify`, `TestWithNoPackSetRootThereAreNoSetsAndAMissingSettingStopsTheComposition`, `TestTheTrustWiringBuildsPackSetsOnlyWithTheRootAndStopsWithoutSigningSettings`. Reds `38688e77c`, `ac7ec6773`.
- Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: route a capability to the pack that owns it, so the trust, evidence and write-path consumers read `PackSets[tenant]` instead of the one pack; bind the bench tenant's packs at provisioning (`bind_tenant_pack`, owner only).
- Open questions (owner): the `PACK_LOADED` payload members (Architect); manifests for the real `acct` (EL) and `gwsyn` (BO) packs.
- Files to read first: `services/core/cmd/core/compose_packset_wire.go`, `compose_packset.go`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-11 04:40 WAT · TRU-19 (noema#1496: A1161, route a capability to the pack that declares it; C1)

## Session summary
- What changed (PR links): noema#1496. New `cmd/core/compose_packroute.go`: `packRouter` is built from the tenants' pack sets and reads only the verified bytes the sets hold; `PackOfCapability` and `PackOfNode` answer, for a tenant, the pack that declares a capability or an intent node (`routedPack`: ref, the pack file's bytes, and a `trustpack.Pack` for a pack.v1 pack). New `compose_packroute_reads.go`: `StepParamsOf` (write path), `EvidenceScopeOf` (evidence), `RateOf` (Trust) and `routedSlotSteps` (the slot family of a governed step, by the snapshot's tenant).
- Why: A1161 (route each capability to the pack that declares it, in Trust, evidence and the write path; test: one tenant, a capability from fin and one from acct, each read against its own pack).
- Risks, and how they are contained: nothing is wired into `wireTrustInputs` yet, so no running path changes; the router refuses (no router) when two packs of one tenant declare one capability or node, when a pack cannot be read, and answers `errPackRouteUnknown` for a tenant or capability outside the set. `trustpack` decodes pack.v1 only and acct is pack.v2 (`governed_write`), so a Trust read of an acct capability is `errPackRouteNoTrustPack`, never another pack's answer.
- Tests added (REQ-TRU-016, REQ-TRU-012, REQ-SEC-004, REQ-CAP-006, REQ-EXE-009; INV-12, INV-14, INV-16, INV-37): `TestACapabilityIsRoutedToThePackThatDeclaresItInOneTenant`, `TestAnIntentNodeIsRoutedToThePackThatDeclaresIt`, `TestATenantIsNeverRoutedToAPackItIsNotBoundTo`, `TestACapabilityTwoPacksOfOneTenantDeclareRefusesTheRouter`, `TestAPackOfTheSetThatDoesNotLoadRefusesTheRouter`, `TestTheSlotOfAGovernedStepIsReadFromThePackThatDeclaresItsCapability`, `TestTheStepParamsOfACapabilityAreReadFromThePackThatDeclaresIt`, `TestTheEvidenceScopeOfACapabilityIsReadFromThePackThatDeclaresIt`, `TestTheRateOfACapabilityIsReadFromThePackThatDeclaresItAndTrustRefusesAPackItCannotDecode`.
- Regression cases added: the same. Reds `9da723421` and `7a0cbcefc` (both cancelled by the next push before CI could finish; failure is a compile failure, reproduced locally).
- Debt entries: none. Conflicts raised: none (the pack.v1-only decoder of `trustpack` is reported, not worked around).

## Pre-work for the next agent
- Exact next step: (1) `trustpack` and `execution/registry` decode pack.v2 (`CapabilityDescriptorV3`), so an acct capability has a `trustpack.Pack`; (2) wire the router into `wireTrustInputs`: `routedSlotSteps` in `compose_recorder_facts.go`, a routed `Writes`, `Scope`, `Authority` and `Capabilities` (their ports take a tenant or an admitted intent, except `Capabilities.Check` and `Authority.RoleAllowed`, which take none: a port change needs a ruling); (3) the bench binding of `tenant_pack_set` (layout of `NOEMA_PACK_SET_ROOT` and a per-ref manifest path need a ruling first).
- Open questions (owner): the layout of the bench pack-set root and the per-ref manifest path (Architect); manifests of the real acct (IL, A1165) and gwsyn (BO, noema#1353).
- Files to read first: `services/core/cmd/core/compose_packroute.go`, `compose_packroute_reads.go`, `compose_packset_wire.go`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-11 13:00 WAT · TRU-19 (noema#1501: A1174, A1180, A1187(2); C1)

## Session summary
- What changed (PR links): noema#1501. (1) `Capabilities.Check` and `Authority.RoleAllowed` take the session's tenant (T6 and T14 pass it). (2) `cmd/core/compose_packroute_ports.go`: `routedTrust` answers Capabilities, Scope, Authority and Writes from the pack of the session's tenant that declares the capability or node; a tenant with no set is refused (`errPackRouteUnknown`), a pack.v2 pack is refused (`errPackRouteNoTrustPack`); `buildRoutedTrust` is wired in `wireTrustInputs` (`trustWired.Routed`), needs the escalation graph, the deadline, the Trust logins and the loaded pack, and stops on an ambiguous set. (3) The sealed facts' step source reads the slot from the snapshot tenant's pack (`stepSourceOf`). (4) `NOEMA_PACK_SET_MANIFESTS` in `dirPackLoader`: ref to manifest path inside `<root>/<ref>`; the hash must be the binding's; a path outside the mount is refused. (5) A test of the real fin, acct and gwsyn manifests in one tenant's set.
- Why: A1174 item 1, A1180, A1187(2), A1161.
- Risks, and how they are contained: the ports are routed only when `NOEMA_PACK_SET_ROOT` gives sets; without it the single pack answers as before. With sets the single pack never answers for a tenant. acct (pack.v2) is refused at the Trust adapters because `trustpack` decodes pack.v1 only.
- Tests added (REQ-TRU-016, REQ-TRU-002, REQ-TRU-003, REQ-TRU-004, REQ-SEC-004; INV-12, INV-14, INV-16): `tenant_ports_test.go`, `compose_packroute_ports_test.go`, `compose_packroute_wire_test.go`, `compose_packroute_steps_test.go`, `compose_packset_manifests_test.go`, `compose_packset_real_test.go`.
- Regression cases added: the same. Reds `939389497`, `e405df8df`, `4bac31ac0`, `530c81289`, `1a0786926` (each a compile failure, pushed alone). The real-manifest commit has no red (it pins built behaviour).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: (1) `trustpack` and `execution/registry` decode pack.v2 so acct's Trust ports answer (not assigned); (2) the planner (`NodePlans`, `Registry`), `OwnershipKinds`, the evidence scope, the step params and the Understanding half still read the one pack: route them with `packRouter.StepParamsOf`, `EvidenceScopeOf`, `RateOf`; (3) the bench bind and its `deploy/` mounts wait on the ruling of the tenant-locale [OPEN] (docs#314).
- Open questions (owner): where the tenant's locale comes from (Architect); who makes trustpack decode pack.v2 (Architect).
- Files to read first: `services/core/cmd/core/compose_packroute_ports.go`, `compose_packroute.go`, `compose_packset_load.go`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-11 16:00 WAT · TRU-19 (noema#1501: SR's finding at 37949340; the tenant's locale; the bench bind; C1)

## Session summary
- What changed (PR links): noema#1501. (1) SR's finding: `buildRoutedTrust` returns nil only for a nil map, so the root given with no tenant bound routes and refuses every tenant (red `239c12e1a`, green `e7d49032d`; `cc1cc2c1d` keeps a benchmark term out of core). (2) The tenant's locale: `trust/packset` (`Binding.Locale`, `Verified.Locales`, `Set.Locale`, `ErrLocale`; red `90543da6a`, green `bb675c7d7`); migration 0065 (`bind_tenant_pack` with a locale, the read returns it) and the loader's declared locales (red `6420912e2`, green `89ea9f7a6`). (3) The bench bind: `provision-tenants.sh` binds `NOEMA_TENANT_PACKS` with the manifest hash and `NOEMA_TENANT_LOCALES`; `bench-stack.yml` mounts each pack read-only at `/run/pack-set/<ref>` and passes `NOEMA_PACK_SET_ROOT` and `NOEMA_PACK_SET_MANIFESTS` (red `8edb1520c`, green `504d6f56c`).
- Why: A1174, A1180, A1187(2); SR's finding on #1501.
- Risks, and how they are contained: a tenant's locale is checked only when bound; a pack that declares no locales (gwsyn) carries no constraint (a reading, [OPEN] on docs#314), and a binding made with the three-argument form carries none. The core refuses a tenant whose rows carry a locale on some and not on others, and two locales. The pack sets stay off while `NOEMA_PACK_SET_ROOT` is empty (the bench default). The migration is forward-only; `tenant_pack_set_of_login()` is dropped and made again with the same grant. The number 0065 is a claim (A34).
- Tests added (REQ-TRU-016, REQ-CTX; INV-14, INV-16): `trust/packset/packset_locale_test.go`, `TestTheLoaderReadsTheLocalesEachRealPackDeclares`, `TestABindingCarriesTheTenantsLocaleAndTheReadReturnsIt`, `TestBindTenantPackRefusesASecondLocaleAndAMalformedOne`, and in `deploy/compose/postgres` the pack-set cases of `test_provision_env.sh` and `test_init.sh`.
- Regression cases added: the same. Reds were not observed in CI (cancelled by the next push): A770 comment on the PR names each.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's fresh read at the head; the independent role read of migration 0065 (EL or C2); `trustpack` decoding pack.v2 (not assigned); the planner, evidence scope and step params still on the one pack.
- Open questions (owner): the gwsyn-declares-no-locales reading and the three-argument form carrying no locale (Architect, docs#314).
- Files to read first: `services/core/trust/packset/packset.go`, `migrations/0065_tenant_pack_set_locale.sql`, `deploy/compose/postgres/provision-tenants.sh`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-11 19:00 WAT · TRU-19 (noema#1501: A1195, the tenant with no bound locale; C1)

## Session summary
- What changed (PR links): noema#1501. `cmd/core/compose_tenant_locales.go`: `tenantLocales` (a `rowreader.Locales`) gives an explanation the tenant's bound locale and returns `errNoTenantLocale` for a tenant with no set or no bound locale; it is on `trustWired.Locales`. `make bench-up` passes `NOEMA_TENANT_LOCALES` for each bench tenant (`BENCH_TENANT_LOCALES`, SYNTHETIC `en-NG`). Red `f80f1f1fd`, green `68b887a99`.
- Why: A1195 accepted the two readings of A1174 on the condition that a tenant with no bound locale gets no explanation.
- Risks, and how they are contained: no caller yet (the explanation composition is not in `cmd/core`); when it lands it must take `trustWired.Locales` as its `rowreader.Locales`.
- Tests added (REQ-TRU-016, REQ-CTX; INV-12): `compose_tenant_locales_test.go` (the bound locale; no bound locale, no set, nil and empty maps; the fixed text) and `test_bench_tenants.py`.
- Regression cases added: the same. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: compose V's gwsyn source (noema#1504) after #1466 merges and G1 passes; it must not build without the ownership check (A1195). The explanation composition takes `Locales` from `trustWired`.
- Open questions (owner): none new.
- Files to read first: `services/core/cmd/core/compose_tenant_locales.go`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.

# Session 2026-12-11 21:00 WAT · TRU-19 (noema#1501: A1206, A1212; C1)

## Session summary
- What changed (PR links): noema#1501. (1) A1206: option (a) recorded in the PR body; the bench pack stays out of the real-manifests test (`f06524900`). (2) Main merged in (no rebase), `fae9fe448`: the loader keeps the per-ref manifest and takes main's manifest id of the ref's vertical. (3) A1212: migration 0065 drops the three-argument `bind_tenant_pack` and refuses a NULL or empty locale; every caller binds with a locale. Reds `2eed858bd`, `9eba57d0b`; green `0c52d6046`.
- Why: A1206, A1212.
- Risks, and how they are contained: a tenant bound by 0054's form before 0065 has rows with no locale; the function refuses a locale for such a tenant (it differs from NULL) and the core refuses mixed rows. No such row exists in the bench or the tests. 0065 is unmerged, so editing it is allowed; the number is a claim.
- Tests added (REQ-TRU-016, REQ-CTX): `TestOnlyTheFourArgumentBindExistsAndItRefusesNoLocale`, `TestASecondLocaleForATenantIsRefusedInEitherBindOrder`. Regression cases added: the same. Debt: none. Conflicts raised: the one decided by A1206.

## Pre-work for the next agent
- Exact next step: SR's read of `f06524900`, the A1212 change and the merge; EL's independent read of 0065; #1504's composition with the ownership check after #1466 merges; acct's governed write in Trust (A1215) after G1 unless EL's A1172 test needs it earlier (no such test is on main or in an open PR today).
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0065_tenant_pack_set_locale.sql`.
- Do not touch: `services/core/migrations/0054_tenant_pack_set.sql`.
