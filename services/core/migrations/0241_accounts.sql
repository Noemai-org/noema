-- 0241: the accounts service's tables and the only functions that touch them (ACC-01 slice 3; REQ-ACC-001, REQ-ACC-002, REQ-SEC-004; INV-12; design v3.2 sections 6, 12B and 13;
-- OD-P-402, approved for a draft build by the Architect on 1 Jan 2027). PLACEHOLDER NUMBER: above main's highest at the time of writing (0239); the pull request to merge renumbers (A34, A2008).
-- Forward-only. No CREATE ROLE here: the login accounts_rw is created in deploy/compose/postgres/init.sh (TestNoMigrationAfter0001CreatesARole).
--
-- What this is. The enterprise's own team signs in with an address before any tenant is known, so the lookup by address is across tenants by design (OD-P-402). Nothing else is.
-- The five tables below carry a tenant_id and are REGISTRY tables in the sense of A920 (tenant_pack_set, tenant_class): no role holds a privilege on them, not even accounts_rw, and
-- SECURITY DEFINER functions alone read and write them. The functions are the isolation: none lists accounts, none takes a tenant to read another's rows, and a lookup by address
-- returns at most the one account that address belongs to. accounts_rw may EXECUTE these functions and nothing else; no power login may execute them, and accounts_rw reaches no
-- Trust, Execution, Outcome or Record table.
--   account            one row per person: the address (stored as typed, compared by its lower-case SHA-256 digest, which is unique), the password hash, the roles, the workspace (tenant).
--   account_session    one row per session: only the SHA-256 of the session token is stored, never the token. Revoked is set, a row is never deleted.
--   account_failure    failed sign-ins, for the lockout window.
--   account_proof_spent  the fresh-sign-in proofs that were used once: the primary key is the single-use rule (E24).
--   account_reset      recovery links: only the token's SHA-256. A decoy row (tenant_id '_decoy', no account) is stored for an address with no verified account, so the request does the
--                      same work either way; it can never be taken.
-- Password hashes, tokens and second-factor secrets are never returned by a list: every function below returns one row for one key.

CREATE TABLE account (
  account_id      text PRIMARY KEY CHECK (account_id ~ '^acc_[0-9A-Za-z]{2,32}$'),
  tenant_id       text NOT NULL REFERENCES tenant (tenant_id),
  email           text NOT NULL CHECK (email <> ''),
  email_digest    bytea NOT NULL UNIQUE CHECK (length(email_digest) = 32),
  password_hash   text NOT NULL CHECK (password_hash <> ''),
  roles           text[] NOT NULL CHECK (cardinality(roles) BETWEEN 1 AND 4 AND roles <@ ARRAY['administrator', 'ops', 'approver', 'audit']),
  verified        boolean NOT NULL,
  second_factor_enrolled boolean NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  password_changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_tenant_idx ON account (tenant_id);

CREATE TABLE account_session (
  session_id   text PRIMARY KEY CHECK (session_id <> ''),
  tenant_id    text NOT NULL REFERENCES tenant (tenant_id),
  account_id   text NOT NULL REFERENCES account (account_id),
  roles        text[] NOT NULL CHECK (cardinality(roles) BETWEEN 1 AND 4),
  origin       text NOT NULL CHECK (origin IN ('console', 'developer', 'website')),
  auth_time    timestamptz NOT NULL,
  expires_at   timestamptz NOT NULL,
  second_factor boolean NOT NULL,
  token_hash   text NOT NULL UNIQUE CHECK (token_hash <> ''),
  revoked      boolean NOT NULL DEFAULT false,
  last_seen    timestamptz NOT NULL
);
CREATE INDEX account_session_account_idx ON account_session (account_id);

CREATE TABLE account_failure (
  failure_id   bigserial PRIMARY KEY,
  tenant_id    text NOT NULL REFERENCES tenant (tenant_id),
  account_id   text NOT NULL REFERENCES account (account_id),
  source_hash  text NOT NULL,
  at           timestamptz NOT NULL
);
CREATE INDEX account_failure_account_source_at_idx ON account_failure (account_id, source_hash, at);

-- The second factor's secret, sealed by the accounts service (AES-256-GCM, R55) before it is written: the database never holds the secret. A row is staged until its first code is
-- confirmed; `confirmed` puts it in force. One row for each account.
CREATE TABLE account_totp (
  account_id    text PRIMARY KEY REFERENCES account (account_id),
  tenant_id     text NOT NULL REFERENCES tenant (tenant_id),
  sealed_secret text NOT NULL CHECK (sealed_secret <> ''),
  key_id        text NOT NULL CHECK (key_id <> ''),
  confirmed     boolean NOT NULL DEFAULT false,
  created_at    timestamptz NOT NULL
);

-- A code is single use: the primary key is the rule, so two uses at once cannot both win.
CREATE TABLE account_totp_used (
  account_id text NOT NULL REFERENCES account (account_id),
  tenant_id  text NOT NULL REFERENCES tenant (tenant_id),
  counter    bigint NOT NULL,
  PRIMARY KEY (account_id, counter)
);

-- The emailed recovery code: only a hash, one row for each account (a newer code replaces the older), and `attempts` counts the wrong tries so that the code is burned at the limit.
CREATE TABLE account_reset_code (
  account_id text PRIMARY KEY REFERENCES account (account_id),
  tenant_id  text NOT NULL REFERENCES tenant (tenant_id),
  code_hash  text NOT NULL CHECK (code_hash <> ''),
  attempts   integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  expires_at timestamptz NOT NULL
);

-- Every roles change: who changed whose roles, from what to what, and when. Append-only for the accounts login, which has no table privilege at all and reaches it only through
-- accounts_set_roles.
CREATE TABLE account_role_audit (
  audit_id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tenant_id         text NOT NULL REFERENCES tenant (tenant_id),
  actor_account_id  text NOT NULL REFERENCES account (account_id),
  target_account_id text NOT NULL REFERENCES account (account_id),
  old_roles         text[] NOT NULL,
  new_roles         text[] NOT NULL,
  at                timestamptz NOT NULL
);
CREATE INDEX account_role_audit_target_idx ON account_role_audit (target_account_id, at);

CREATE TABLE account_proof_spent (
  proof_id     text PRIMARY KEY CHECK (proof_id <> ''),
  spent_at     timestamptz NOT NULL,
  tenant_id    text NOT NULL CHECK (tenant_id <> '')
);

CREATE TABLE account_reset (
  token_hash   text PRIMARY KEY CHECK (token_hash <> ''),
  tenant_id    text NOT NULL CHECK (tenant_id <> ''),
  account_id   text REFERENCES account (account_id),
  expires_at   timestamptz NOT NULL,
  CONSTRAINT account_reset_decoy_is_exactly_the_one_without_an_account CHECK ((account_id IS NULL) = (tenant_id = '_decoy'))
);

CREATE TABLE account_invite (
  token_hash   text PRIMARY KEY CHECK (token_hash <> ''),
  tenant_id    text NOT NULL REFERENCES tenant (tenant_id),
  email        text NOT NULL CHECK (email <> ''),
  roles        text[] NOT NULL CHECK (cardinality(roles) BETWEEN 1 AND 4 AND roles <@ ARRAY['administrator', 'ops', 'approver', 'audit']),
  expires_at   timestamptz NOT NULL
);
CREATE INDEX account_invite_tenant_idx ON account_invite (tenant_id);

REVOKE ALL ON account, account_role_audit, account_reset_code, account_totp, account_totp_used, account_session, account_failure, account_proof_spent, account_reset, account_invite FROM PUBLIC;
REVOKE ALL ON SEQUENCE account_failure_failure_id_seq FROM PUBLIC;

-- Functions. Each is SECURITY DEFINER, owned by the migrating role that owns the tables, pins search_path and is executable by accounts_rw alone.
-- The address is compared by digest, lower-cased, and is never returned to another address's caller.

CREATE FUNCTION accounts_by_email(p_email text)
RETURNS TABLE (account_id text, tenant_id text, email text, password_hash text, roles text[], verified boolean, second_factor_enrolled boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT a.account_id, a.tenant_id, a.email, a.password_hash, a.roles, a.verified, a.second_factor_enrolled
    FROM public.account a WHERE a.email_digest = sha256(convert_to(lower(p_email), 'UTF8'))
$$;

CREATE FUNCTION accounts_by_id(p_account_id text)
RETURNS TABLE (account_id text, tenant_id text, email text, password_hash text, roles text[], verified boolean, second_factor_enrolled boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT a.account_id, a.tenant_id, a.email, a.password_hash, a.roles, a.verified, a.second_factor_enrolled
    FROM public.account a WHERE a.account_id = p_account_id
$$;

-- Sign-up. The workspace must exist; an address already in use is refused with a unique violation the caller turns into the same reply as any other refusal.
CREATE FUNCTION accounts_create(p_account_id text, p_tenant text, p_email text, p_password_hash text, p_roles text[], p_verified boolean)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  INSERT INTO public.account (account_id, tenant_id, email, email_digest, password_hash, roles, verified, second_factor_enrolled)
  VALUES (p_account_id, p_tenant, p_email, sha256(convert_to(lower(p_email), 'UTF8')), p_password_hash, p_roles, p_verified, false)
$$;

-- Recovery: the new password, the end of every session and the reset of the failed attempts are one statement's transaction (the function is one transaction), or nothing changes.
CREATE FUNCTION accounts_replace_password(p_account_id text, p_hash text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  UPDATE public.account SET password_hash = p_hash, password_changed_at = now() WHERE account_id = p_account_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'accounts: no such account' USING ERRCODE = 'no_data_found'; END IF;
  UPDATE public.account_session SET revoked = true WHERE account_id = p_account_id;
  DELETE FROM public.account_failure WHERE account_id = p_account_id;
END $$;

CREATE FUNCTION accounts_failure_record(p_account_id text, p_source text, p_at timestamptz)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  INSERT INTO public.account_failure (tenant_id, account_id, source_hash, at) SELECT tenant_id, account_id, p_source, p_at FROM public.account WHERE account_id = p_account_id
$$;

CREATE FUNCTION accounts_failure_count_since(p_account_id text, p_source text, p_since timestamptz)
RETURNS integer LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT count(*)::integer FROM public.account_failure WHERE account_id = p_account_id AND source_hash = p_source AND at >= p_since
$$;

CREATE FUNCTION accounts_failure_clear(p_account_id text, p_source text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  DELETE FROM public.account_failure WHERE account_id = p_account_id AND source_hash = p_source
$$;

CREATE FUNCTION accounts_session_put(p_session_id text, p_account_id text, p_origin text, p_auth_time timestamptz, p_expires_at timestamptz, p_second_factor boolean, p_token_hash text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  -- The roles are the account's own, read here: a caller cannot widen a session by passing others (INV-12).
  INSERT INTO public.account_session (session_id, tenant_id, account_id, roles, origin, auth_time, expires_at, second_factor, token_hash, last_seen)
  SELECT p_session_id, tenant_id, account_id, roles, p_origin, p_auth_time, p_expires_at, p_second_factor, p_token_hash, p_auth_time FROM public.account WHERE account_id = p_account_id
$$;

CREATE FUNCTION accounts_session_by_token(p_token_hash text)
RETURNS TABLE (session_id text, account_id text, tenant_id text, roles text[], origin text, auth_time timestamptz, expires_at timestamptz, second_factor boolean, revoked boolean, last_seen timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.session_id, s.account_id, s.tenant_id, s.roles, s.origin, s.auth_time, s.expires_at, s.second_factor, s.revoked, s.last_seen FROM public.account_session s WHERE s.token_hash = p_token_hash
$$;

CREATE FUNCTION accounts_session_by_id(p_session_id text)
RETURNS TABLE (session_id text, account_id text, tenant_id text, roles text[], origin text, auth_time timestamptz, expires_at timestamptz, second_factor boolean, revoked boolean, last_seen timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.session_id, s.account_id, s.tenant_id, s.roles, s.origin, s.auth_time, s.expires_at, s.second_factor, s.revoked, s.last_seen FROM public.account_session s WHERE s.session_id = p_session_id
$$;

CREATE FUNCTION accounts_session_touch(p_session_id text, p_at timestamptz)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  UPDATE public.account_session SET last_seen = p_at WHERE session_id = p_session_id AND last_seen < p_at
$$;

-- An account's sessions that are not revoked and not past their lifetime: the list a person chooses from at the session limit. It takes one account's ID and lists no account.
CREATE FUNCTION accounts_session_live(p_account_id text, p_now timestamptz)
RETURNS TABLE (session_id text, account_id text, tenant_id text, roles text[], origin text, auth_time timestamptz, expires_at timestamptz, second_factor boolean, revoked boolean, last_seen timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.session_id, s.account_id, s.tenant_id, s.roles, s.origin, s.auth_time, s.expires_at, s.second_factor, s.revoked, s.last_seen FROM public.account_session s
  WHERE s.account_id = p_account_id AND NOT s.revoked AND s.expires_at > p_now ORDER BY s.auth_time
$$;

-- A password hash of an older cost is replaced by one of the current cost, only if the stored hash is still the one the caller read. No session ends and no failure is cleared.
CREATE FUNCTION accounts_upgrade_hash(p_account_id text, p_from text, p_to text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  UPDATE public.account SET password_hash = p_to WHERE account_id = p_account_id AND password_hash = p_from
$$;

CREATE FUNCTION accounts_totp_stage(p_account_id text, p_sealed text, p_key_id text, p_at timestamptz)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE n integer;
BEGIN
  INSERT INTO public.account_totp (account_id, tenant_id, sealed_secret, key_id, confirmed, created_at)
    SELECT account_id, tenant_id, p_sealed, p_key_id, false, p_at FROM public.account WHERE account_id = p_account_id
  ON CONFLICT (account_id) DO UPDATE SET sealed_secret = EXCLUDED.sealed_secret, key_id = EXCLUDED.key_id, created_at = EXCLUDED.created_at WHERE NOT public.account_totp.confirmed;
  GET DIAGNOSTICS n = ROW_COUNT;
  RETURN n = 1;
END $$;

CREATE FUNCTION accounts_totp_get(p_account_id text)
RETURNS TABLE (sealed_secret text, confirmed boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT t.sealed_secret, t.confirmed FROM public.account_totp t WHERE t.account_id = p_account_id
$$;

-- Puts the staged secret in force and marks the account as enrolled, in one transaction.
CREATE FUNCTION accounts_totp_confirm(p_account_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  UPDATE public.account_totp SET confirmed = true WHERE account_id = p_account_id AND NOT confirmed;
  IF NOT FOUND THEN RAISE EXCEPTION 'accounts: nothing staged' USING ERRCODE = 'no_data_found'; END IF;
  UPDATE public.account SET second_factor_enrolled = true WHERE account_id = p_account_id;
END $$;

CREATE FUNCTION accounts_totp_spend(p_account_id text, p_counter bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE n integer;
BEGIN
  INSERT INTO public.account_totp_used (account_id, tenant_id, counter) SELECT account_id, tenant_id, p_counter FROM public.account WHERE account_id = p_account_id ON CONFLICT (account_id, counter) DO NOTHING;
  GET DIAGNOSTICS n = ROW_COUNT;
  RETURN n = 1;
END $$;

CREATE FUNCTION accounts_code_put(p_account_id text, p_code_hash text, p_expires_at timestamptz)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  INSERT INTO public.account_reset_code (account_id, tenant_id, code_hash, attempts, expires_at)
  SELECT account_id, tenant_id, p_code_hash, 0, p_expires_at FROM public.account WHERE account_id = p_account_id
  ON CONFLICT (account_id) DO UPDATE SET code_hash = EXCLUDED.code_hash, attempts = 0, expires_at = EXCLUDED.expires_at
$$;

-- One atomic step: the row is locked, an expired code is removed, a right code is used up, a wrong one counts an attempt and is removed at the limit. A code that was burned reads as
-- not found, so the right code after the limit is refused.
CREATE FUNCTION accounts_code_verify(p_account_id text, p_code_hash text, p_now timestamptz, p_max_attempts integer)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE r public.account_reset_code%ROWTYPE;
BEGIN
  SELECT * INTO r FROM public.account_reset_code WHERE account_id = p_account_id FOR UPDATE;
  IF NOT FOUND THEN RETURN false; END IF;
  IF p_now >= r.expires_at THEN
    DELETE FROM public.account_reset_code WHERE account_id = p_account_id;
    RETURN false;
  END IF;
  IF r.code_hash = p_code_hash THEN
    DELETE FROM public.account_reset_code WHERE account_id = p_account_id;
    RETURN true;
  END IF;
  IF r.attempts + 1 >= p_max_attempts THEN
    DELETE FROM public.account_reset_code WHERE account_id = p_account_id;
  ELSE
    UPDATE public.account_reset_code SET attempts = attempts + 1 WHERE account_id = p_account_id;
  END IF;
  RETURN false;
END $$;

-- The newest failure since a time and how many there are, for the progressive delay and the cooling-off.
CREATE FUNCTION accounts_failure_latest(p_account_id text, p_source text, p_since timestamptz)
RETURNS TABLE (last_at timestamptz, n bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT max(f.at), count(*) FROM public.account_failure f WHERE f.account_id = p_account_id AND f.source_hash = p_source AND f.at >= p_since
$$;

-- The actor must be an administrator of the same workspace as the target, and not the target. The roles, the end of the target's sessions and the audit row are one transaction.
CREATE FUNCTION accounts_set_roles(p_actor_id text, p_account_id text, p_roles text[], p_at timestamptz)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE actor public.account%ROWTYPE; target public.account%ROWTYPE;
BEGIN
  SELECT * INTO actor FROM public.account WHERE account_id = p_actor_id;
  SELECT * INTO target FROM public.account WHERE account_id = p_account_id FOR UPDATE;
  IF actor.account_id IS NULL OR target.account_id IS NULL OR actor.tenant_id <> target.tenant_id OR actor.account_id = target.account_id
     OR NOT ('administrator' = ANY (actor.roles)) THEN
    RAISE EXCEPTION 'accounts: roles change refused' USING ERRCODE = 'insufficient_privilege';
  END IF;
  INSERT INTO public.account_role_audit (tenant_id, actor_account_id, target_account_id, old_roles, new_roles, at)
    VALUES (target.tenant_id, actor.account_id, target.account_id, target.roles, p_roles, p_at);
  UPDATE public.account SET roles = p_roles WHERE account_id = p_account_id;
  UPDATE public.account_session SET revoked = true WHERE account_id = p_account_id;
END $$;

CREATE FUNCTION accounts_session_revoke_all(p_account_id text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  UPDATE public.account_session SET revoked = true WHERE account_id = p_account_id
$$;

CREATE FUNCTION accounts_session_revoke(p_session_id text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  UPDATE public.account_session SET revoked = true WHERE session_id = p_session_id
$$;

-- An invitation is for one workspace, one address and the roles an administrator chose. It is used up as it is read.
CREATE FUNCTION accounts_invite_put(p_token_hash text, p_tenant text, p_email text, p_roles text[], p_expires_at timestamptz)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  INSERT INTO public.account_invite (token_hash, tenant_id, email, roles, expires_at) VALUES (p_token_hash, p_tenant, p_email, p_roles, p_expires_at)
$$;

CREATE FUNCTION accounts_invite_take(p_token_hash text)
RETURNS TABLE (tenant_id text, email text, roles text[], expires_at timestamptz)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  DELETE FROM public.account_invite i WHERE i.token_hash = p_token_hash RETURNING i.tenant_id, i.email, i.roles, i.expires_at
$$;

-- True only for the first use of a proof: the primary key is the rule, so two calls at once cannot both win.
CREATE FUNCTION accounts_proof_spend(p_proof_id text, p_tenant text, p_at timestamptz)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE n integer;
BEGIN
  INSERT INTO public.account_proof_spent (proof_id, tenant_id, spent_at) VALUES (p_proof_id, p_tenant, p_at) ON CONFLICT (proof_id) DO NOTHING;
  GET DIAGNOSTICS n = ROW_COUNT;
  RETURN n = 1;
END $$;

-- A decoy is stored when p_account_id is NULL: the tenant is then the reserved '_decoy'.
CREATE FUNCTION accounts_reset_put(p_token_hash text, p_account_id text, p_expires_at timestamptz)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  INSERT INTO public.account_reset (token_hash, tenant_id, account_id, expires_at)
  VALUES (p_token_hash, coalesce((SELECT tenant_id FROM public.account WHERE account_id = p_account_id), '_decoy'), p_account_id, p_expires_at)
$$;

-- Single use: the row is deleted as it is read. A decoy is deleted too and reads as not found.
CREATE FUNCTION accounts_reset_take(p_token_hash text)
RETURNS TABLE (account_id text, expires_at timestamptz)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  DELETE FROM public.account_reset r WHERE r.token_hash = p_token_hash RETURNING r.account_id, r.expires_at
$$;

REVOKE ALL ON FUNCTION accounts_by_email(text), accounts_by_id(text), accounts_create(text, text, text, text, text[], boolean), accounts_replace_password(text, text),
  accounts_failure_record(text, text, timestamptz), accounts_failure_count_since(text, text, timestamptz), accounts_failure_clear(text, text),
  accounts_set_roles(text, text, text[], timestamptz), accounts_code_put(text, text, timestamptz), accounts_code_verify(text, text, timestamptz, integer), accounts_failure_latest(text, text, timestamptz),
  accounts_totp_stage(text, text, text, timestamptz), accounts_totp_get(text), accounts_totp_confirm(text), accounts_totp_spend(text, bigint),
  accounts_session_touch(text, timestamptz), accounts_session_live(text, timestamptz), accounts_upgrade_hash(text, text, text),
  accounts_session_put(text, text, text, timestamptz, timestamptz, boolean, text), accounts_session_by_token(text), accounts_session_by_id(text), accounts_session_revoke_all(text), accounts_session_revoke(text),
  accounts_invite_put(text, text, text, text[], timestamptz), accounts_invite_take(text),
  accounts_proof_spend(text, text, timestamptz), accounts_reset_put(text, text, timestamptz), accounts_reset_take(text) FROM PUBLIC;
-- deploy/compose/postgres/init.sh revokes schema public from PUBLIC, so the login is let into the schema here, for the functions and for nothing else: it holds no privilege on any table.
GRANT USAGE ON SCHEMA public TO accounts_rw;
GRANT EXECUTE ON FUNCTION accounts_by_email(text), accounts_by_id(text), accounts_create(text, text, text, text, text[], boolean), accounts_replace_password(text, text),
  accounts_failure_record(text, text, timestamptz), accounts_failure_count_since(text, text, timestamptz), accounts_failure_clear(text, text),
  accounts_set_roles(text, text, text[], timestamptz), accounts_code_put(text, text, timestamptz), accounts_code_verify(text, text, timestamptz, integer), accounts_failure_latest(text, text, timestamptz),
  accounts_totp_stage(text, text, text, timestamptz), accounts_totp_get(text), accounts_totp_confirm(text), accounts_totp_spend(text, bigint),
  accounts_session_touch(text, timestamptz), accounts_session_live(text, timestamptz), accounts_upgrade_hash(text, text, text),
  accounts_session_put(text, text, text, timestamptz, timestamptz, boolean, text), accounts_session_by_token(text), accounts_session_by_id(text), accounts_session_revoke_all(text), accounts_session_revoke(text),
  accounts_invite_put(text, text, text, text[], timestamptz), accounts_invite_take(text),
  accounts_proof_spend(text, text, timestamptz), accounts_reset_put(text, text, timestamptz), accounts_reset_take(text) TO accounts_rw;
