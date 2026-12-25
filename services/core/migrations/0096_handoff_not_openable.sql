-- 0096: how many of a tenant's handoffs nobody can open (EXE-18, A2121; REQ-TRU-010, REQ-UI-003, REQ-SEC-004; INV-12, AGENT-21). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). The later pull request to merge renumbers (A34, A2123).
--
-- A handoff is not openable when its decision names no mode in which a matter is handed off and is not the "would have" of SHADOW: OFF, READ, an unknown word or none. It is in the list (0094) and never waits, so
-- without a number of its own nobody would look for it. o_raised counts the ones whose decision says that the tenant itself was live: a person was to take the matter. A decision that does not say so is not
-- raised, and is still in o_all.
--
-- As 0094: nothing new is stored, handoff_item says what one handoff is, and the reader is the tenant's control-plane admin login, for its own tenant. UI-08's console role is admitted by its own migration.

CREATE FUNCTION public.handoff_not_openable_t(OUT o_all bigint, OUT o_raised bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff list: this login reads no tenant''s handoffs' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT count(*), count(*) FILTER (WHERE public.handoff_mode_live(h.payload ->> 'tenant_mode')) INTO o_all, o_raised
    FROM public.handoff_item h
    WHERE h.tenant_id = v_tenant AND NOT public.handoff_mode_live(h.payload ->> 'mode') AND h.payload ->> 'mode' IS DISTINCT FROM 'SHADOW';
END $$;
GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION public.handoff_not_openable_t() OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION public.handoff_not_openable_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_not_openable_t() TO record_emitter;
