-- 0098: handoff_one finds the decision of a reference through an index (EXE-18; C1's note on 0090, A2123; REQ-TRU-010). Forward-only: never edited after merge. The later pull request to merge renumbers (A34, A2123).
--
-- 0092's function, unchanged but for one condition: the first lookup names the event's type. A decision of a handoff is a DECISION_MADE and nothing else is (handoff_decision, 0090), so the answer is the same for
-- every reference, and record_event_type_object_idx (0067) serves the lookup whatever the size of the tenant's Record. Its owner and its privileges stay, as CREATE OR REPLACE leaves them.

GRANT CREATE ON SCHEMA public TO record_append;
CREATE OR REPLACE FUNCTION public.handoff_one(p_tenant text, p_handoff_ref text) RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.handoff_ref
    FROM public.record_event e
    JOIN public.handoff_decision d ON d.tenant_id = e.tenant_id AND d.seq = e.seq
    JOIN public.handoff_decision s ON s.tenant_id = d.tenant_id AND s.correlation_id = d.correlation_id
      AND (s.seq = d.seq OR s.payload -> 'reason_codes' ->> 0 = d.payload -> 'reason_codes' ->> 0)
    WHERE e.tenant_id = p_tenant AND e.event_type = 'DECISION_MADE' AND e.object_ref = 'dec_' || substr(p_handoff_ref, 5) AND d.handoff_ref = p_handoff_ref
    ORDER BY EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = s.tenant_id AND v.handoff_ref = s.handoff_ref) DESC,
      public.handoff_mode_live(s.payload ->> 'mode') DESC, (s.payload -> 'handoff_setting' ->> 'config_version' IS NOT NULL) DESC, s.seq LIMIT 1
$$;
REVOKE CREATE ON SCHEMA public FROM record_append;
