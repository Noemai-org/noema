-- 0048: the outcome login reads the epoch stored with an admitted intent, and nothing else of it (STM-01 follow-up; ruling A798 of the Architect, 29 Nov 2026, interim, relayed:
-- "#1073 binds verification to the stored epoch (the one recorded in the grant or receipt), not a live read, so it replays deterministically (INV-21). C2 follows up"; A740, A776;
-- REQ-VER-001, REQ-SEC-004; INV-04, INV-12, INV-19, INV-21). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
-- The number is a claim: 0044 is noema#1084's; if merge order changes, the later pull request renumbers (ruling A34); `Migrate` accepts a gap.
--
-- Why. The verification request binds the pack's EPOCH variable (A740). Until now the core read the subject's case list live at verification time; the answer then depends on the case
-- system's state at that moment, so the same grant could verify against different epochs. The epoch the grant's idempotency key was made from is the one stored with the admitted intent
-- the decision was made on (`admitted_intent.logical_resolution_epoch`, 0033, 0037, in the same transaction as its Record event): that is the stored epoch, and reading it makes the
-- request a pure function of rows that are never edited (admitted_intent is insert-only).
--
-- What it does. `outcome_rw` gets SELECT on four columns of `admitted_intent`, the ones the lookup needs and no other: the tenant, the intent id, the intent hash and the epoch. It does not
-- get the document, the correlation id or the subject reference, and no write of any kind (a column-level grant leaves the table-level privileges as 0026 pinned them). The existing row
-- policy `admitted_intent_read` is widened to the outcome login, so the same tenant scoping applies to it as to the other readers: a login sees only its own tenant's rows (INV-12).
-- No new table, role, function or index: the lookup is by the primary key's leading columns and the hash, on a row set of one intent.

GRANT SELECT (tenant_id, intent_id, intent_hash, logical_resolution_epoch) ON admitted_intent TO outcome_rw;
ALTER POLICY admitted_intent_read ON admitted_intent TO orchestrator_rw, trust_rw, execution_rw, outcome_rw;
