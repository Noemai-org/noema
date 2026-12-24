-- 0094: what binds a step of a handoff (EXE-18; REQ-EXE-001, REQ-TRU-010, REQ-SEC-004; INV-03, INV-12; A1867, A1883, DEC-2026-12-24-rulings-a1850-a1876). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0094 follows 0093 in this task's block; the later to merge renumbers (A34).
--
-- Execution forms the plan step of a delivery again before it sends (E5) and looks once more before the send (E7). It needs three things its login cannot read: which handoff the decision follows, the
-- setting version that handoff was bound to, and the one investigation it belongs to (the last field of the idempotency key where a destination has no status, A1883). This function tells it those
-- and nothing else, from the Record and the investigation of the login's own tenant.

GRANT CREATE ON SCHEMA public TO record_append;

-- One row for an ALLOW decision that names the handoff it follows, else no row. o_investigation_id is NULL when the correlation has no investigation or more than one: a key is never made from a guess.
CREATE FUNCTION public.handoff_step_t(p_decision_id text) RETURNS TABLE (o_handoff_ref text, o_mode text, o_capability_id text, o_config_version bigint, o_investigation_id text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN QUERY SELECT h.ref, b.o_mode, b.o_capability_id, b.o_config_version,
      (SELECT min(i.investigation_id) FROM public.investigation i WHERE i.tenant_id = v_tenant AND i.correlation_id = b.o_correlation_id HAVING count(*) = 1)
    FROM public.record_event e
    CROSS JOIN LATERAL (SELECT 'hof_' || substr(e.payload ->> 'disposition_decision_id', 5) AS ref) h
    CROSS JOIN LATERAL public.handoff_binding_t(h.ref) b
    WHERE e.tenant_id = v_tenant AND e.event_type = 'DECISION_MADE' AND e.written_by = 'core-trust' AND e.object_ref = p_decision_id AND e.payload ->> 'decision_outcome' = 'ALLOW'
      AND e.correlation_id = b.o_correlation_id;
END $$;
ALTER FUNCTION public.handoff_step_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_step_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_step_t(text) TO execution_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;

-- The function's owner reads the investigations of the calling login's tenant and no other.
GRANT SELECT ON public.investigation TO record_append;
CREATE POLICY investigation_record_append_read ON public.investigation FOR SELECT TO record_append USING (tenant_id = public.record_login_tenant('write'));

-- The query path of the read above, and of the orchestrator's own reads by correlation.
CREATE INDEX investigation_correlation_idx ON public.investigation (tenant_id, correlation_id);
