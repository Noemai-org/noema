-- 0055: the scoped emergency brake, database half (EXE-12 slice 1; PERD REQ-EXE-008, REQ-OPS-002; SoT INV-03, INV-11, INV-12; A829, A835, A837, committed in DEC-2026-12-02-architect-rulings-a826-a831 and DEC-2026-12-03-architect-rulings-a835-a842). Forward-only:
-- never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0055 is a claim (0052 TRU-17, 0053 CON-12, 0054 TRU-19); the later PR to merge renumbers (A34);
-- `Migrate` accepts a gap.
--
-- The tenant kill switch (0017, 0042) stays as it is. The brake adds scopes narrower than the tenant: one capability or one principal (A829: a principal-scoped brake is how the POC
-- models "delegation revoked mid-flight"). The tenant has its own switch and is not a scope kind here. One row per (tenant, kind, key); the row is created on its first engage or clear and
-- never deleted; only `engaged`, `changed_by` and `changed_at` ever move. The state of one scope never touches another scope or the tenant switch (a clear never clears a wider scope).
--
--   kill_switch_scope_apply_t(kind, key, on)   engages or clears one scope of the calling login's own tenant and returns the previous state (false for a scope never seen). A call that leaves the state as it was (a repeat engage or clear) writes nothing: `changed_by` and `changed_at` name the last real change. It takes no tenant
--                                              argument: the tenant is admin_login_tenant() of 0042. SECURITY DEFINER, owned by record_append, EXECUTE for record_emitter alone; a login of
--                                              another emitter is refused inside (42501). The kind is CAPABILITY or PRINCIPAL (the POC has three scopes, the tenant's own on the 0042 switch, and no AGENT scope, A866); the key is an identifier (letters, digits, `_ . : @ -`, 1 to 128).
--   kill_switch_scope                          Execution reads its own tenant's rows (row security on decision_login_tenant()) and writes none; no login holds INSERT, UPDATE or DELETE.
--
-- Not here: the spend-side refusal, the cancellation of queued work and the fence on in-flight work (the lock order of A835), the listener's routes and the Record payload members: later slices.

GRANT CREATE ON SCHEMA public TO record_append;

CREATE TABLE kill_switch_scope (
  tenant_id  text NOT NULL REFERENCES tenant (tenant_id),
  scope_kind text NOT NULL CHECK (scope_kind IN ('CAPABILITY', 'PRINCIPAL')),
  scope_key  text NOT NULL CHECK (scope_key ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  engaged    boolean NOT NULL,
  changed_by text NOT NULL CHECK (changed_by <> ''),
  changed_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT kill_switch_scope_pkey PRIMARY KEY (tenant_id, scope_kind, scope_key)
);

CREATE FUNCTION kill_switch_scope_key_fixed() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF NEW.tenant_id IS DISTINCT FROM OLD.tenant_id OR NEW.scope_kind IS DISTINCT FROM OLD.scope_kind OR NEW.scope_key IS DISTINCT FROM OLD.scope_key THEN
    RAISE EXCEPTION 'kill_switch_scope: a scope row never changes its tenant, kind or key' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER kill_switch_scope_key_fixed BEFORE UPDATE ON kill_switch_scope FOR EACH ROW EXECUTE FUNCTION kill_switch_scope_key_fixed();
CREATE TRIGGER kill_switch_scope_no_delete BEFORE DELETE ON kill_switch_scope FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER kill_switch_scope_no_truncate BEFORE TRUNCATE ON kill_switch_scope FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON kill_switch_scope FROM PUBLIC;
GRANT SELECT ON kill_switch_scope TO execution_rw;
GRANT SELECT, INSERT, UPDATE (engaged, changed_by, changed_at) ON kill_switch_scope TO record_append;

-- Row security, FORCE as in 0018. Execution reads its login's tenant only. record_append, the owner of the function below, reads, inserts and updates the rows of the admin login's own tenant
-- only (admin_login_tenant() of 0042), so a session with no admin mapping, record_append's own included, sees and changes none.
ALTER TABLE kill_switch_scope ENABLE ROW LEVEL SECURITY;
CREATE POLICY kill_switch_scope_read ON kill_switch_scope FOR SELECT TO execution_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY kill_switch_scope_read_control ON kill_switch_scope FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY kill_switch_scope_insert_control ON kill_switch_scope FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
CREATE POLICY kill_switch_scope_update_control ON kill_switch_scope FOR UPDATE TO record_append
  USING (tenant_id = public.admin_login_tenant()) WITH CHECK (tenant_id = public.admin_login_tenant());
ALTER TABLE kill_switch_scope FORCE ROW LEVEL SECURITY;

CREATE FUNCTION public.kill_switch_scope_apply_t(p_kind text, p_key text, p_on boolean) RETURNS boolean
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
    UPDATE public.kill_switch_scope SET engaged = p_on, changed_by = session_user, changed_at = now() WHERE tenant_id = v_tenant AND scope_kind = p_kind AND scope_key = p_key;
  END IF;
  RETURN v_prev;
END $$;
ALTER FUNCTION public.kill_switch_scope_apply_t(text, text, boolean) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.kill_switch_scope_apply_t(text, text, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.kill_switch_scope_apply_t(text, text, boolean) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
