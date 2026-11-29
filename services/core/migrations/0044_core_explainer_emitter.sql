-- 0044: the core-explainer emitter (A787; DEC-2026-11-29-architect-rulings-a784-a793; Tier 1). Forward-only.
--
-- The explainer appends EXPLANATION_RENDERED and EXPLANATION_BLOCKED to the Record as its own identity, provisioned like core-evidence (A536 two-holder design, at most two ACTIVE keys).
-- Two things stood in the way, and this migration changes only them:
--   1. noema_sig.signing_identity (0013) is the closed list of identities that hold a Record signing key. core-explainer joins it, so key_register accepts a key of that identity and the
--      signature check of record_insert_t accepts an event signed under it. Nothing else about the function changes: same owner, same grants.
--   2. provision_emitter_login (0011) is the one way a login is bound to an emitter that is not a power, with a closed list that must equal the RUNTIME non-power actors of
--      record/chain/actors.json. core-explainer joins that list, so its per-tenant login is bound with power record_emitter and emitter core-explainer, as admin's is (0042). It is not a power:
--      it has no CASE branch in record_insert_t and is written only by a login the mapping binds to it.
-- No existing row changes. A login of another emitter still cannot write as core-explainer, and core-explainer's login cannot write as another emitter (record_insert_t binds written_by to the login's
-- emitter). The key and the login are provisioned by IL from the names in record/chain/README.md; no key or DSN is in this repository.

CREATE OR REPLACE FUNCTION noema_sig.signing_identity(p_identity text) RETURNS boolean
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$
  SELECT p_identity IN ('core-execution', 'core-outcome', 'core-trust', 'core-evidence', 'core-explainer', 'core-workflows', 'core-edge', 'core-record', 'admin')
$$;

GRANT CREATE ON SCHEMA public TO record_append;

DROP FUNCTION provision_emitter_login(text, text, text);

CREATE FUNCTION provision_emitter_login(p_login text, p_tenant text, p_emitter text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles r WHERE r.rolname = p_login AND r.rolcanlogin) THEN
    RAISE EXCEPTION 'provision: % is not a login role: create it in deploy/compose/postgres/init.sh first', p_login;
  END IF;
  IF NOT pg_has_role(p_login, 'record_emitter', 'MEMBER') THEN
    RAISE EXCEPTION 'provision: % is not a member of record_emitter', p_login;
  END IF;
  -- Nothing but record_emitter (Codex review of noema#181): the login is a direct member of that role and of no other role at all (no power,
  -- read or verify group, no predefined role such as pg_read_all_data, no role made later), record_emitter belongs to no role, and the
  -- login has no privileged attribute. A fixed list of forbidden groups would miss any role not on it.
  IF EXISTS (SELECT 1 FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.roleid JOIN pg_roles u ON u.oid = m.member
             WHERE u.rolname = p_login AND r.rolname <> 'record_emitter') THEN
    RAISE EXCEPTION 'provision: % is a member of a role other than record_emitter; an emitter login is a member of record_emitter only', p_login;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_auth_members m JOIN pg_roles u ON u.oid = m.member WHERE u.rolname = 'record_emitter') THEN
    RAISE EXCEPTION 'provision: record_emitter is a member of another role';
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles r WHERE r.rolname = p_login AND (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)) THEN
    RAISE EXCEPTION 'provision: % has a privileged attribute', p_login;
  END IF;
  IF p_emitter !~ '^[a-z][a-z0-9-]*$' THEN
    RAISE EXCEPTION 'provision: % is not the shape of an emitter', p_emitter;
  END IF;
  IF p_emitter IN ('core-trust', 'core-execution', 'core-outcome', 'core-evidence', 'core-workflows') THEN
    RAISE EXCEPTION 'provision: % is the identity of a power; it is written by that power''s own logins', p_emitter;
  END IF;
  -- Must equal the RUNTIME-scope, non-power actors of record/chain/actors.json (a test enforces it).
  IF p_emitter NOT IN ('core-edge', 'core-record', 'model-service', 'admin', 'mock-ledger', 'mock-switch', 'mock-destination', 'mock-customer', 'mock-policy', 'mock-case', 'mock-clock', 'core-explainer') THEN
    RAISE EXCEPTION 'provision: % is not a runtime emitter', p_emitter;
  END IF;
  INSERT INTO public.tenant_login (login_role, power, tenant_id, emitter) VALUES (p_login, 'record_emitter', p_tenant, p_emitter);
END $$;
ALTER FUNCTION provision_emitter_login(text, text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION provision_emitter_login(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION provision_emitter_login(text, text, text) TO CURRENT_USER;

REVOKE CREATE ON SCHEMA public FROM record_append;
