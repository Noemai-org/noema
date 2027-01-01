-- 0245 (the number is a claim, taken at merge, A2237: the later pull request to merge renumbers; `Migrate` accepts a gap): the person origin's store (PGE-02; REQ-PGE-003, REQ-SEC-004,
-- REQ-AUD-001; INV-03, INV-12; design v3.4 8.3A to 8.3C). Forward-only: never edited after merge. No CREATE ROLE and no new login: the store is written only by the edge's OWN emitter login
-- (record_emitter bound to core-edge, migration 0011), the login that already appends CONNECTION_CHANGED (record-event.v4 minor 4.20), so the invitation's use, the key's binding, the
-- connection and the Record event share one transaction of one login and happen together or not at all (8.3C.3). Nothing is granted to a power; no other emitter can use a function here.
--
--   connection_invitation  an invitation, found by the digest of its handle (the handle is never stored): open or bound, issued, consumed or revoked, with its mismatch count.
--   pending_consent        a consent between the page and the yes: one use (taken_at), with a lifetime, for the person's sign-in subject.
--   agent_connection       a connection: person, state, always-ask, version, grants, exclusions, expiry, and the key it is bound to.
--   agent_key_binding      a key's binding to a person in a tenant.
--   agent_key_claim        a key thumbprint, once, across every tenant and nothing else (no tenant column): a key bound anywhere cannot be bound again, and another tenant reads it as bound with no name (8.3C.5).
--
-- Every tenant table forces row security with a policy bound to edge_login_tenant(); record_append, the owner of the functions, is the only role with a table privilege; the functions take no
-- tenant and never trust one: the tenant is the login's own. Each refuses any login that is not the edge's with insufficient_privilege.

GRANT CREATE ON SCHEMA public TO record_append;

CREATE FUNCTION public.edge_login_tenant() RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT l.tenant_id FROM public.tenant_login l WHERE l.login_role = session_user::text AND l.power = 'record_emitter' AND l.emitter = 'core-edge'
$$;
ALTER FUNCTION public.edge_login_tenant() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.edge_login_tenant() FROM PUBLIC;

CREATE TABLE public.connection_invitation (
  tenant_id      text NOT NULL REFERENCES public.tenant (tenant_id),
  invitation_ref text NOT NULL,
  digest         text NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
  kind           text NOT NULL CHECK (kind IN ('open', 'bound')),
  person         text NOT NULL DEFAULT '',
  state          text NOT NULL DEFAULT 'issued' CHECK (state IN ('issued', 'consumed', 'revoked')),
  expires_at     timestamptz NOT NULL,
  consumed_by    text NOT NULL DEFAULT '',
  mismatches     integer NOT NULL DEFAULT 0 CHECK (mismatches >= 0),
  created_at     timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT connection_invitation_pkey PRIMARY KEY (tenant_id, invitation_ref),
  CONSTRAINT connection_invitation_digest_key UNIQUE (digest),
  CONSTRAINT connection_invitation_bound_has_person CHECK (kind = 'open' OR person <> '')
);
CREATE TABLE public.pending_consent (
  tenant_id     text NOT NULL REFERENCES public.tenant (tenant_id),
  token_digest  text NOT NULL,
  subject       text NOT NULL,
  consent       jsonb NOT NULL,
  expires_at    timestamptz NOT NULL,
  taken_at      timestamptz,
  CONSTRAINT pending_consent_pkey PRIMARY KEY (tenant_id, token_digest)
);
CREATE TABLE public.agent_connection (
  tenant_id       text NOT NULL REFERENCES public.tenant (tenant_id),
  connection_ref  text NOT NULL,
  person          text NOT NULL,
  state           text NOT NULL CHECK (state IN ('active', 'paused_by_you', 'paused_by_organisation', 'stopped_by_organisation', 'broken_by_key_change', 'held_for_security', 'disconnected')),
  always_ask      boolean NOT NULL DEFAULT false,
  version         integer NOT NULL CHECK (version >= 1),
  grants          jsonb NOT NULL,
  exclude_refs    jsonb NOT NULL DEFAULT '[]'::jsonb,
  expires_at      timestamptz,
  key_thumbprint  text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT agent_connection_pkey PRIMARY KEY (tenant_id, connection_ref)
);
CREATE INDEX agent_connection_person_idx ON public.agent_connection (tenant_id, person);
CREATE TABLE public.agent_key_binding (
  tenant_id       text NOT NULL REFERENCES public.tenant (tenant_id),
  key_thumbprint  text NOT NULL,
  person          text NOT NULL,
  connection_ref  text NOT NULL,
  CONSTRAINT agent_key_binding_pkey PRIMARY KEY (tenant_id, key_thumbprint)
);
CREATE TABLE public.agent_key_claim (
  key_thumbprint text PRIMARY KEY,
  claimed_at     timestamptz NOT NULL DEFAULT now()
);

DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['connection_invitation', 'pending_consent', 'agent_connection', 'agent_key_binding'] LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE public.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('REVOKE ALL ON public.%I FROM PUBLIC', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE ON public.%I TO record_append', t);
    EXECUTE format('CREATE POLICY %I ON public.%I FOR ALL TO record_append USING (tenant_id = public.edge_login_tenant()) WITH CHECK (tenant_id = public.edge_login_tenant())', t || '_edge', t);
  END LOOP;
END $$;
REVOKE ALL ON public.agent_key_claim FROM PUBLIC;
GRANT SELECT, INSERT ON public.agent_key_claim TO record_append;

CREATE FUNCTION public.person_guard() RETURNS text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.edge_login_tenant();
BEGIN
  IF v IS NULL THEN
    RAISE EXCEPTION 'person origin: this login is not a tenant''s edge login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN v;
END $$;
ALTER FUNCTION public.person_guard() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.person_guard() FROM PUBLIC;

CREATE FUNCTION public.person_invitation_issue_t(p_ref text, p_digest text, p_kind text, p_person text, p_expires timestamptz) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  INSERT INTO public.connection_invitation (tenant_id, invitation_ref, digest, kind, person, expires_at) VALUES (v, p_ref, p_digest, p_kind, p_person, p_expires);
END $$;

CREATE FUNCTION public.person_invitation_get_t(p_digest text)
RETURNS TABLE (o_ref text, o_kind text, o_person text, o_state text, o_expires timestamptz, o_consumed_by text, o_mismatches integer)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  RETURN QUERY SELECT i.invitation_ref, i.kind, i.person, i.state, i.expires_at, i.consumed_by, i.mismatches FROM public.connection_invitation i WHERE i.tenant_id = v AND i.digest = p_digest;
END $$;

CREATE FUNCTION public.person_invitation_mismatch_t(p_digest text) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard(); n integer;
BEGIN
  UPDATE public.connection_invitation SET mismatches = mismatches + 1 WHERE tenant_id = v AND digest = p_digest RETURNING mismatches INTO n;
  RETURN COALESCE(n, 0);
END $$;

CREATE FUNCTION public.person_pending_put_t(p_digest text, p_subject text, p_consent jsonb, p_expires timestamptz) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  INSERT INTO public.pending_consent (tenant_id, token_digest, subject, consent, expires_at) VALUES (v, p_digest, p_subject, p_consent, p_expires);
END $$;

CREATE FUNCTION public.person_pending_take_t(p_digest text, p_at timestamptz) RETURNS TABLE (o_found boolean, o_subject text, o_consent jsonb)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard(); r public.pending_consent%ROWTYPE;
BEGIN
  UPDATE public.pending_consent SET taken_at = p_at WHERE tenant_id = v AND token_digest = p_digest AND taken_at IS NULL AND expires_at > p_at RETURNING * INTO r;
  IF NOT FOUND THEN
    RETURN QUERY SELECT false, ''::text, 'null'::jsonb;
  ELSE
    RETURN QUERY SELECT true, r.subject, r.consent;
  END IF;
END $$;

CREATE FUNCTION public.person_key_owner_t(p_key text) RETURNS TABLE (o_found boolean, o_person text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard(); p text;
BEGIN
  SELECT b.person INTO p FROM public.agent_key_binding b WHERE b.tenant_id = v AND b.key_thumbprint = p_key;
  IF FOUND THEN
    RETURN QUERY SELECT true, p;
  ELSIF EXISTS (SELECT 1 FROM public.agent_key_claim c WHERE c.key_thumbprint = p_key) THEN
    RETURN QUERY SELECT true, ''::text; -- bound elsewhere: bound, and nothing about whom or where
  ELSE
    RETURN QUERY SELECT false, ''::text;
  END IF;
END $$;

CREATE FUNCTION public.person_connection_commit_t(p_ref text, p_person text, p_state text, p_always_ask boolean, p_version integer, p_grants jsonb, p_excludes jsonb, p_expires timestamptz,
                                                 p_key text, p_digest text, p_at timestamptz) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  IF p_digest <> '' THEN
    UPDATE public.connection_invitation SET state = 'consumed', consumed_by = p_person
     WHERE tenant_id = v AND digest = p_digest AND state = 'issued' AND expires_at > p_at AND (kind = 'open' OR person = p_person);
    IF NOT FOUND THEN
      RAISE EXCEPTION 'person origin: the invitation cannot be used' USING ERRCODE = 'check_violation';
    END IF;
  END IF;
  INSERT INTO public.agent_key_claim (key_thumbprint, claimed_at) VALUES (p_key, p_at);
  INSERT INTO public.agent_key_binding (tenant_id, key_thumbprint, person, connection_ref) VALUES (v, p_key, p_person, p_ref);
  INSERT INTO public.agent_connection (tenant_id, connection_ref, person, state, always_ask, version, grants, exclude_refs, expires_at, key_thumbprint)
  VALUES (v, p_ref, p_person, p_state, p_always_ask, p_version, p_grants, p_excludes, p_expires, p_key);
END $$;

CREATE FUNCTION public.person_connections_of_t(p_person text)
RETURNS TABLE (o_ref text, o_state text, o_always_ask boolean, o_version integer, o_grants jsonb, o_excludes jsonb, o_expires timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  RETURN QUERY SELECT c.connection_ref, c.state, c.always_ask, c.version, c.grants, c.exclude_refs, c.expires_at FROM public.agent_connection c WHERE c.tenant_id = v AND c.person = p_person ORDER BY c.created_at, c.connection_ref;
END $$;

CREATE FUNCTION public.person_connections_all_t()
RETURNS TABLE (o_ref text, o_person text, o_state text, o_always_ask boolean, o_version integer, o_grants jsonb, o_excludes jsonb, o_expires timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  RETURN QUERY SELECT c.connection_ref, c.person, c.state, c.always_ask, c.version, c.grants, c.exclude_refs, c.expires_at FROM public.agent_connection c WHERE c.tenant_id = v ORDER BY c.created_at, c.connection_ref;
END $$;

CREATE FUNCTION public.person_connection_save_t(p_ref text, p_expected integer, p_state text, p_always_ask boolean, p_grants jsonb, p_excludes jsonb, p_expires timestamptz) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v text := public.person_guard();
BEGIN
  UPDATE public.agent_connection SET state = p_state, always_ask = p_always_ask, grants = p_grants, exclude_refs = p_excludes, expires_at = p_expires, version = version + 1
   WHERE tenant_id = v AND connection_ref = p_ref AND version = p_expected;
  RETURN FOUND;
END $$;

DO $$ DECLARE f text; BEGIN
  FOREACH f IN ARRAY ARRAY['person_invitation_issue_t(text, text, text, text, timestamptz)', 'person_invitation_get_t(text)', 'person_invitation_mismatch_t(text)',
                           'person_pending_put_t(text, text, jsonb, timestamptz)', 'person_pending_take_t(text, timestamptz)', 'person_key_owner_t(text)',
                           'person_connection_commit_t(text, text, text, boolean, integer, jsonb, jsonb, timestamptz, text, text, timestamptz)', 'person_connections_of_t(text)', 'person_connections_all_t()',
                           'person_connection_save_t(text, integer, text, boolean, jsonb, jsonb, timestamptz)'] LOOP
    EXECUTE 'ALTER FUNCTION public.' || f || ' OWNER TO record_append';
    EXECUTE 'REVOKE ALL ON FUNCTION public.' || f || ' FROM PUBLIC';
    EXECUTE 'GRANT EXECUTE ON FUNCTION public.' || f || ' TO record_emitter';
  END LOOP;
END $$;

REVOKE CREATE ON SCHEMA public FROM record_append;
