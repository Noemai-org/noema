-- 0074_kill_switch_scope_repeat_keeps_attribution.sql
-- EXE-12 follow-up to 0055 (SR's finding on noema#1177; A866, A1707; PERD REQ-EXE-008, REQ-OPS-002; SoT INV-03, INV-11, INV-12). Forward-only: 0055 is on main (noema#1157) and is not edited.
-- The number: 0072 is on main (noema#1580) and 0073 is claimed by noema#1541 (A1733), so this file takes 0074; the later pull request to merge renumbers (A34), and `Migrate`
-- accepts a gap.
--
-- The defect: 0055's kill_switch_scope_apply_t runs its UPDATE on every call, so a repeat engage or a repeat clear moves `changed_by` and `changed_at` although the state does not change. A866
-- rules that an idempotent repeat writes no Record row (noema#1157's Engage commits without an append when the previous state already matches), so after a repeat by a second operator the row
-- would name someone who changed nothing, with nothing in the Record to explain it.
--
-- What changes: the function updates the row only when the state changes (`v_prev IS DISTINCT FROM p_on`); a repeat returns the state it found and writes nothing, so `changed_by` and
-- `changed_at` always name the last real change. Everything else is 0055's, word for word: the same signature and return type, SECURITY DEFINER, `search_path = pg_catalog, pg_temp`, the
-- refusal of a login with no admin mapping (42501) and of a null state, the row created on first sight, the row lock before the read. CREATE OR REPLACE keeps the owner (record_append) and
-- the privileges; they are stated again below so the file reads alone (ALTER FUNCTION ... OWNER TO the owner it already has is a no-op). No table, policy, index or role changes; no CREATE ROLE.
--
-- After 0073 (noema#1541, on main; A1769, A1826): 0073 replaced this same function to stamp `last_engaged_at` at an engage that finds the scope clear, and its body already carries the
-- same guard. This file runs after 0073, so its body is 0073's body word for word (the stamping and the guard); a body without the stamping would undo 0073 and leave every engage at the
-- epoch, so a clear would bring back the grants the engage voided. The column and its grant are 0073's; this file adds none.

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
  -- a repeat that changes no state touches nothing (A866: an idempotent repeat writes no Record row, so the row must not name an operator who changed nothing)
  IF v_prev IS DISTINCT FROM p_on THEN
    -- a change of state: an engage stamps the epoch with the clock at this statement (never earlier than the start of a transaction that issued a grant before it); a clear keeps it (0073)
    UPDATE public.kill_switch_scope SET engaged = p_on, changed_by = session_user, changed_at = now(),
      last_engaged_at = CASE WHEN p_on THEN clock_timestamp() ELSE last_engaged_at END
      WHERE tenant_id = v_tenant AND scope_kind = p_kind AND scope_key = p_key;
  END IF;
  RETURN v_prev;
END $$;
ALTER FUNCTION public.kill_switch_scope_apply_t(text, text, boolean) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.kill_switch_scope_apply_t(text, text, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.kill_switch_scope_apply_t(text, text, boolean) TO record_emitter;
