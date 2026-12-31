-- 0219_agent_request_nonce.sql (ING-01, release 2; design v4.3 §5.3 "Replay"; A2068, A2248; REQ-SEC-004, REQ-DATA-001; INV-12; Tier 1: migration and identity).
-- Forward-only: this file is never edited after merge (AGENTS.md section 7). Its number is the next free one on main when it merges (A113, A1952).
--
-- Why. Design v4.3 §5.3: "Each nonce works once per key, and is remembered for longer than the signature can live." edge/proposalsig's Verifier claims the (key, nonce) of
-- every signature it has verified in a NonceMemory, holding it until the signature's expires plus the skew; a second claim is a refusal, a memory that cannot answer is never an
-- acceptance. This is that memory in Postgres, the only authoritative store (INV-30).
--
-- What it does.
--   * agent_request_nonce: one row per (tenant_id, key_id, nonce). The primary key is the single-use rule: a second claim of a pair conflicts. held_until is the first claim's,
--     never moved by a later one. No role holds a grant on the table; row security is forced, and its two policies let only this migration's owner insert and read, for the login's tenant.
--   * edge_login_tenant(): the tenant of the calling login, only when that login is the edge's own emitter login (power record_emitter, emitter core-edge, migration 0011's mapping);
--     NULL for any other session, as decision_login_tenant(). The claim refuses a NULL tenant (42501). The tenant comes from the login, never from an argument (DEBT-04).
--   * agent_request_nonce_claim_t(p_key_id, p_nonce, p_until): true for a first claim, false for a pair already held. An empty or NULL argument is refused (22004). It is SECURITY
--     DEFINER with search_path pinned (ruling A6), and only record_emitter may call it; edge_login_tenant() then admits the core-edge login alone.
--
-- What it does not do. It holds no value: until is the caller's (the signature's expires plus the agent-ingress skew, A2101). It does not check the nonce's format; the Verifier
-- does (agent-request-signature.v1, A2248). Rows are kept: a held pair is never released, which is stricter than "for longer than the signature can live". A retention sweep that
-- removes rows past held_until is a later migration, recorded in the debt register.

CREATE TABLE public.agent_request_nonce (
  tenant_id  text        NOT NULL REFERENCES public.tenant (tenant_id),
  key_id     text        NOT NULL CHECK (key_id <> ''),
  nonce      text        NOT NULL CHECK (nonce <> ''),
  held_until timestamptz NOT NULL,
  CONSTRAINT agent_request_nonce_pkey PRIMARY KEY (tenant_id, key_id, nonce)
);
REVOKE ALL ON public.agent_request_nonce FROM PUBLIC;

CREATE FUNCTION public.edge_login_tenant()
 RETURNS text
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'pg_temp'
AS $function$
DECLARE t text;
BEGIN
  SELECT l.tenant_id INTO t FROM public.tenant_login l
   WHERE l.login_role = session_user::text AND l.power = 'record_emitter' AND l.emitter = 'core-edge';
  RETURN t; -- NULL for any other session, as decision_login_tenant(): a policy bound to it then admits no row
END $function$;
REVOKE ALL ON FUNCTION public.edge_login_tenant() FROM PUBLIC;

ALTER TABLE public.agent_request_nonce ENABLE ROW LEVEL SECURITY;
CREATE POLICY agent_request_nonce_claim ON public.agent_request_nonce FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = edge_login_tenant());
-- INSERT ... ON CONFLICT reads the conflicting row, so the claim also needs to see its own tenant's rows (SR2 on #1902). Only this migration's owner, the function's definer, holds
-- the policy, and only for the edge login's own tenant: no role reads the table directly.
CREATE POLICY agent_request_nonce_claim_read ON public.agent_request_nonce FOR SELECT TO CURRENT_USER USING (tenant_id = edge_login_tenant());
ALTER TABLE public.agent_request_nonce FORCE ROW LEVEL SECURITY;

CREATE FUNCTION public.agent_request_nonce_claim_t(p_key_id text, p_nonce text, p_until timestamptz)
 RETURNS boolean
 LANGUAGE plpgsql
 VOLATILE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'pg_temp'
AS $function$
DECLARE v_tenant text := public.edge_login_tenant(); v_rows int;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'edge: this login is not the edge''s emitter login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_key_id IS NULL OR p_key_id = '' OR p_nonce IS NULL OR p_nonce = '' OR p_until IS NULL THEN
    RAISE EXCEPTION 'agent_request_nonce_claim_t needs a key, a nonce and the time it is held until' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  INSERT INTO public.agent_request_nonce (tenant_id, key_id, nonce, held_until) VALUES (v_tenant, p_key_id, p_nonce, p_until)
  ON CONFLICT ON CONSTRAINT agent_request_nonce_pkey DO NOTHING;
  GET DIAGNOSTICS v_rows = ROW_COUNT;
  RETURN v_rows = 1;
END $function$;
REVOKE ALL ON FUNCTION public.agent_request_nonce_claim_t(text, text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.agent_request_nonce_claim_t(text, text, timestamptz) TO record_emitter;
