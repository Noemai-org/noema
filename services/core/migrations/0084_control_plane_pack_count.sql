-- 0084: the control plane's read of how many packs its own tenant is bound to (TRU-24 on TRU-22, A1792 (e); REQ-TRU-017, REQ-SEC-004; INV-12; SoT v1.18 §39). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). Number 0084 is in the block the Integration Owner gave the modes slice (0080 to 0089); the later pull request to merge renumbers (A34), and `Migrate` accepts a gap.
--
-- A tenant bound to several packs (A1174, migration 0054) cannot be raised to GOVERNED until a design note says whose evidence counts. The mode store must therefore know the count, and the admin emitter login holds
-- no privilege on tenant_pack_set (only the migrating role writes it, only Trust's login reads it). This is one read of the admin login's own tenant, through one SECURITY DEFINER function owned by record_append,
-- which takes no tenant argument (the tenant is the login's, by admin_login_tenant()), the way capability_mode_tenant_class_t() does. It reads a count and nothing else.

GRANT SELECT ON tenant_pack_set TO record_append;

GRANT CREATE ON SCHEMA public TO record_append;   -- ALTER FUNCTION ... OWNER TO needs it, as in 0082 and 0083; revoked again at the end

CREATE FUNCTION public.capability_mode_pack_count_t() RETURNS integer
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_n integer;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT count(*)::integer INTO v_n FROM public.tenant_pack_set s WHERE s.tenant_id = v_tenant;
  RETURN v_n;
END $$;
ALTER FUNCTION public.capability_mode_pack_count_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_pack_count_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_pack_count_t() TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
