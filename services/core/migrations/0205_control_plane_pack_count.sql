-- 0205 (renumbered from the placeholder 0084, A2237): the control plane's read of how many packs its own tenant is bound to (TRU-24 on TRU-22, A1792 (e); REQ-TRU-017, REQ-SEC-004; INV-12; SoT v1.18 §39). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). Number 0084 is in the block the Integration Owner gave the modes slice (0080 to 0089); the later pull request to merge renumbers (A34), and `Migrate` accepts a gap.
--
-- A tenant bound to several packs (A1174, migration 0054) cannot be raised to GOVERNED until a design note says whose evidence counts. The mode store must therefore know the count, and the admin emitter login holds
-- no privilege on tenant_pack_set (only the migrating role writes it, only Trust's login reads it). This is one read of the admin login's own tenant, through one SECURITY DEFINER function, which takes no tenant
-- argument (the tenant is the login's, by admin_login_tenant()), the way capability_mode_tenant_class_t() does. It reads a count and nothing else.
--
-- The function is OWNED BY THE MIGRATING ROLE, as tenant_pack_set_of_login() of 0054 is, and no role is granted any privilege on tenant_pack_set: the permanent matrix of tenant_pack_set_test.go (no power login
-- and not record_append holds a privilege on the table) is unchanged. An earlier head of this file granted SELECT to record_append and made it the owner, which widened the writer role; that was wrong and is gone.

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
REVOKE ALL ON FUNCTION public.capability_mode_pack_count_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_pack_count_t() TO record_emitter;
