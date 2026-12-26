-- 0221 (renumbered from the placeholder 0103, A2237; the number is a claim): what the console's capabilities screen reads (UI-08 slice 2; REQ-UI-003, REQ-SEC-004, REQ-AUD-001; INV-12, INV-25; A1901 item 3, A2028; docs/design/operator-console.md sections 4 and 8).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). PLACEHOLDER NUMBER: the next free number at the time of writing; the later pull request to merge
-- renumbers (A34, A2008), and `Migrate` accepts a gap.
--
-- Two functions, both for console_read only, both of the login's OWN tenant (console_login_tenant(), migration 0100) and neither takes a tenant:
--   * console_capability_settings_t(p_per_capability)  the versions of each capability's default setting, newest first, at most p_per_capability for each capability (the bound is the enterprise's page
--                              size, a setting of the console with no default). Read-only: a version is never edited or removed (0080).
--   * console_capability_pending_t(p_capability)  what a change would touch: the approvals waiting for a capability (a request not answered, not expired and not superseded) and the grants
--                              unspent (issued, not expired, bound to the capability), as counts.
-- They are SECURITY DEFINER functions owned by record_append, which already owns the writers of these tables' neighbours; the owner is given column-listed SELECT and one tenant-bound policy for
-- the console's login on each table the two functions read. console_read itself gains no privilege on any table and no EXECUTE on any other function (the matrix of platform/db/console_read_test.go).

GRANT CREATE ON SCHEMA public TO record_append;

-- capability_mode_config: record_append already holds SELECT (0080); one more policy lets it read the console login's own tenant.
CREATE POLICY capability_mode_config_console_read ON public.capability_mode_config FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

GRANT SELECT (tenant_id, confirmation_request_id, capability_id, expires_at, supersedes_request_id) ON public.confirmation_request TO record_append;
CREATE POLICY confirmation_request_console_read ON public.confirmation_request FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, confirmation_request_id) ON public.confirmation_answer TO record_append;
CREATE POLICY confirmation_answer_console_read ON public.confirmation_answer FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, grant_id, status, expires_at) ON public.decision_grant TO record_append;
CREATE POLICY decision_grant_console_read ON public.decision_grant FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, grant_id, capability_id) ON public.grant_mode_binding TO record_append;
CREATE POLICY grant_mode_binding_console_read ON public.grant_mode_binding FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

CREATE FUNCTION public.console_capability_settings_t(p_per_capability integer)
RETURNS TABLE (o_capability text, o_version bigint, o_read_enabled boolean, o_write_mode text, o_not_before timestamptz, o_not_after timestamptz, o_changed_by text, o_changed_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_per_capability IS NULL OR p_per_capability < 1 OR p_per_capability > 100000 THEN
    RAISE EXCEPTION 'console: the bound is a whole number from 1 to 100000' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY
    SELECT r.capability_id, r.config_version, r.read_enabled, r.write_mode, r.not_before, r.not_after, r.changed_by, r.changed_at
      FROM (SELECT c.*, row_number() OVER (PARTITION BY c.capability_id ORDER BY c.config_version DESC) AS rn
              FROM public.capability_mode_config c WHERE c.tenant_id = v_tenant AND c.segment = '') r
     WHERE r.rn <= p_per_capability
     ORDER BY r.capability_id, r.config_version DESC;
END $$;
ALTER FUNCTION public.console_capability_settings_t(integer) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_capability_settings_t(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_capability_settings_t(integer) TO console_read;

CREATE FUNCTION public.console_capability_pending_t(p_capability text) RETURNS TABLE (o_approvals bigint, o_grants bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_capability IS NULL OR p_capability !~ '^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$' THEN
    RAISE EXCEPTION 'console: the capability is not a pack capability ID' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY SELECT
    (SELECT count(*) FROM public.confirmation_request q
      WHERE q.tenant_id = v_tenant AND q.capability_id = p_capability AND q.expires_at > now()
        AND NOT EXISTS (SELECT 1 FROM public.confirmation_answer a WHERE a.tenant_id = q.tenant_id AND a.confirmation_request_id = q.confirmation_request_id)
        AND NOT EXISTS (SELECT 1 FROM public.confirmation_request n WHERE n.tenant_id = q.tenant_id AND n.supersedes_request_id = q.confirmation_request_id)),
    (SELECT count(*) FROM public.decision_grant g JOIN public.grant_mode_binding b ON b.tenant_id = g.tenant_id AND b.grant_id = g.grant_id
      WHERE g.tenant_id = v_tenant AND b.capability_id = p_capability AND g.status = 'ISSUED' AND g.expires_at > now());
END $$;
ALTER FUNCTION public.console_capability_pending_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_capability_pending_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_capability_pending_t(text) TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
