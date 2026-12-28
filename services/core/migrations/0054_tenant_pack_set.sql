-- 0054: the pack set of a tenant (TRU-19, N16; PERD REQ-TRU-016, REQ-TRU-013, REQ-SEC-004, REQ-AUD-001; INV-14, INV-16). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). Number 0054 is a claim (0052 TRU-17, 0053 CON-12); the later PR to merge renumbers (A34); `Migrate` accepts a gap.
--
-- tenant_pack_set: the packs a tenant is bound to, one row per pack_ref (`<vertical>@<version>`), with the SHA-256 of the manifest that was verified when the binding was made. Two packs run in
-- one tenant, so a tenant has several rows; a tenant has at most ONE version of a vertical (the key below), so a vertical never resolves to two packs. The binding is provisioning data: it is
-- written by bind_tenant_pack() only, which only the migrating role may call; no runtime login holds INSERT. `bound_by` is the calling login (session_user), never a parameter. The table is a
-- registry like tenant_login (A920): it carries no row security and no power holds any privilege on it, because the migrating role is NOT a superuser in the deployment (init.sh) and a forced
-- policy that admits a provisioning write for any tenant cannot be bound to a login's tenant. Trust reads its own tenant's rows through tenant_pack_set_of_login(), a SECURITY DEFINER function
-- that takes no tenant argument and filters on the tenant of session_user; no other power may call it. The row is never updated, deleted or truncated, by any role: unbinding or re-binding is a
-- later, decided change.
-- The database holds the hash and the shape; the core checks that every bound pack is verified (trust/packset) and fails the load when one is not.

CREATE TABLE tenant_pack_set (
  tenant_id       text NOT NULL REFERENCES tenant (tenant_id),
  pack_ref        text NOT NULL CHECK (pack_ref ~ '^[a-z][a-z0-9_]*@[1-9][0-9]{0,8}$'),
  vertical        text NOT NULL GENERATED ALWAYS AS (split_part(pack_ref, '@', 1)) STORED,
  manifest_sha256 text NOT NULL CHECK (manifest_sha256 ~ '^sha256:[0-9a-f]{64}$'),
  bound_by        text NOT NULL CHECK (bound_by <> ''),
  bound_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT tenant_pack_set_pkey PRIMARY KEY (tenant_id, pack_ref),
  CONSTRAINT tenant_pack_set_one_version_per_vertical UNIQUE (tenant_id, vertical)
);

CREATE TRIGGER tenant_pack_set_immutable BEFORE UPDATE OR DELETE ON tenant_pack_set FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER tenant_pack_set_no_truncate BEFORE TRUNCATE ON tenant_pack_set FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON tenant_pack_set FROM PUBLIC;   -- nobody but the owner holds any privilege: the two functions below are the only paths in and out

CREATE FUNCTION bind_tenant_pack(p_tenant text, p_pack_ref text, p_manifest_sha256 text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  INSERT INTO public.tenant_pack_set (tenant_id, pack_ref, manifest_sha256, bound_by) VALUES (p_tenant, p_pack_ref, p_manifest_sha256, session_user);
END $$;
REVOKE ALL ON FUNCTION bind_tenant_pack(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bind_tenant_pack(text, text, text) TO CURRENT_USER;

-- Trust reads the set of its own tenant: the tenant is the login's, by session_user (as decision_login_tenant() reads it), never an argument. A session with no tenant mapping reads nothing.
CREATE FUNCTION tenant_pack_set_of_login() RETURNS TABLE (pack_ref text, manifest_sha256 text, bound_by text, bound_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.pack_ref, s.manifest_sha256, s.bound_by, s.bound_at FROM public.tenant_pack_set s WHERE s.tenant_id = public.decision_login_tenant() ORDER BY s.pack_ref
$$;
REVOKE ALL ON FUNCTION tenant_pack_set_of_login() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION tenant_pack_set_of_login() TO trust_rw;
