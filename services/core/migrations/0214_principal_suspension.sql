-- 0214 (renumbered from the placeholder 0100, A2237): the suspension of a principal inside Noema, and Trust's reads of a tenant's class (TRU-24, A1787; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12, INV-17; SoT v1.18 §39 approval invariants (b) and (d)).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0100 is in the "everything else" block the Integration Owner gave (0100 and up); the later
-- pull request to merge renumbers (A34), and `Migrate` accepts a gap.
--
-- principal_suspension: one row for each principal an operator has suspended, keyed by (tenant, principal). The real standing source asks the enterprise's identity provider whether a principal is in
-- force, and Noema adds one action of its own: an operator suspends a principal immediately, with no second approver. A suspended principal is never shown in force, whatever the identity provider says.
-- Insert-only, like the Record: no row is edited, deleted or truncated by any role, so a suspension is not undone by an UPDATE; a restore is a separate decision that is not built (status/TRU-24.md).
-- Written by principal_suspend_t(), a SECURITY DEFINER function owned by record_append that only a tenant's admin emitter login may call (migration 0042); the tenant, the suspending login and the time are the database's, never arguments (TRU-25, A1836).
-- Read by Trust through principal_suspended_of_login(), whose tenant is the Trust login's (decision_login_tenant()), never an argument.
--
-- tenant_class_of_login(): the class (REAL or SYNTHETIC, migration 0083) of the Trust login's own tenant, REAL when there is no row. The core reads it to choose which standing source answers for a tenant
-- and to refuse to start with a real tenant in ASSISTED or GOVERNED and no real source (A1787). capability_mode_write_modes_of_login(): how many capabilities of the Trust login's tenant have ASSISTED
-- or GOVERNED as their newest setting (the window is not read: a setting that could become active counts).

CREATE TABLE principal_suspension (
  tenant_id    text NOT NULL REFERENCES tenant (tenant_id),
  principal_id text NOT NULL CHECK (principal_id ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),   -- the one principal id format (platform/principalid, migrations 0101 and 0102): the Record's actor id grammar
  suspended_by text NOT NULL CHECK (suspended_by <> ''),   -- the login that suspended (session_user), never a caller's word; the operator is in the Record event
  suspended_at timestamptz NOT NULL,
  -- the primary key is the one index of the one query path (is this principal suspended?) and enforces one suspension for each principal
  CONSTRAINT principal_suspension_pkey PRIMARY KEY (tenant_id, principal_id)
);

CREATE TRIGGER principal_suspension_immutable BEFORE UPDATE OR DELETE ON principal_suspension FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER principal_suspension_no_truncate BEFORE TRUNCATE ON principal_suspension FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON principal_suspension FROM PUBLIC;
GRANT SELECT, INSERT ON principal_suspension TO record_append;   -- the owner of the functions below; the policies admit it for one tenant's login only

ALTER TABLE principal_suspension ENABLE ROW LEVEL SECURITY;
CREATE POLICY principal_suspension_control_plane_read ON principal_suspension FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY principal_suspension_control_plane_write ON principal_suspension FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
CREATE POLICY principal_suspension_trust_read ON principal_suspension FOR SELECT TO record_append USING (tenant_id = public.decision_login_tenant());
ALTER TABLE principal_suspension FORCE ROW LEVEL SECURITY;

GRANT SELECT ON tenant_class TO record_append;
GRANT SELECT ON capability_mode_config TO record_append;
CREATE POLICY capability_mode_config_trust_count ON capability_mode_config FOR SELECT TO record_append USING (tenant_id = public.decision_login_tenant());   -- for the one counting function below

GRANT CREATE ON SCHEMA public TO record_append;

-- The one way in: it takes the principal and nothing else. WHO suspended and WHEN are the database's: suspended_by is the login (session_user) and suspended_at is now(), as the kill switch's control-plane
-- function takes its tenant from the login and nothing from the caller (0042), so a caller cannot forge either (TRU-25, A1836). The operator the verified token names is in the Record event the caller appends
-- in the same transaction, not in this row. It returns whether this call suspended the principal (false when it already was; the row is kept as the first operator made it) and the time on the row.
-- A login that is not a tenant's admin emitter login is refused inside (42501).
CREATE FUNCTION public.principal_suspend_t(p_principal text) RETURNS TABLE (o_newly boolean, o_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_rows bigint; v_at timestamptz;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'suspension: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_principal IS NULL THEN
    RAISE EXCEPTION 'suspension: the principal is needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  INSERT INTO public.principal_suspension (tenant_id, principal_id, suspended_by, suspended_at) VALUES (v_tenant, p_principal, session_user::text, now()) ON CONFLICT (tenant_id, principal_id) DO NOTHING;
  GET DIAGNOSTICS v_rows = ROW_COUNT;
  SELECT s.suspended_at INTO v_at FROM public.principal_suspension s WHERE s.tenant_id = v_tenant AND s.principal_id = p_principal;
  RETURN QUERY SELECT v_rows = 1, v_at;
END $$;
ALTER FUNCTION public.principal_suspend_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.principal_suspend_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.principal_suspend_t(text) TO record_emitter;

-- Trust's read: is this principal suspended in the Trust login's own tenant. A login that is not a tenant's Trust login reads nothing and is refused (42501).
CREATE FUNCTION public.principal_suspended_of_login(p_principal text) RETURNS boolean
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.decision_login_tenant(); v_found boolean;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'suspension: this login is not a tenant''s Trust login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT true INTO v_found FROM public.principal_suspension s WHERE s.tenant_id = v_tenant AND s.principal_id = p_principal;
  RETURN COALESCE(v_found, false);
END $$;
ALTER FUNCTION public.principal_suspended_of_login(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.principal_suspended_of_login(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.principal_suspended_of_login(text) TO trust_rw;

CREATE FUNCTION public.tenant_class_of_login() RETURNS text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.decision_login_tenant(); v_class text;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'tenant class: this login is not a tenant''s Trust login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT c.class INTO v_class FROM public.tenant_class c WHERE c.tenant_id = v_tenant;
  RETURN COALESCE(v_class, 'REAL');
END $$;
ALTER FUNCTION public.tenant_class_of_login() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.tenant_class_of_login() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.tenant_class_of_login() TO trust_rw;

CREATE FUNCTION public.capability_mode_write_modes_of_login() RETURNS integer
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.decision_login_tenant(); v_n integer;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s Trust login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT count(*)::integer INTO v_n FROM (
    SELECT DISTINCT ON (c.capability_id, c.segment) c.write_mode FROM public.capability_mode_config c WHERE c.tenant_id = v_tenant ORDER BY c.capability_id, c.segment, c.config_version DESC
  ) latest WHERE latest.write_mode IN ('ASSISTED', 'GOVERNED');
  RETURN v_n;
END $$;
ALTER FUNCTION public.capability_mode_write_modes_of_login() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_write_modes_of_login() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_write_modes_of_login() TO trust_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;
