# Session 2026-12-05 07:20 WAT · TRU-17

## Session summary
- What changed (PR noema#1184, stacked on noema#1176): slice 1 of TRU-17, `trust/finality.Decide`, the decision table over the lattice, finality and the exposure meter (pure function), with its tests.
- Why: REQ-TRU-014 (INV-32, INV-31); A859 and A860 put TRU-17 at Mon 7 Dec.
- Risks, and how they are contained: nothing composes the package yet; fails closed everywhere (unknown state, undeclared finality, unreadable or mismatched meter, a window not yet passed, an overflow); no Founder value in code.
- Tests added (REQ-TRU-014; INV-32, INV-31): 17 tests including a property test over every state, finality, time, meter and remedy; 15 of 15 hand mutants killed (one survivor was a redundant check and was removed).
- Regression cases added: elapsed time alone; the window's exact end; the envelope's exact edge; an overflowing sum; an unreadable or other-currency or overfull meter; a revocable declaration with no window.
- Debt entries: none. Conflicts raised: none; one reading said in the PR (INSUFFICIENT_EVIDENCE waits).

## Pre-work for the next agent
- Exact next step: `0052_exposure_meter.sql` (per-tenant row, read and updated in the spend transaction, never cached), the `EXPOSURE_RECORDED` event, the pack envelope field once CON-10 lands `pack.v2`, then the wiring in `trust/decide`, then CONFIRM with the approval packet hash inside the binding hash (CON-12).
- Open questions (Founders): FD-18 envelope values; whether INSUFFICIENT_EVIDENCE should wait or escalate.
- Files to read first: `trust/finality/README.md`, `trust/lattice/README.md`.
- Do not touch: `trust/lattice` (TRU-16, #1176).

# Session 2026-12-05 10:10 WAT · TRU-17 (slice 2)

## Session summary
- What changed (PR noema#1184): `0052_exposure_meter.sql` (`exposure_envelope`, `exposure_entry`, `provision_exposure_envelope`, `exposure_reserve`, `exposure_read`), `platform/db/exposure_meter_test.go`, a paragraph in `migrations/README.md`. Red `f3a6995a` is the test file alone and failed (the provisioning and reservation functions do not exist; seen locally, the CI run is read at the green push).
- Why: REQ-TRU-014; no remedy may push the meter beyond its envelope, the meter is a Postgres row read and updated in the spend transaction, an unreadable meter is not eligible.
- Risks, and how they are contained: additive migration, no role created, no existing table touched; the limit is provisioned data (AGENT-16) and no number is in code; `used` is the sum of an insert-only ledger, so it cannot disagree with its history; the advisory lock serialises reservations of one tenant and currency (30 concurrent reservations of 10 against 100: exactly 10 succeed).
- Tests added (REQ-TRU-014, REQ-SEC-004, REQ-AUD-001, INV-12, INV-31, INV-32): 10 tests; 24 of 32 hand mutants of the SQL killed. The 8 survivors are redundant layers kept on purpose: the amount checks in the function and in the column (each refuses what the other does), the truncate trigger of the envelope (a foreign key already refuses a truncate), the entry insert policy (only the function inserts, always for the login's tenant), the two INSERT grants (no INSERT policy for `trust_rw`), and the entry's foreign key (the function checks the envelope).
- Regression cases added: exact-limit, one-over, replay, per-currency and per-tenant cases.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: wire `exposure_read` into `finality.Meter` in `trust/decide` and `exposure_reserve` into the spend transaction with `Result.Reserve`; `EXPOSURE_RECORDED` once REC-16 and REC-17 land; the pack envelope field (CON-10 `pack.v2`) that tells provisioning what limit to set; CONFIRM with the packet hash inside the binding hash (stack on CON-12, noema#1179).
- Open questions (Founders): where the envelope is declared (the pack) and who provisions it; whether the envelope is per currency only or also per capability.
- Files to read first: `migrations/0052_exposure_meter.sql`, `trust/finality/README.md`.
- Do not touch: `0012_decision_record.sql` (`decision_login_tenant`).

# Session 2026-12-05 13:30 WAT · TRU-17 (CI fix)

## Session summary
- What changed (PR noema#1184): the slice 2 green head `ef04e936` failed `TestEveryTenantTableForcesRowSecurityWithAPolicyBoundToTheLoginsTenant`: 0052's `exposure_envelope_provision` policy (`WITH CHECK (true)`) is not bound to a login's tenant. Reproduced locally, then removed the policy (a provisioning write names any tenant; the migrating role is a superuser, as the migrations README states, and is not subject to row security; one that is not is refused, which fails closed). The guard test is untouched; the 10 exposure tests still pass.
- Why: the guard is the red; my earlier local run named only my own tests.
- Tests added: none (the guard is the regression case). Debt: none. Conflicts raised: none.

