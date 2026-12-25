-- 0103_record_proposal_signature_lookup.sql (BEN-39; the Architect's ruling A1781, DEC-2026-12-22-rulings-a1765-a1777; A1518 "replay and idempotency", DEC-2026-12-19-rulings-a1518-a1521;
-- REQ-AUD-001, REQ-SEC-004, REQ-DATA-001; INV-12; Tier 1: migration and Record).
-- Forward-only: this file is never edited after merge (AGENTS.md section 7). Its number is the next free one on main when it merges (A113, A1952).
--
-- Why. A1518: every signed agent proposal whose signature verifies is recorded as PROPOSAL_RECEIVED with signature_sha256 in its payload, and a second arrival of the same signature
-- inside replay_retention (measured from the first acceptance) is a replay. Until now the only way to look for that first acceptance was record_read_chain_t(), which returns the
-- tenant's whole chain, so the lookup grew with the Record and had no bound. A1781 makes the retention-bounded lookup its own migration.
--
-- What it does.
--   * record_event_proposal_signature_idx: a partial index on record_event (tenant_id, payload ->> 'signature_sha256', seq) WHERE event_type = 'PROPOSAL_RECEIVED'. The equality
--     on tenant and signature and the order by seq both come from it, so the first acceptance is its first entry and the span's start filters only the few rows that share one
--     signature; without seq in it the planner serves "ORDER BY seq LIMIT 1" from (tenant_id, seq) and walks the whole chain. It is an index and nothing else: not unique, so it
--     adds no write rule; the Record's guard, triggers, grants and row security are untouched.
--   * record_find_proposal_signature_t(p_signature, p_since): the tenant's own PROPOSAL_RECEIVED events with that signature accepted at or after p_since, the first acceptance first,
--     at most one row. The tenant comes from the login (record_login_tenant('read'), migration 0004), never from an argument (DEBT-04). A NULL or empty signature and a NULL start
--     are refused (22004): no span is no lookup, never "the whole chain". It is SECURITY DEFINER, owned by record_append, with search_path pinned (ruling A6), and only record_read
--     may call it, exactly as record_read_chain_t.
--
-- What it does not do. It holds no retention value: the caller passes the start of the span (its clock's now minus the enterprise's replay_retention_s, the agent-ingress settings).
-- The Go caller (services/core/proposalgateway, BEN-39 P6) moves to it in its own pull request.

CREATE INDEX record_event_proposal_signature_idx ON public.record_event (tenant_id, (payload ->> 'signature_sha256'), seq) WHERE event_type = 'PROPOSAL_RECEIVED';

CREATE FUNCTION public.record_find_proposal_signature_t(p_signature text, p_since timestamptz)
 RETURNS TABLE(seq bigint, event_id text, correlation_id text, actor text, at timestamptz, payload text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'pg_temp'
AS $function$
DECLARE v_tenant text := public.record_login_tenant('read');
BEGIN
  IF p_signature IS NULL OR p_signature = '' OR p_since IS NULL THEN
    RAISE EXCEPTION 'record_find_proposal_signature_t needs a signature and the start of the retention span' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  RETURN QUERY SELECT e.seq, e.event_id, e.correlation_id, e.actor, e.at, e.payload::text
  FROM public.record_event e
  WHERE e.tenant_id = v_tenant AND e.event_type = 'PROPOSAL_RECEIVED' AND (e.payload ->> 'signature_sha256') = p_signature AND e.at >= p_since
  ORDER BY e.seq
  LIMIT 1;
END $function$;

-- record_append holds no CREATE on public (migration 0010); it is granted for the hand-over and revoked again in this transaction, as 0010 requires and 0067 does.
GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION public.record_find_proposal_signature_t(text, timestamptz) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION public.record_find_proposal_signature_t(text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.record_find_proposal_signature_t(text, timestamptz) TO record_read;
