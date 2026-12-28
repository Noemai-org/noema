-- 0227 (renumbered from the placeholder 0100, A2237; the number is a claim, the later pull request to merge renumbers): the console's read-only, tenant-isolated database role (UI-08 slice 1; REQ-UI-003, REQ-SEC-004, REQ-AUD-001; INV-03, INV-12, INV-25; A1901 item 3, A2028;
-- docs/design/operator-console.md section 4). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole): the group role console_read is
-- created beside the others in deploy/compose/postgres/init.sh, and this file only grants to it.
--
-- PLACEHOLDER NUMBER. The number 0100 is the first of "everything else" (the brief's blocks: modes 0080 to 0089, tenant isolation 0090 to 0099); open pull requests hold 0090 to 0096 for
-- handoffs. The later pull request to merge renumbers (A34, A2008: next free number at merge time), and `Migrate` accepts a gap.
--
-- What this adds, and nothing else:
--   * the power 'console_read' in tenant_login (one login per tenant, mapped by provision_tenant_login to the group console_read);
--   * console_login_tenant()   the tenant of a console login, by session_user, or NULL for any other login. EXECUTE: console_read only.
--   * console_shell_t()        what every screen's chrome needs, of the login's OWN tenant: its id and name, its class (REAL when there is no row: the safer reading), the stored kill switch,
--                              and how many scoped brakes are engaged. It takes no argument. SECURITY DEFINER, owned by record_append; EXECUTE: console_read only; a login that is not a console
--                              login is refused inside (42501).
--   * two SELECT policies for record_append, the owner of that function, bound to console_login_tenant() on tenant and kill_switch_scope, and SELECT (name) on tenant: so the owner reads
--     the console login's own tenant row and nothing of any other tenant.
--
-- console_read holds NO privilege on any table, no EXECUTE on any other function, no INSERT, UPDATE, DELETE or TRUNCATE anywhere, and is a member of no role: it cannot append to the Record,
-- issue a grant, move a mode, change the switch, spend a token or read another tenant (the matrix of platform/db/console_read_test.go asks every one). The design note's later tables (a
-- column-listed SELECT on the stored records each later screen reads) arrive with those slices, each with its own row-security policy and its own entry in that matrix; the Record view
-- (console_record_event) and its index arrive with the first screen that reads the Record, so this migration touches no Record table.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'console_read') THEN
    RAISE EXCEPTION 'the role console_read does not exist: create it in deploy/compose/postgres/init.sh before migrating';
  END IF;
END $$;

ALTER TABLE public.tenant_login DROP CONSTRAINT tenant_login_power_check;
ALTER TABLE public.tenant_login ADD CONSTRAINT tenant_login_power_check
  CHECK (power IN ('trust', 'execution', 'outcome', 'evidence', 'orchestrator', 'record_read', 'record_emitter', 'console_read'));

-- The body of 0016, with one more group: a login of the power console_read must be a member of console_read (not console_read_rw, which does not exist).
CREATE OR REPLACE FUNCTION public.provision_tenant_login(p_login text, p_power text, p_tenant text)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'pg_temp'
AS $function$
DECLARE v_group text;
BEGIN
  v_group := CASE p_power WHEN 'record_read' THEN 'record_read' WHEN 'console_read' THEN 'console_read' ELSE p_power || '_rw' END;
  IF NOT EXISTS (SELECT 1 FROM pg_roles r WHERE r.rolname = p_login AND r.rolcanlogin) THEN
    RAISE EXCEPTION 'provision: % is not a login role: create it in deploy/compose/postgres/init.sh first', p_login;
  END IF;
  IF NOT pg_has_role(p_login, v_group, 'MEMBER') THEN
    RAISE EXCEPTION 'provision: % is not a member of %', p_login, v_group;
  END IF;
  INSERT INTO public.tenant_login (login_role, power, tenant_id) VALUES (p_login, p_power, p_tenant);
END $function$;

GRANT CREATE ON SCHEMA public TO record_append;

CREATE FUNCTION public.console_login_tenant() RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT l.tenant_id FROM public.tenant_login l WHERE l.login_role = session_user::text AND l.power = 'console_read'
$$;
ALTER FUNCTION public.console_login_tenant() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_login_tenant() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_login_tenant() TO console_read;

GRANT SELECT (name) ON public.tenant TO record_append;
CREATE POLICY tenant_console_read ON public.tenant FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
CREATE POLICY kill_switch_scope_console_read ON public.kill_switch_scope FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

CREATE FUNCTION public.console_shell_t() RETURNS TABLE (o_tenant_id text, o_name text, o_class text, o_kill_switch boolean, o_scoped_brakes bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT t.tenant_id, t.name, COALESCE((SELECT c.class FROM public.tenant_class c WHERE c.tenant_id = t.tenant_id), 'REAL'), t.kill_switch,
           (SELECT count(*) FROM public.kill_switch_scope s WHERE s.tenant_id = t.tenant_id AND s.engaged)
      FROM public.tenant t WHERE t.tenant_id = v_tenant;
END $$;
ALTER FUNCTION public.console_shell_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_shell_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_shell_t() TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
