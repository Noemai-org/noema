-- 0047: the control plane reads the decision that clears a reversal freeze (EXE-06; REQ-RES-002, REQ-TRU-010; INV-11, INV-12, INV-20; ruling A799 and A802, interim). Forward-only. Tier 1 (migration).
--
-- The operator route that resolves a reversal freeze runs in the ops process, whose only database identity is the tenant's admin emitter login (0011, 0042). It must check one decision: that
-- it exists for the tenant, what its outcome is, the correlation it belongs to, and the freeze row it names (`freeze_event_id` of decision-record.v2, A802). That login has no read of
-- decision_record, and gets none: this migration adds ONE function and nothing else.
--
--   freeze_clearing_decision_t(decision_id)   returns, for the calling admin login's own tenant, the decision's outcome, its correlation_id and its freeze_event_id (NULL when the decision
--                                             names none), and no other member of the record. It takes no tenant argument. SECURITY DEFINER, owned by record_append, EXECUTE for record_emitter
--                                             alone; a login that is not a tenant's admin login is refused inside (42501), and another tenant's decision is the same answer as no decision (no row).
--
-- Row security: decision_record forces it, so record_append, the owner of the function, gets a SELECT policy that matches the admin login's own tenant only (public.admin_login_tenant(),
-- 0042) and a column grant of exactly the four members the function reads; a session with no admin mapping, including record_append's own, sees no row.

GRANT CREATE ON SCHEMA public TO record_append;

GRANT SELECT (tenant_id, decision_id, outcome, json) ON public.decision_record TO record_append;
CREATE POLICY decision_record_freeze_clearing_read ON public.decision_record FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());

CREATE FUNCTION public.freeze_clearing_decision_t(p_decision_id text) RETURNS TABLE (outcome text, correlation_id text, freeze_event_id text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'freeze clearing: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_decision_id IS NULL THEN
    RAISE EXCEPTION 'freeze clearing: the decision is needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  RETURN QUERY SELECT d.outcome, d.json ->> 'correlation_id', d.json ->> 'freeze_event_id'
    FROM public.decision_record d WHERE d.tenant_id = v_tenant AND d.decision_id = p_decision_id;
END $$;
ALTER FUNCTION public.freeze_clearing_decision_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.freeze_clearing_decision_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.freeze_clearing_decision_t(text) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
