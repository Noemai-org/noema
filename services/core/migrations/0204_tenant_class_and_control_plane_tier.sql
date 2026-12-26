-- 0204 (renumbered from the placeholder 0083, A2237): the class of a tenant (real or synthetic) as provisioning data, and the control plane's read of a connector's qualification tier (TRU-22, P1; REQ-TRU-017, REQ-SEC-004, REQ-EXE-010; INV-12, INV-34;
-- SoT v1.18 §39 "No silent downgrade"; docs/design/operator-role.md section 9, item 4). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0083 is in the
-- block the Integration Owner gave the modes slice (0080 to 0089); the later pull request to merge renumbers (A34), and `Migrate` accepts a gap.
--
-- tenant_class: whether a tenant is REAL or SYNTHETIC. GOVERNED on a real tenant needs the committed capability evidence record (the only route), and a synthetic tenant needs neither, so the class decides
-- whether that rule applies. It must therefore be a thing the operator CANNOT set: it is written by tenant_class_set() only, which only the migrating role may call (the way bind_tenant_pack is, migration
-- 0054), and no runtime login holds a privilege on the table. A tenant with no row is REAL (the safer reading); a row is never edited, deleted or truncated by any role. The table is a registry like
-- tenant_pack_set (A920): it carries no row security, because the migrating role is NOT a superuser in the deployment and a forced policy that admits a provisioning write for any tenant cannot be bound to a
-- login's tenant. The control plane reads its own tenant's row through capability_mode_tenant_class_t(), which takes no tenant argument.
--
-- capability_mode_tier_t: the control plane's admin login holds no privilege on connector_qualification (migration 0050), and the mode store needs the tier a connector command is qualified at, to say which cap
-- held an operator's request down. This is a read of its own tenant's newest row, through one SECURITY DEFINER function, owned by record_append, with a SELECT policy bound to the admin login's tenant. It reads the
-- stored column, unverified, as the grant path does (modegate.PackCaps); Execution verifies the signed record at dispatch and is the authority (INV-34).

CREATE TABLE tenant_class (
  tenant_id text PRIMARY KEY REFERENCES tenant (tenant_id),
  class     text NOT NULL CHECK (class IN ('REAL', 'SYNTHETIC')),
  set_by    text NOT NULL CHECK (set_by <> ''),
  set_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER tenant_class_immutable BEFORE UPDATE OR DELETE ON tenant_class FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER tenant_class_no_truncate BEFORE TRUNCATE ON tenant_class FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON tenant_class FROM PUBLIC;
GRANT SELECT ON tenant_class TO record_append;   -- the owner of the one reader below; no other role holds a privilege

CREATE FUNCTION tenant_class_set(p_tenant text, p_class text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  INSERT INTO public.tenant_class (tenant_id, class, set_by) VALUES (p_tenant, p_class, session_user);
END $$;
REVOKE ALL ON FUNCTION tenant_class_set(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION tenant_class_set(text, text) TO CURRENT_USER;

GRANT CREATE ON SCHEMA public TO record_append;

-- The class of the admin login's own tenant, or REAL when there is no row. A login that is not a tenant's admin emitter login is refused (42501).
CREATE FUNCTION public.capability_mode_tenant_class_t() RETURNS text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_class text;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT c.class INTO v_class FROM public.tenant_class c WHERE c.tenant_id = v_tenant;
  RETURN COALESCE(v_class, 'REAL');
END $$;
ALTER FUNCTION public.capability_mode_tenant_class_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_tenant_class_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_tenant_class_t() TO record_emitter;

GRANT SELECT ON connector_qualification TO record_append;
CREATE POLICY connector_qualification_control_plane_read ON connector_qualification FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());

-- The newest qualification of one connector command of the admin login's own tenant: no row when there is none.
CREATE FUNCTION public.capability_mode_tier_t(p_connector text, p_command text) RETURNS TABLE (o_tier text, o_valid_until timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY SELECT q.tier, q.valid_until FROM public.connector_qualification q
    WHERE q.tenant_id = v_tenant AND q.connector_id = p_connector AND q.command = p_command ORDER BY q.qualified_at DESC LIMIT 1;
END $$;
ALTER FUNCTION public.capability_mode_tier_t(text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_tier_t(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_tier_t(text, text) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
