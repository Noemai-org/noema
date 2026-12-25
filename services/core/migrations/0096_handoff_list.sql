-- 0096: the console's read of a tenant's handoffs (EXE-18; REQ-TRU-010, REQ-UI-003, REQ-SEC-004; INV-04, INV-12, INV-30; A1855, A1875, A1879, A1891, DEC-2026-12-24-rulings-a1850-a1876).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0096 follows 0095 in this task's block; the later to merge renumbers (A34).
--
-- Nothing new is stored. A row is the ESCALATE decision of the Record (0090) with what the Record and the handoff's own tables say of it. The function gives facts; the one rule that names a status is
-- delivery.Next and the reader beside it (orchestrator/handoff/delivery), so the console and the courier cannot disagree. No raw reference leaves it: the target on the event is masked by Trust.
--
-- Who may read: the tenant's control-plane admin login, for its own tenant, which is the login's and never an argument (INV-12). When the console has a read-only role of its own (UI-08), its migration
-- replaces the function's one line that names the tenant, adds that role's policies for the function's owner (record_append) and grants the role EXECUTE.

GRANT CREATE ON SCHEMA public TO record_append;

-- One page, newest first: the handoffs with a sequence below p_before (NULL: from the newest). o_investigation_id is NULL unless the correlation has exactly one. o_superseded is true when a later handoff
-- of the same matter exists: nothing is delivered for this one any more. o_changed_at is the time of the last event of its delivery, or its own.
CREATE FUNCTION public.handoff_list_t(p_unopened boolean, p_before bigint, p_limit integer)
RETURNS TABLE (o_seq bigint, o_handoff_ref text, o_investigation_id text, o_created_at timestamptz, o_mode text, o_reason text, o_unresolved text, o_target_masked text, o_evidence_ref text,
               o_destination text, o_label text, o_opened_by text, o_opened_at timestamptz, o_verified_at timestamptz, o_alert text, o_alert_at timestamptz,
               o_grant_id text, o_expires_at timestamptz, o_void_reason text, o_spent boolean, o_receipt_id text, o_verdict text, o_changed_at timestamptz, o_superseded boolean,
               o_stopped boolean, o_stopped_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_stopped boolean; v_stopped_at timestamptz;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff list: this login reads no tenant''s handoffs' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_unopened IS NULL OR p_limit IS NULL OR p_limit < 1 THEN
    RAISE EXCEPTION 'handoff list: the filter and a page size are needed' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  SELECT t.kill_switch INTO v_stopped FROM public.tenant t WHERE t.tenant_id = v_tenant;
  IF v_stopped THEN
    SELECT max(k.at) INTO v_stopped_at FROM public.record_event k
      WHERE k.tenant_id = v_tenant AND k.event_type = 'KILL_SWITCH_CHANGED' AND k.object_ref = v_tenant AND k.written_by = 'admin' AND k.payload ->> 'kill_switch' = 'true'
        AND k.payload ->> 'previous' = 'false' AND NOT k.payload ? 'scope_kind';
  END IF;
  RETURN QUERY
  WITH page AS (
    SELECT e.seq, e.at, e.correlation_id, e.payload, 'hof_' || substr(e.object_ref, 5) AS ref FROM public.record_event e
      WHERE e.tenant_id = v_tenant AND e.event_type = 'DECISION_MADE' AND e.payload ->> 'decision_outcome' = 'ESCALATE' AND NOT e.payload ? 'disposition_decision_id' AND e.written_by = 'core-trust'
        AND e.object_ref ~ '^dec_[0-9A-Za-z]{2,32}$' AND (p_before IS NULL OR e.seq < p_before)
        AND NOT (p_unopened AND EXISTS (SELECT 1 FROM public.handoff_opened x WHERE x.tenant_id = v_tenant AND x.handoff_ref = 'hof_' || substr(e.object_ref, 5)))
      ORDER BY e.seq DESC LIMIT p_limit)
  SELECT h.seq, h.ref,
      (SELECT min(i.investigation_id) FROM public.investigation i WHERE i.tenant_id = v_tenant AND i.correlation_id = h.correlation_id HAVING count(*) = 1),
      h.at, h.payload ->> 'mode', h.payload -> 'reason_codes' ->> 0, h.payload -> 'handoff' ->> 'unresolved', h.payload -> 'handoff' ->> 'target_masked', h.payload -> 'handoff' ->> 'evidence_ref',
      s.destination, s.label, o.opened_by, o.opened_at, v.verified_at, a.status, a.raised_at,
      d.grant_id, (g.payload ->> 'expires_at')::timestamptz, b.payload ->> 'reason', p.event_id IS NOT NULL, r.payload ->> 'receipt_id', c.payload -> 'verdict' ->> 'verdict',
      GREATEST(h.at, g.at, b.at, p.at, r.at, c.at),
      EXISTS (SELECT 1 FROM public.record_event n WHERE n.tenant_id = v_tenant AND n.correlation_id = h.correlation_id AND n.seq > h.seq AND n.event_type = 'DECISION_MADE' AND n.written_by = 'core-trust'
                AND n.payload ->> 'decision_outcome' = 'ESCALATE' AND NOT n.payload ? 'disposition_decision_id'),
      v_stopped, v_stopped_at
    FROM page h
    LEFT JOIN public.handoff_setting s ON s.tenant_id = v_tenant AND s.capability_id = h.payload -> 'handoff_setting' ->> 'capability_id'
      AND s.config_version = (h.payload -> 'handoff_setting' ->> 'config_version')::bigint
    LEFT JOIN public.handoff_opened o ON o.tenant_id = v_tenant AND o.handoff_ref = h.ref
    LEFT JOIN public.handoff_verified v ON v.tenant_id = v_tenant AND v.handoff_ref = h.ref
    LEFT JOIN public.handoff_alert a ON a.tenant_id = v_tenant AND a.handoff_ref = h.ref
    LEFT JOIN public.handoff_delivery d ON d.tenant_id = v_tenant AND d.handoff_ref = h.ref
    LEFT JOIN LATERAL (SELECT e.at, e.payload FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = 'GRANT_ISSUED' AND e.object_ref = d.grant_id AND e.written_by = 'core-trust'
        ORDER BY e.seq LIMIT 1) g ON true
    LEFT JOIN LATERAL (SELECT e.at, e.payload FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = 'GRANT_VOIDED' AND e.object_ref = d.grant_id AND e.written_by = 'core-execution'
        ORDER BY e.seq LIMIT 1) b ON true
    LEFT JOIN LATERAL (SELECT e.at, e.event_id FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = 'GRANT_SPENT' AND e.object_ref = d.grant_id AND e.written_by = 'core-execution'
        ORDER BY e.seq LIMIT 1) p ON true
    LEFT JOIN LATERAL (SELECT e.at, e.payload FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = 'RECEIPT' AND e.object_ref = d.grant_id AND e.written_by = 'core-execution'
        ORDER BY e.seq LIMIT 1) r ON true
    LEFT JOIN LATERAL (SELECT e.at, e.payload FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = h.correlation_id AND e.event_type = 'VERDICT' AND e.written_by = 'core-outcome'
        AND e.payload -> 'verdict' ->> 'receipt_id' = r.payload ->> 'receipt_id' ORDER BY e.seq DESC LIMIT 1) c ON true
    ORDER BY h.seq DESC;
END $$;
ALTER FUNCTION public.handoff_list_t(boolean, bigint, integer) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_list_t(boolean, bigint, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_list_t(boolean, bigint, integer) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;

-- What the function's owner reads for it: the rows of the reader's own tenant, in tables that hold references and times only.
GRANT SELECT ON public.handoff_verified, public.handoff_alert, public.handoff_delivery TO record_append;
CREATE POLICY handoff_verified_console_read ON public.handoff_verified FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY handoff_alert_console_read ON public.handoff_alert FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY handoff_delivery_console_read ON public.handoff_delivery FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());

-- The query path of the page: a tenant's handoffs, newest first.
CREATE INDEX record_event_handoff_idx ON public.record_event (tenant_id, seq DESC)
  WHERE event_type = 'DECISION_MADE' AND payload ->> 'decision_outcome' = 'ESCALATE' AND NOT payload ? 'disposition_decision_id';
