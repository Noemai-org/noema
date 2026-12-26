-- 0210: the control plane's read of WHICH packs its own tenant is bound to (EXE-18, A2116; REQ-TRU-017, REQ-TRU-016, REQ-SEC-004; INV-12, INV-16). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). The later pull request to merge renumbers (A34, A2123).
--
-- GOVERNED rests on the evidence of the one pack of the tenant's set that declares the capability (A2116), so the mode store must know the packs and not only how many there are (0204, whose count has no caller any
-- more and stays, because noema#1790 carries the same file). The manifest hash is read with the ref: the caller uses only a pack it verified against that very manifest (INV-16).
--
-- The function takes no tenant argument: the tenant is the login's (INV-12). As the one of 0204 it is OWNED BY THE MIGRATING ROLE, and no role is granted any privilege on tenant_pack_set.

CREATE FUNCTION public.capability_mode_pack_set_t() RETURNS TABLE (o_pack_ref text, o_manifest_sha256 text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY SELECT s.pack_ref, s.manifest_sha256 FROM public.tenant_pack_set s WHERE s.tenant_id = v_tenant ORDER BY s.pack_ref;
END $$;
REVOKE ALL ON FUNCTION public.capability_mode_pack_set_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_pack_set_t() TO record_emitter;
