-- 0060: the same-transaction check of the effect slot casts the transaction id directly (EXE-14; REQ-EXE-009, REQ-SEC-004; SoT v1.13 INV-31, INV-37, AGENT-08; ruling A1006 of the Architect;
-- A920). Forward-only: 0049 is merged and is never edited. No CREATE ROLE here. The number is a claim (ruling A34); 0060 is the next free number on the ledger.
--
-- The defect. `effect_slot_reserve` and `effect_slot_release` (0049) prove that the grant was spent in this very transaction by comparing `grant_spend.xmin` with
-- `pg_current_xact_id()::text::xid`. `pg_current_xact_id()` is an xid8, 64 bits with the epoch in the high 32. Its text, cast to `xid`, raises "value out of range for type xid"
-- (22003) once the counter passes 2^32 - 1, so from then on every reserve and every release refuses (fail closed, and every governed write stops). The explicit cast `xid8::xid` keeps the
-- low 32 bits with no error, and the low 32 bits are what `xmin` holds.
--
-- The change. Only that cast changes, in both functions. The stored definition of each function is read, the text cast is replaced by `pg_catalog.pg_current_xact_id()::pg_catalog.xid`, and the
-- function is replaced in place (CREATE OR REPLACE keeps the owner, the grants and the SECURITY DEFINER and search_path settings). Patching the stored definition, and not repeating a body, is
-- deliberate: a later migration (0059, noema#1380) re-creates `effect_slot_release`, and 0060 is correct whichever of the two is applied first on a fresh database, as it runs after 0059.
-- The migration refuses to finish if either function does not end up with the direct cast and without the text cast.
--
-- Not here: the counter past 2^32 - 1 cannot be reached by a test through ordinary transactions. The tests read the function text and the server's cast semantics, and run the slot as the
-- non-superuser migration login (A920).

DO $$
DECLARE
  f regprocedure;
  v_def text;
BEGIN
  FOREACH f IN ARRAY ARRAY[
    'public.effect_slot_reserve(text, text, text, text, text)'::regprocedure,
    'public.effect_slot_release(text, integer, text, text, text)'::regprocedure
  ] LOOP
    v_def := pg_catalog.replace(pg_catalog.pg_get_functiondef(f), 'pg_catalog.pg_current_xact_id()::text::xid', 'pg_catalog.pg_current_xact_id()::pg_catalog.xid');
    EXECUTE v_def;
    v_def := pg_catalog.pg_get_functiondef(f);
    IF pg_catalog.strpos(v_def, '::text::xid') > 0 OR pg_catalog.strpos(v_def, 'pg_catalog.pg_current_xact_id()::pg_catalog.xid') = 0 THEN
      RAISE EXCEPTION '0060: % does not hold the direct transaction-id cast after the patch', f USING ERRCODE = 'integrity_constraint_violation';
    END IF;
  END LOOP;
END $$;
