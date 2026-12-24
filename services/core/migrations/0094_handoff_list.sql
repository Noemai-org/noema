-- 0094: the console's read of a tenant's handoffs, and how many wait (EXE-18; REQ-TRU-010, REQ-UI-003, REQ-SEC-004; INV-04, INV-12, INV-30; A1855, A1875, A1879, A1891, A2044, A2048, A2049).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0094 follows 0093 in this task's block; the later to merge renumbers (A34).
--
-- Nothing new is stored. A row is the ESCALATE decision of the Record (0090) with its opening (0090) and Outcome's verification (0092). handoff_item says once what a handoff is and when one waits; the list and the
-- count both read it, so they cannot disagree. The functions give facts and no words, and no clock is read here: an age is the reader's (orchestrator/handoff/list).
--
-- Who may read: the tenant's control-plane admin login, for its own tenant, which is the login's and never an argument (INV-12). When the console has a read-only role of its own (UI-08), its migration
-- replaces the one line of each function that names the tenant, adds that role's policies for the functions' owner (record_append) and grants the role EXECUTE.

GRANT CREATE ON SCHEMA public TO record_append;

-- What the owner of the functions reads for them: the rows of the reader's own tenant, in a table that holds references and times only, and three columns of
-- the investigation, which name the one the handoff belongs to.
GRANT SELECT ON public.handoff_verified TO record_append;
GRANT SELECT (tenant_id, investigation_id, correlation_id) ON public.investigation TO record_append;
CREATE POLICY investigation_console_read ON public.investigation FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY handoff_verified_console_read ON public.handoff_verified FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());

-- Every handoff. It waits when an operator is still to open it: its decision names ASSISTED or GOVERNED (in any other mode, or in none, nothing was handed off; handoff_mode_live, 0090), nobody opened it, and no verified step handed the matter over (A2048, A2049). The tenant's
-- having no setting does not end the wait: the item is there to be seen. No login is granted this view.
CREATE VIEW public.handoff_item AS
  SELECT e.tenant_id, e.seq, e.at, e.correlation_id, e.payload, 'hof_' || substr(e.object_ref, 5) AS handoff_ref, o.opened_by, o.opened_at, v.verified_at,
      public.handoff_mode_live(e.payload ->> 'mode') AND o.handoff_ref IS NULL AND v.handoff_ref IS NULL AS waiting
    FROM public.record_event e
    LEFT JOIN public.handoff_opened o ON o.tenant_id = e.tenant_id AND o.handoff_ref = 'hof_' || substr(e.object_ref, 5)
    LEFT JOIN public.handoff_verified v ON v.tenant_id = e.tenant_id AND v.handoff_ref = 'hof_' || substr(e.object_ref, 5)
    WHERE e.event_type = 'DECISION_MADE' AND e.payload ->> 'decision_outcome' = 'ESCALATE' AND NOT e.payload ? 'disposition_decision_id' AND e.written_by = 'core-trust'
      AND e.object_ref ~ '^dec_[0-9A-Za-z]{2,32}$';
ALTER VIEW public.handoff_item OWNER TO record_append;
REVOKE ALL ON public.handoff_item FROM PUBLIC;

-- One page, newest first: the handoffs with a sequence below p_before (NULL: from the newest). o_investigation_id is NULL unless the correlation has exactly one. What the decision says of the target and of the
-- evidence is given only when the decision says that it confirmed the target; otherwise o_target_confirmed is false and nothing of it leaves (A2044).
CREATE FUNCTION public.handoff_list_t(p_unopened boolean, p_before bigint, p_limit integer)
RETURNS TABLE (o_seq bigint, o_handoff_ref text, o_investigation_id text, o_created_at timestamptz, o_mode text, o_reason text, o_unresolved text, o_target_confirmed boolean, o_target_masked text,
               o_evidence_ref text, o_destination text, o_label text, o_opened_by text, o_opened_at timestamptz, o_verified_at timestamptz, o_waiting boolean)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff list: this login reads no tenant''s handoffs' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_unopened IS NULL OR p_limit IS NULL OR p_limit < 1 THEN
    RAISE EXCEPTION 'handoff list: the filter and a page size are needed' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY
  SELECT h.seq, h.handoff_ref, (SELECT min(i.investigation_id) FROM public.investigation i WHERE i.tenant_id = v_tenant AND i.correlation_id = h.correlation_id HAVING count(*) = 1),
      h.at, h.payload ->> 'mode', h.payload -> 'reason_codes' ->> 0, h.payload -> 'handoff' ->> 'unresolved', c.yes,
      CASE WHEN c.yes THEN h.payload -> 'handoff' ->> 'target_masked' END, CASE WHEN c.yes THEN h.payload -> 'handoff' ->> 'evidence_ref' END,
      s.destination, s.label, h.opened_by, h.opened_at, h.verified_at, h.waiting
    FROM public.handoff_item h
    CROSS JOIN LATERAL (SELECT COALESCE(h.payload -> 'handoff' -> 'target_confirmed' = 'true'::jsonb, false) AS yes) c
    LEFT JOIN public.handoff_setting s ON s.tenant_id = v_tenant AND s.capability_id = h.payload -> 'handoff_setting' ->> 'capability_id'
      AND s.config_version = (h.payload -> 'handoff_setting' ->> 'config_version')::bigint
    WHERE h.tenant_id = v_tenant AND (p_before IS NULL OR h.seq < p_before) AND NOT (p_unopened AND h.opened_at IS NOT NULL)
    ORDER BY h.seq DESC LIMIT p_limit;
END $$;
ALTER FUNCTION public.handoff_list_t(boolean, bigint, integer) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_list_t(boolean, bigint, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_list_t(boolean, bigint, integer) TO record_emitter;

-- How many of the login's tenant's handoffs wait (A2049).
CREATE FUNCTION public.handoff_waiting_t() RETURNS bigint
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff list: this login reads no tenant''s handoffs' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN (SELECT count(*) FROM public.handoff_item h WHERE h.tenant_id = v_tenant AND h.waiting);
END $$;
ALTER FUNCTION public.handoff_waiting_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_waiting_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_waiting_t() TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;

-- The query path of the page and of the count: a tenant's handoffs, newest first.
CREATE INDEX record_event_handoff_idx ON public.record_event (tenant_id, seq DESC)
  WHERE event_type = 'DECISION_MADE' AND payload ->> 'decision_outcome' = 'ESCALATE' AND NOT payload ? 'disposition_decision_id';
