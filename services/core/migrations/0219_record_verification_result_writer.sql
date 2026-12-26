-- 0219_record_verification_result_writer.sql (REC-07; REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-12, INV-21; Tier 1: migration; rulings A2237, A2240).
-- A merged migration is never edited (AGENTS section 7): 0199 stays as merged, and this one changes what it set up. The number is a claim, not a reservation: main's highest is 0216 (noema#1790); open release PR #1794 (c99235a94) holds 0217 and 0218 and open #1896 also claims 0218, so this takes 0219 (A2237, SR on #1881). Renumbered from 0200, 0212 and 0217; the next merge to land renumbers again if it collides.
--
-- What it changes, in two parts.
--
-- 1. The result is written by a separate login (A2240). Until now the verifier (record_verify) also held INSERT on record_verification_result, so a verifier that was taken over could write a
-- result of its own making and the status would read "current" on it. From here the verifier READS (SELECT, every tenant) and holds no INSERT; the rows are written by the group role
-- record_verify_result, whose login is separate and which holds INSERT on this one table and no other privilege (row security stays forced; the one INSERT policy is for that role alone).
-- The role is created by deploy/compose/postgres/init.sh, never here (a migration does not create a role): a missing role stops the migration and says where to create it. The two roles are
-- members of nothing and of each other in neither direction, so no login of one holds the other's privilege.
--
-- 2. A malformed anchor is told apart from a mismatch or a truncation (A2240, design A2090). The table gains `anchor_malformed`: how many of the findings were malformed objects, which can
-- never be removed from a write-once store and must not stop the tenant (a halt on one would let anyone who can write to the store shut a tenant down). A result whose findings are all
-- malformed is an ERROR for the status (never CURRENT; acting alone stops, every consequential write needs confirmation, reads continue, the operator is alerted); a mismatch or a truncation
-- still halts. The count is a part of the findings and only of a FINDINGS result; the default is none, so every row written before this migration reads as it did.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'record_verify_result') THEN
    RAISE EXCEPTION 'the role record_verify_result does not exist: create it in deploy/compose/postgres/init.sh before migrating';
  END IF;
END $$;

ALTER TABLE record_verification_result ADD COLUMN anchor_malformed integer NOT NULL DEFAULT 0 CHECK (anchor_malformed >= 0);
ALTER TABLE record_verification_result ADD CONSTRAINT record_verification_result_malformed_part CHECK (anchor_malformed <= anchor_findings);

REVOKE INSERT ON record_verification_result FROM record_verify;
DROP POLICY record_verification_result_verify_append ON record_verification_result;

GRANT USAGE ON SCHEMA public TO record_verify_result;
GRANT INSERT ON record_verification_result TO record_verify_result;
CREATE POLICY record_verification_result_writer_append ON record_verification_result FOR INSERT TO record_verify_result WITH CHECK (true);
