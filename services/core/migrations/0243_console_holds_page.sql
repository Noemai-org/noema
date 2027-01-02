-- 0243: the console's list of open holds, one page at a time (UI-08; R20 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003, REQ-SEC-004; INV-11, INV-12; AGENT-16). Forward-only: never edited after merge.
-- Number: main's highest (0240) plus one in chain order, after the held-action pair 0241 and 0242 (R47); the later pull request to merge renumbers (A2237). No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- console_holds_page_t: the open holds of the calling console login's own tenant, newest first, one page. A hold is open when no closing decision stands on it (a re-check closes nothing, as console_held_t reads it)
-- and it has not expired at p_now. The page is keyed by the position of the last hold read (p_after_created, p_after_ref: created_at then hold_ref, descending), so no page repeats or skips a hold, and a cursor is a
-- position and never a key. The page size is p_limit: the caller's, with no default here or anywhere (AGENT-16); a size of none or below is refused. It takes no tenant, writes nothing and reads no clock: p_now is the
-- caller's. It shows what the operator's list shows and nothing of the evidence: the hold's reference, the action in words, the reason, the state and the times.

GRANT CREATE ON SCHEMA public TO record_append;   -- so that the function can be owned by it; revoked at the end, as 0243 does

CREATE FUNCTION public.console_holds_page_t(p_now timestamptz, p_after_created timestamptz, p_after_ref text, p_limit integer)
RETURNS TABLE (o_hold_ref text, o_investigation_id text, o_execution_state text, o_action_text text, o_hold_reason text, o_created_at timestamptz, o_not_after timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  IF p_now IS NULL OR p_limit IS NULL OR p_limit < 1 THEN
    RAISE EXCEPTION 'console holds: a clock and a page size are needed' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF (p_after_created IS NULL) <> (p_after_ref IS NULL) THEN
    RAISE EXCEPTION 'console holds: a cursor is a time and a reference together' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY SELECT a.hold_ref, a.investigation_id, a.execution_state, a.action_text, a.hold_reason, a.created_at, a.not_after
    FROM public.held_action a
   WHERE a.tenant_id = v_tenant
     AND a.not_after > p_now
     AND NOT EXISTS (SELECT 1 FROM public.held_decision d WHERE d.tenant_id = v_tenant AND d.hold_ref = a.hold_ref AND d.decision <> 'RECHECK')
     AND (p_after_created IS NULL OR (a.created_at, a.hold_ref) < (p_after_created, p_after_ref))
   ORDER BY a.created_at DESC, a.hold_ref DESC
   LIMIT p_limit;
END $$;
ALTER FUNCTION public.console_holds_page_t(timestamptz, timestamptz, text, integer) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_holds_page_t(timestamptz, timestamptz, text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_holds_page_t(timestamptz, timestamptz, text, integer) TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
