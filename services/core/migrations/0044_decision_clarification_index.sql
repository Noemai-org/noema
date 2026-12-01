-- 0044: the index of the clarification lookup (AMB-03; ruling A779, interim, relayed; PERD REQ-AMB-005, REQ-TRU-003; INV-12). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The number is the next free after 0043 (#1021), reserved for A779; the later PR to merge renumbers (A34).
--
-- The answer to a clarification names it by the id inside the CLARIFY Decision Record's document:
--   SELECT ... FROM decision_record WHERE tenant_id = $1 AND outcome = 'CLARIFY' AND json -> 'clarification' ->> 'clarification_id' = $2
-- This is the query path's own named index, partial on the outcome, with tenant_id first. It changes no table, role, grant, policy or trigger: trust_rw already holds SELECT on
-- decision_record under row security, the immutability guard is untouched, and Voice reads the same record. It is not unique: this migration adds a lookup and no write rule, and
-- the reader refuses an id that two records carry. Whether the id should be unique is listed for the Architect.

CREATE INDEX decision_record_clarification_idx ON decision_record
  (tenant_id, (json -> 'clarification' ->> 'clarification_id'))
  WHERE outcome = 'CLARIFY';
