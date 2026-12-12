-- 0065: the tenant's locale on the pack set (TRU-19, A1174; PERD REQ-TRU-016, REQ-CTX; INV-16). Forward-only: never edited after merge. No CREATE ROLE here. Number 0065 is a claim; the later PR to
-- merge renumbers (A34); `Migrate` accepts a gap.
--
-- A tenant has one locale. It is a language code (two or three lower-case letters and an optional upper-case region: `yo`, `en-NG`) and it rides on the tenant's binding rows, written by
-- bind_tenant_pack() only, in the same call that binds the pack, and there is no binding without one (A1212): the three-argument form of 0054 is dropped below (this file is not merged, so no earlier reader of it exists). The core checks it against the locales the bound pack declares when the set is resolved (trust/packset). Rows bound by 0054's form before this file carry no locale (the column is NULL); the core refuses a
-- tenant whose bindings carry a locale on some rows and not on others, and the function below refuses a locale for a tenant whose earlier rows carry none or another.
-- The table stays insert-only: ADD COLUMN touches no row, so the immutability triggers do not fire.

ALTER TABLE tenant_pack_set ADD COLUMN locale text CONSTRAINT tenant_pack_set_locale_form CHECK (locale ~ '^[a-z]{2,3}(-[A-Z]{2})?$');

-- The four-argument form: the function refuses a locale that differs from the one the tenant's earlier rows carry (a tenant has one), and a malformed one by the CHECK above. The advisory lock
-- serialises two provisioners binding one tenant. bound_by is still the calling login, never a parameter.
CREATE FUNCTION bind_tenant_pack(p_tenant text, p_pack_ref text, p_manifest_sha256 text, p_locale text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF p_locale IS NULL OR p_locale = '' THEN
    RAISE EXCEPTION 'tenant_pack_set: a binding carries the tenant''s locale' USING ERRCODE = 'check_violation';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('tenant_pack_set:' || p_tenant, 0));
  IF EXISTS (SELECT 1 FROM public.tenant_pack_set s WHERE s.tenant_id = p_tenant AND s.locale IS DISTINCT FROM p_locale) THEN
    RAISE EXCEPTION 'tenant_pack_set: the tenant is bound with another locale' USING ERRCODE = 'check_violation';
  END IF;
  INSERT INTO public.tenant_pack_set (tenant_id, pack_ref, manifest_sha256, locale, bound_by) VALUES (p_tenant, p_pack_ref, p_manifest_sha256, p_locale, session_user);
END $$;
REVOKE ALL ON FUNCTION bind_tenant_pack(text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bind_tenant_pack(text, text, text, text) TO CURRENT_USER;
-- The three-argument form of 0054 binds with no locale: it goes (A1212), so the four-argument form is the only way in.
DROP FUNCTION bind_tenant_pack(text, text, text);

-- Trust reads its own tenant's rows, now with the locale. The return type changes, so the function is dropped and made again; its grant is the same.
DROP FUNCTION tenant_pack_set_of_login();
CREATE FUNCTION tenant_pack_set_of_login() RETURNS TABLE (pack_ref text, manifest_sha256 text, bound_by text, bound_at timestamptz, locale text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.pack_ref, s.manifest_sha256, s.bound_by, s.bound_at, s.locale FROM public.tenant_pack_set s WHERE s.tenant_id = public.decision_login_tenant() ORDER BY s.pack_ref
$$;
REVOKE ALL ON FUNCTION tenant_pack_set_of_login() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION tenant_pack_set_of_login() TO trust_rw;
