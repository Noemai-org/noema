-- 0221: the whole-tenant kill switch remembers its last engage (EXE-12; REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12, INV-17; A1959, A866, Founder decision D5; Tier 1, SR reads it and one
-- independent read of the migration is needed, A685). Forward-only: never edited after merge. No CREATE ROLE here. The number is A1959's; `Migrate` accepts a gap.
--
-- The gap: 0073 gave the scoped brake `last_engaged_at`, so a grant issued before an engage stays dead after the clear. The whole-tenant switch (tenant.kill_switch) had no such mark, so clearing
-- it brought back every grant that was open when the tenant was stopped.
--
--   tenant.kill_switch_engaged_at   the last moment the switch is known to have been on: the database's clock at the last change of its state, from off to on or from on to off; the epoch (1970-01-01)
--                                   for a switch that was never on. A repeat that changes no state leaves it (A866).
--                                   A grant whose decision_grant.created_at is at or before it is not spent (the spend, in execution).
--   tenant_kill_switch_epoch        a BEFORE UPDATE trigger that alone sets the column. The switch is turned on by three paths (the Record verifier's own UPDATE, 0006; kill_switch_apply_t, 0042; a
--                                   superuser), and the trigger covers them all, so no path can forget the mark. Any other value a statement gives the column is replaced by the old one, a
--                                   superuser's too. The mark never moves back: a database clock that jumped back cannot revive a grant.
--   kill_switch_scope_apply_t       replaces 0073's body so that a clear moves the scope's `last_engaged_at` in the same way. Its signature, owner, grants and checks are 0073's.
--
-- Why the clear moves the mark: a decision reads "not stopped", the stop commits, and the decision then commits its grant, issued after the engage. While the stop is in force the spend refuses it. With
-- the mark left at the engage, the clear would make it spendable. No grant issued before the clear is one the stop allowed, so all of them stay dead (INV-03).
--
-- The guard of 0017 and 0042 (who may clear) is not touched: it is another trigger on the same table. No privilege changes. The table-wide SELECT of 0001 gives each power's login the column of its own
-- tenant only (0030's row security); no login but the owner may write it.
-- A tenant that is stopped when this file runs takes the clock now, so the grants open at that stop stay dead after its clear.

ALTER TABLE public.tenant ADD COLUMN kill_switch_engaged_at timestamptz NOT NULL DEFAULT 'epoch';
-- The tenant table forces row security (0030), and the migration login is neither a superuser nor BYPASSRLS, so a plain UPDATE by it matches no row and says nothing. The owner may lift the force for
-- this one statement and put it back; both run in this file's transaction, so no other session sees the table without it.
ALTER TABLE public.tenant NO FORCE ROW LEVEL SECURITY;
UPDATE public.tenant SET kill_switch_engaged_at = clock_timestamp() WHERE kill_switch;
ALTER TABLE public.tenant FORCE ROW LEVEL SECURITY;

CREATE FUNCTION public.tenant_kill_switch_epoch() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  NEW.kill_switch_engaged_at := CASE WHEN NEW.kill_switch IS DISTINCT FROM OLD.kill_switch THEN greatest(clock_timestamp(), OLD.kill_switch_engaged_at) ELSE OLD.kill_switch_engaged_at END;
  RETURN NEW;
END $$;
ALTER FUNCTION public.tenant_kill_switch_epoch() OWNER TO noema_migrator;
REVOKE ALL ON FUNCTION public.tenant_kill_switch_epoch() FROM PUBLIC;

CREATE TRIGGER tenant_kill_switch_epoch BEFORE UPDATE ON public.tenant FOR EACH ROW EXECUTE FUNCTION public.tenant_kill_switch_epoch();
ALTER TABLE public.tenant ENABLE ALWAYS TRIGGER tenant_kill_switch_epoch;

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
    -- a change of state, either way, moves the mark to the clock at this statement, and never back
    UPDATE public.kill_switch_scope SET engaged = p_on, changed_by = session_user, changed_at = now(),
      last_engaged_at = greatest(clock_timestamp(), last_engaged_at)
      WHERE tenant_id = v_tenant AND scope_kind = p_kind AND scope_key = p_key;
  END IF;
  RETURN v_prev;
END $$;
