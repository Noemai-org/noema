-- 0240: the console's System health screen reads the stored verification result (UI-08 console health, the Record's two sections; REQ-UI-003, REQ-AUD-003, REQ-AUD-005, REQ-SEC-004; INV-12, INV-25, A1903;
-- the metrics health.record_verification and health.anchoring of docs/design/console-metrics.v1.json). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
-- The number is a claim above the highest open claim (0239, noema#2008 and noema#2026); the later pull request to merge renumbers (A34, A2304).
--
-- One function, for console_read only, of the login's OWN tenant (console_login_tenant(), 0230), taking no tenant:
--   * console_health_verification_t()  the newest stored result of the verifier for the tenant: when it ran (the verifier's clock), what the chain check found, how many events it checked, what the anchor check
--                                      found, how many anchors it read, how many findings, and the newest anchor that matched (its sequence and its stamp). Newest means the largest id, the insertion order, never the
--                                      stamp (0199): a verifier whose clock jumped back still has its newest run last. No row when nothing is stored: the console says "No data", never a zero result. The result says what was
--                                      seen at a time; it never says "current": that is a tolerance the platform sets with no default (0199), and the console decides nothing from it.
-- It is a SECURITY DEFINER function owned by record_append, the owner of the console's other reads (0233), given one column-listed SELECT on the table and one policy bound to the console login's tenant. console_read
-- itself gains no privilege on any table and no EXECUTE on any other function (platform/db/console_read_test.go asks every one).

GRANT CREATE ON SCHEMA public TO record_append;

GRANT SELECT (tenant_id, id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at) ON public.record_verification_result TO record_append;
CREATE POLICY record_verification_result_console_read ON public.record_verification_result FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

CREATE FUNCTION public.console_health_verification_t() RETURNS TABLE (o_verified_at timestamptz, o_chain_outcome text, o_events_checked bigint, o_anchor_outcome text, o_anchors_checked integer, o_anchor_findings integer, o_newest_anchor_seq bigint, o_newest_anchor_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF public.console_login_tenant() IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT r.verified_at, r.chain_outcome, r.events_checked, r.anchor_outcome, r.anchors_checked, r.anchor_findings, r.newest_anchor_seq, r.newest_anchor_at
      FROM public.record_verification_result r WHERE r.tenant_id = public.console_login_tenant() ORDER BY r.id DESC LIMIT 1;
END $$;
ALTER FUNCTION public.console_health_verification_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_health_verification_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_health_verification_t() TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
