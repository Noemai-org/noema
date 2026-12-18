-- 0072: the scoped brake remembers its last engage (EXE-12 residuals; REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-03, INV-11, INV-12; A835, A866; Tier 1, SR reads it and one independent read of
-- the migration is needed, A685). Forward-only: never edited after merge. No CREATE ROLE here. The number 0072 is a claim (integ/gw1 holds 0071); the later PR to merge takes the next free number (A34);
-- `Migrate` accepts a gap.
--
-- Two gaps of 0055 (the design of OD-P-152: an engage voids open grants, and refuses new ones):
--   1. Execution refused a spend only while the scope was engaged. A clear before the grant expired brought back every grant the engage was meant to void. The row now carries `last_engaged_at`: the
--      database's clock at each engage that finds the scope clear (a repeat engage leaves it, as it leaves `changed_by` and `changed_at`), kept across a clear. A grant issued at or before it is not
--      spent (execution/ledger/spend.go, decision_grant.created_at against last_engaged_at).
--   2. Trust issued new grants into an engaged scope, to be refused at spend. `trust_rw` now reads the scopes of its own tenant (row security on decision_login_tenant(), as every other table it
--      reads), and the recorder refuses a decision with a step in a covered scope with WRITES_DISABLED, as it does for the tenant switch (EXE-06). It writes nothing.
--
-- `kill_switch_scope_apply_t(kind, key, on)` keeps its signature, owner and EXECUTE grants; it is replaced to set the column. A scope never engaged has the epoch (1970-01-01), which no grant predates, so
-- it stops nothing. Rows that exist before this migration take the epoch: an engage that was cleared before it is not remembered (no grant of such a scope is open at a migration).

ALTER TABLE kill_switch_scope ADD COLUMN last_engaged_at timestamptz NOT NULL DEFAULT 'epoch';
GRANT UPDATE (last_engaged_at) ON kill_switch_scope TO record_append;

GRANT SELECT ON kill_switch_scope TO trust_rw;
CREATE POLICY kill_switch_scope_read_trust ON kill_switch_scope FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());

CREATE OR REPLACE FUNCTION public.kill_switch_scope_apply_t(p_kind text, p_key text, p_on boolean) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_prev boolean;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'kill switch scope: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_on IS NULL THEN
    RAISE EXCEPTION 'kill switch scope: the new state is needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  -- the row is created on first sight (never engaged) so that a concurrent first engage and clear meet one row; the kind and the key are checked by the table
  INSERT INTO public.kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by) VALUES (v_tenant, p_kind, p_key, false, session_user) ON CONFLICT DO NOTHING;
  SELECT s.engaged INTO v_prev FROM public.kill_switch_scope s WHERE s.tenant_id = v_tenant AND s.scope_kind = p_kind AND s.scope_key = p_key FOR UPDATE;
  IF v_prev IS DISTINCT FROM p_on THEN
    -- a change of state: an engage stamps the epoch with the clock at this statement (never earlier than the start of a transaction that issued a grant before it); a clear keeps it
    UPDATE public.kill_switch_scope SET engaged = p_on, changed_by = session_user, changed_at = now(),
      last_engaged_at = CASE WHEN p_on THEN clock_timestamp() ELSE last_engaged_at END
      WHERE tenant_id = v_tenant AND scope_kind = p_kind AND scope_key = p_key;
  END IF;
  RETURN v_prev;
END $$;
