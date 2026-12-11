-- 0056: the emitter registry (REC-17; REQ-AUD-008, REQ-AUD-001, REQ-AUD-006; INV-11, INV-14; AGENT-15; number by A902; Tier 1). Forward-only: never edited after merge.
--
-- record_event.written_by carries no CHECK constraint. What the database accepted was two lists written into function bodies (both last replaced by 0046): noema_sig.signing_identity
-- (who may hold a Record signing key) and the IF ... NOT IN list of provision_emitter_login (which names a login may be bound to). This migration replaces both lists with rows of
-- emitter_registry, so that adding an emitter is a row and not a new function body. It seeds what was accepted before, less the seven mock names (A928): a target never writes into Noema's Record (A876), so
-- mock-ledger, mock-switch, mock-destination, mock-customer, mock-policy, mock-case and mock-clock are no emitters and no login can be bound to them. No emitter is added and none is given a key it had not.
--
-- The table.
--   * One row per emitter of the platform. Like signing_key it holds no tenant_id: an emitter name is the same for every tenant, and what is per tenant stays the login mapping (tenant_login).
--   * login_power: which logins write as the emitter. One of the five power names (those logins' emitter, fixed by record_insert_t, which this migration does not touch) or
--     'record_emitter' (a login bound to the name by provision_emitter_login).
--   * holds_signing_key: whether key_register accepts a key of the identity. Without a key an emitter cannot append (0019), which stays the rule for the model service
--     (OD-P-73). A target never writes into Noema's Record (A876): a mock name is not registered, and a row named mock* can never hold a key. A signing name has no digit, because signing_key's key ID carries none (0013).
--   * basis: the section, ruling or decision that names the emitter.
--
-- Who may write it: the owner, noema_migrator (and a superuser), and nobody else. No power and no runtime login holds any privilege; record_append, which owns the definer function
-- provision_emitter_login, holds SELECT. Rows are append-only: no UPDATE, DELETE or TRUNCATE, for the owner too. A registered emitter is withdrawn from use through its keys (key_revoke,
-- key_retire) and its logins; changing a row needs a new migration.
--
-- Adding an emitter: INSERT one row as the migration role, then provision its logins (provision_emitter_login) and, if it signs, its key (key_register). The core's writer and verifier
-- keep their own closed set (record/chain/actors.json) and the event contract its enum; this migration changes neither.

CREATE TABLE public.emitter_registry (
  emitter           text        NOT NULL CONSTRAINT emitter_registry_pkey PRIMARY KEY,
  login_power       text        NOT NULL,
  holds_signing_key boolean     NOT NULL,
  basis             text        NOT NULL,
  registered_at     timestamptz NOT NULL DEFAULT pg_catalog.clock_timestamp(),
  CONSTRAINT emitter_registry_emitter_shape CHECK (emitter ~ '^[a-z][a-z0-9-]*$'),
  CONSTRAINT emitter_registry_signing_name CHECK (NOT holds_signing_key OR emitter ~ '^[a-z][a-z-]*$'),
  CONSTRAINT emitter_registry_mock_never_signs CHECK (NOT (holds_signing_key AND emitter ~ '^mock')),
  CONSTRAINT emitter_registry_login_power CHECK (login_power IN ('trust', 'execution', 'outcome', 'evidence', 'orchestrator', 'record_emitter')),
  CONSTRAINT emitter_registry_basis_present CHECK (basis ~ '\S')
);
-- Each power has one emitter. The only other query path is by emitter, which the primary key serves.
CREATE UNIQUE INDEX emitter_registry_power_emitter_key ON public.emitter_registry (login_power) WHERE login_power <> 'record_emitter';

INSERT INTO public.emitter_registry (emitter, login_power, holds_signing_key, basis) VALUES
  ('core-trust',       'trust',          true,  'PERD 41.1'),
  ('core-execution',   'execution',      true,  'PERD 41.1'),
  ('core-outcome',     'outcome',        true,  'PERD 41.1'),
  ('core-evidence',    'evidence',       true,  'PERD 41.1'),
  ('core-workflows',   'orchestrator',   true,  'PERD 41.1'),
  ('core-edge',        'record_emitter', true,  'PERD 41.1'),
  ('core-record',      'record_emitter', true,  'PERD 41.1'),
  ('core-explainer',   'record_emitter', true,  'A787'),
  ('admin',            'record_emitter', true,  'PERD 41.1'),
  ('model-service',    'record_emitter', false, 'PERD 41.1; no key, OD-P-73');

ALTER TABLE public.emitter_registry OWNER TO noema_migrator;
REVOKE ALL ON public.emitter_registry FROM PUBLIC;
GRANT SELECT ON public.emitter_registry TO record_append;

CREATE TRIGGER emitter_registry_immutable BEFORE UPDATE OR DELETE ON public.emitter_registry FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.emitter_registry ENABLE ALWAYS TRIGGER emitter_registry_immutable;
CREATE TRIGGER emitter_registry_no_truncate BEFORE TRUNCATE ON public.emitter_registry FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.emitter_registry ENABLE ALWAYS TRIGGER emitter_registry_no_truncate;

-- Fail closed on a database that holds an emitter this file does not seed (one that another migration added to the lists it replaces): the migration stops and nothing of it is kept.
DO $$ DECLARE v_identity text; BEGIN
  SELECT k.identity INTO v_identity FROM public.signing_key k
   WHERE NOT EXISTS (SELECT 1 FROM public.emitter_registry r WHERE r.emitter = k.identity AND r.holds_signing_key) LIMIT 1;
  IF FOUND THEN
    RAISE EXCEPTION 'emitter registry: % holds a signing key and is not seeded as a signing emitter', v_identity;
  END IF;
END $$;

-- No login is bound to a name the registry does not hold, whatever path made the row. A power login has no emitter (NULL) and is not affected. This also fails closed on an existing
-- binding to an unseeded name.
ALTER TABLE public.tenant_login ADD CONSTRAINT tenant_login_emitter_registered FOREIGN KEY (emitter) REFERENCES public.emitter_registry (emitter);

-- The signing identities are the rows that say so. Same owner and privileges; STABLE, no longer IMMUTABLE, because it reads a table.
CREATE OR REPLACE FUNCTION noema_sig.signing_identity(p_identity text) RETURNS boolean
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
  SELECT EXISTS (SELECT 1 FROM public.emitter_registry r WHERE r.emitter = p_identity AND r.holds_signing_key)
$$;

-- As 0046, with the two lists read from the registry. Same checks in the same order, same refusals, same owner and grants.
CREATE OR REPLACE FUNCTION public.provision_emitter_login(p_login text, p_tenant text, p_emitter text) RETURNS void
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
  IF EXISTS (SELECT 1 FROM public.emitter_registry r WHERE r.emitter = p_emitter AND r.login_power <> 'record_emitter') THEN
    RAISE EXCEPTION 'provision: % is the identity of a power; it is written by that power''s own logins', p_emitter;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.emitter_registry r WHERE r.emitter = p_emitter AND r.login_power = 'record_emitter') THEN
    RAISE EXCEPTION 'provision: % is not a runtime emitter', p_emitter;
  END IF;
  INSERT INTO public.tenant_login (login_role, power, tenant_id, emitter) VALUES (p_login, 'record_emitter', p_tenant, p_emitter);
END $$;

-- A952: the privileges of this definer function, which binds any login to any tenant, are stated here and not only inherited from 0046 through CREATE OR REPLACE. The migrator may execute
-- it; PUBLIC and no runtime role may.
REVOKE ALL ON FUNCTION public.provision_emitter_login(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.provision_emitter_login(text, text, text) TO noema_migrator;
