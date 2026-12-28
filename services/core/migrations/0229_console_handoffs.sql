-- 0229: the console reads the handoffs of its own tenant, and how many wait (UI-08 slice 3; EXE-18 stacked; REQ-UI-003, REQ-SEC-004, REQ-TRU-010; INV-12; A1875, A2044, A2049, A2050).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- Numbered above main's highest at the time (A2237, A2249); the second of two migrations to merge renumbers. It follows 0220 (the console's own role) and 0209 (the handoff builder's list, which this reads).
--
-- This is the step 0209 describes: "When the console has a read-only role of its own (UI-08), its migration replaces the one line of each function that names the tenant, adds that role's policies for the
-- functions' owner (record_append) and grants the role EXECUTE." Nothing new is stored, no second handoff record exists, and the two functions keep their one body: only the line that names the tenant
-- changes, to the tenant of an admin emitter login or, failing that, of a console login. The two kinds of login are different powers of different logins, so a login has at most one of them.
--
-- console_read gets EXECUTE on these two functions and on nothing else new. It still holds no privilege on any table, and it cannot call handoff_open_lock_t or handoff_open_apply_t (they are the admin
-- emitter's): the console never opens a handoff itself. The policies below let the functions' owner read the console login's own tenant's rows of four tables, and no other tenant's.

GRANT CREATE ON SCHEMA public TO record_append;

CREATE POLICY handoff_opened_console_read ON public.handoff_opened FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
CREATE POLICY handoff_setting_console_read ON public.handoff_setting FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
CREATE POLICY handoff_verified_console_read_2 ON public.handoff_verified FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
CREATE POLICY investigation_console_read_2 ON public.investigation FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

CREATE OR REPLACE FUNCTION public.handoff_list_t(p_unopened boolean, p_before bigint, p_limit integer)
RETURNS TABLE (o_seq bigint, o_handoff_ref text, o_investigation_id text, o_created_at timestamptz, o_mode text, o_reason text, o_unresolved text, o_target_confirmed boolean, o_target_masked text,
               o_evidence_ref text, o_destination text, o_label text, o_opened_by text, o_opened_at timestamptz, o_verified_at timestamptz, o_waiting boolean)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := COALESCE(public.admin_login_tenant(), public.console_login_tenant());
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
-- (the body is 0209's, with the one line that names the tenant changed)
CREATE OR REPLACE FUNCTION public.handoff_waiting_t() RETURNS bigint
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := COALESCE(public.admin_login_tenant(), public.console_login_tenant());
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff list: this login reads no tenant''s handoffs' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN (SELECT count(*) FROM public.handoff_item h WHERE h.tenant_id = v_tenant AND h.waiting);
END $$;

GRANT EXECUTE ON FUNCTION public.handoff_list_t(boolean, bigint, integer) TO console_read;
GRANT EXECUTE ON FUNCTION public.handoff_waiting_t() TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
