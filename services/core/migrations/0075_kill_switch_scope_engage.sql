-- 0075: kill_switch_scope_engage_t, the tripwire's way to engage a brake scope as core-execution.
-- EXE-13 (REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12; A835, A866, A1002, interim). A tripwire acts as the execution power, with the execution key ring and the execution login of its tenant, so no
-- emitter or key is added. The login may ENGAGE a CAPABILITY or PRINCIPAL scope of its own tenant and learn the previous state; the function has no "off" argument, and clearing stays the admin
-- login's (kill_switch_scope_apply_t of 0055). Only members of execution_rw may call it; no login writes the table directly. The kind and the key are checked by the table.
-- The number is a claim (A34; `Migrate` accepts a gap): first 0057, renumbered to 0074 on 22 Dec 2026, then to 0075 on 23 Dec 2026 because 0072 is on main (noema#1580) and 0073 (noema#1541) and 0074 (noema#1177) are
-- claimed. The function needs the table of 0055 and the `last_engaged_at` column of 0073 (with record_append's UPDATE on it), both on main, so any number after 0073 is correct; it does not touch
-- kill_switch_scope_apply_t (0073, 0074). A renumber of a migration that is not on main is not an edit of a merged one.
--
-- It carries what 0073 and 0074 gave the admin function (A1769, A1826): an engage that finds the scope clear stamps `last_engaged_at` with the clock at that statement, so a grant issued at or
-- before it is not spent after a clear (execution/ledger/spend.go); and a repeat engage of an engaged scope writes nothing, so `changed_by` and `changed_at` always name the last real change
-- (A866). The tripwire still records its incident with the previous state the function returns.
--
-- record_append owns the function and, as the owner, is subject to row security: it gets the same three policies for the execution login's tenant (decision_login_tenant(), which is null for any
-- session that is not a tenant login, so the admin emitter, which has no decision mapping, gains nothing).

GRANT CREATE ON SCHEMA public TO record_append;

CREATE POLICY kill_switch_scope_read_engage ON kill_switch_scope FOR SELECT TO record_append USING (tenant_id = public.decision_login_tenant());
CREATE POLICY kill_switch_scope_insert_engage ON kill_switch_scope FOR INSERT TO record_append WITH CHECK (tenant_id = public.decision_login_tenant());
CREATE POLICY kill_switch_scope_update_engage ON kill_switch_scope FOR UPDATE TO record_append
  USING (tenant_id = public.decision_login_tenant()) WITH CHECK (tenant_id = public.decision_login_tenant());

CREATE FUNCTION public.kill_switch_scope_engage_t(p_kind text, p_key text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.decision_login_tenant(); v_prev boolean;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'kill switch scope: this login is not a tenant''s execution login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  -- the row is created on first sight (never engaged) so that a concurrent first engage and a clear meet one row; the kind and the key are checked by the table
  INSERT INTO public.kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by) VALUES (v_tenant, p_kind, p_key, false, session_user) ON CONFLICT DO NOTHING;
  SELECT s.engaged INTO v_prev FROM public.kill_switch_scope s WHERE s.tenant_id = v_tenant AND s.scope_kind = p_kind AND s.scope_key = p_key FOR UPDATE;
  -- a repeat that changes no state touches nothing (A866, as 0074); an engage of a clear scope stamps the epoch with the clock at this statement (0073)
  IF v_prev IS DISTINCT FROM true THEN
    UPDATE public.kill_switch_scope SET engaged = true, changed_by = session_user, changed_at = now(), last_engaged_at = clock_timestamp()
      WHERE tenant_id = v_tenant AND scope_kind = p_kind AND scope_key = p_key;
  END IF;
  RETURN v_prev;
END $$;
ALTER FUNCTION public.kill_switch_scope_engage_t(text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.kill_switch_scope_engage_t(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.kill_switch_scope_engage_t(text, text) TO execution_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;
