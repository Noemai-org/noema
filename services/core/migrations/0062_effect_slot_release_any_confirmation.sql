-- 0062: any confirmation of the slot's epoch refuses a release, and the settling finding is a stored finding (EXE-14 fix; REQ-EXE-009, REQ-SEC-004; SoT v1.13 INV-31, INV-37, AGENT-08; ruling A1026 of the
-- Architect, SR's P1 on noema#1380; A945, A985, A920). Forward-only: 0059 is merged and is never edited. No CREATE ROLE here. The number is a claim (ruling A34): 0061 is taken on main by TRU-17.
--
-- The defect. `effect_slot_release` (0049, rewritten by 0059 and patched by 0060) refused a release only for a contrary finding (EFFECT_CONFIRMED) with `as_of <= the absence's as_of`. A
-- confirmation read AFTER the absence, and before the release, did not refuse it: the next epoch could then be reserved and the original corrected a second time. A1026: any EFFECT_CONFIRMED
-- finding for the slot's epoch, read at any time before the release, refuses it.
--
-- The change, one. The stored definition of the function is read, the condition `AND c.as_of <= v_find.as_of` is removed and the refusal's text says what the rule now is, and the function is replaced
-- in place (CREATE OR REPLACE keeps the owner, the grants and the SECURITY DEFINER and search_path settings). Patching the stored definition and not repeating a body is deliberate, as in 0060: the
-- cast 0060 fixed stays. The migration refuses to finish if the condition is still there or the function does not hold the refusal.
--
-- The change, two. `effect_slot.settle_finding_id` (0059) is a composite foreign key to `effect_slot_finding (tenant_id, finding_id)`, the table's own unique key: a settling finding is a stored finding
-- of the same tenant, for the owner too. It does not bind the finding to the slot's key and epoch; `effect_slot_settle` checks that. With the key, TRUNCATE of the finding table is refused by Postgres
-- (0A000) before its trigger runs, as for any referenced table; the table stays append-only.

DO $$
DECLARE
  f CONSTANT regprocedure := 'public.effect_slot_release(text, integer, text, text, text)'::regprocedure;
  v_def text;
BEGIN
  v_def := pg_catalog.pg_get_functiondef(f);
  IF pg_catalog.strpos(v_def, ' AND c.as_of <= v_find.as_of') = 0 THEN
    RAISE EXCEPTION '0062: effect_slot_release does not hold the as_of condition this migration removes' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  v_def := pg_catalog.replace(v_def, ' AND c.as_of <= v_find.as_of', '');
  v_def := pg_catalog.replace(v_def, 'a contrary finding was read between the dispatch and the absence (A945)', 'a confirmation of this epoch was read before the release (A1026)');
  EXECUTE v_def;
  v_def := pg_catalog.pg_get_functiondef(f);
  IF pg_catalog.strpos(v_def, 'c.as_of <= v_find.as_of') > 0 OR pg_catalog.strpos(v_def, 'c.effect_state = ''EFFECT_CONFIRMED''') = 0 OR pg_catalog.strpos(v_def, '(A1026)') = 0 THEN
    RAISE EXCEPTION '0062: effect_slot_release does not refuse on any confirmation after the patch' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
END $$;

ALTER TABLE effect_slot ADD CONSTRAINT effect_slot_settle_finding_fk FOREIGN KEY (tenant_id, settle_finding_id) REFERENCES effect_slot_finding (tenant_id, finding_id);
