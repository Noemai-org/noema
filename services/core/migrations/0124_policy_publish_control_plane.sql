-- 0124: only the operations path publishes a policy (SEC-04; REQ-SEC-006, REQ-OPS-003, REQ-TRU-005; BD-05, INV-09, INV-12; ADV-14; A1963, OD-P-262). Forward-only: never edited after merge.
-- No CREATE ROLE (TestNoMigrationAfter0001CreatesARole).
--
-- Migration 0015 let the tenant's Trust login insert a publication. The core holds that login in its runtime process, so the process that decides under a policy could also publish one. This
-- migration takes the right away and gives it, through one function, to the login that already holds the control plane's other operations (0042, 0055): the tenant's admin emitter login.
--
--   policy_publish_t(tenant, policy_id, version, document_hash)   records one publication and returns the publisher, the login that connected (session_user, which a caller cannot change;
--                             A474). SECURITY DEFINER, owned by record_append, EXECUTE for record_emitter alone; a login that is not the admin login of the tenant named is refused inside (42501).
--   policy_active_t(policy_id)   the active version of the calling admin login's own tenant and its document hash, or no row: what the publish command reads to tell "already published" from a
--                             refusal. The same owner, the same EXECUTE and the same refusal.
--   policy_publication_guard  the writer must now be the tenant's admin emitter login, not a Trust login. The version rule, the lock and the hash checks of 0015 and 0035 are unchanged.
--
-- The Trust and Execution logins keep reading their own tenant's versions. A publication made before this migration stays as it is: the table is insert-only.

REVOKE INSERT ON public.policy_publication FROM trust_rw;
DROP POLICY policy_publication_write ON public.policy_publication;
-- 0024 kept EXECUTE for trust_rw because the inserting role evaluates the CHECK that calls the function; the inserting role is now record_append.
REVOKE EXECUTE ON FUNCTION public.policy_version_key(text) FROM trust_rw;
GRANT EXECUTE ON FUNCTION public.policy_version_key(text) TO record_append;

GRANT SELECT, INSERT ON public.policy_publication TO record_append;
CREATE POLICY policy_publication_read_control ON public.policy_publication FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY policy_publication_insert_control ON public.policy_publication FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());

CREATE OR REPLACE FUNCTION public.policy_publication_guard() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE newest integer[];
BEGIN
  -- the writer is the tenant's admin emitter login, by session_user (A1963); a Trust login is refused whatever it is granted
  IF NOT EXISTS (SELECT 1 FROM public.tenant_login l
                 WHERE l.login_role = session_user::text AND l.power = 'record_emitter' AND l.emitter = 'admin' AND l.tenant_id = NEW.tenant_id) THEN
    RAISE EXCEPTION 'policy_publication: this login may not publish for tenant %', NEW.tenant_id USING ERRCODE = 'insufficient_privilege';
  END IF;
  -- serialise the publications of one policy so that "higher than the active one" is decided on a stable view
  PERFORM pg_advisory_xact_lock(hashtextextended(NEW.tenant_id || '/' || NEW.policy_id, 0));
  SELECT max(p.version_key) INTO newest FROM public.policy_publication p WHERE p.tenant_id = NEW.tenant_id AND p.policy_id = NEW.policy_id;
  IF newest IS NOT NULL AND NEW.version_key <= newest THEN
    RAISE EXCEPTION 'policy_publication: version % of % is not higher than the active one', NEW.version, NEW.policy_id USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.policy_publication_guard() FROM PUBLIC;

GRANT CREATE ON SCHEMA public TO record_append;

CREATE FUNCTION public.policy_publish_t(p_tenant text, p_policy_id text, p_version text, p_document_hash text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL OR p_tenant IS DISTINCT FROM v_tenant THEN
    RAISE EXCEPTION 'policy publish: this login is not the control-plane admin login of the tenant' USING ERRCODE = 'insufficient_privilege';
  END IF;
  INSERT INTO public.policy_publication (tenant_id, policy_id, version, version_key, published_by, document_hash)
  VALUES (v_tenant, p_policy_id, p_version, public.policy_version_key(p_version), session_user::text, p_document_hash);
  RETURN session_user::text;
END $$;
ALTER FUNCTION public.policy_publish_t(text, text, text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.policy_publish_t(text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.policy_publish_t(text, text, text, text) TO record_emitter;

CREATE FUNCTION public.policy_active_t(p_policy_id text) RETURNS TABLE (version text, document_hash text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'policy active: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY SELECT p.version, p.document_hash FROM public.policy_publication p
    WHERE p.tenant_id = v_tenant AND p.policy_id = p_policy_id ORDER BY p.version_key DESC LIMIT 1;
END $$;
ALTER FUNCTION public.policy_active_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.policy_active_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.policy_active_t(text) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
