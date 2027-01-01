-- 0233: what the console's System health screen reads (UI-08 console slice 6, screen 7; REQ-UI-003, REQ-SEC-004, REQ-AUD-003; INV-12, INV-25, AGENT-21; A1901 item 3, A1903, A2028; docs/design/operator-console.md
-- sections 4 and 8; the metrics health.connectors, health.ai_providers and health.key_status of docs/design/console-metrics.v1.json). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). The number is 0233 (it was 0223, then 0230): above main's highest (0227) and above the 0228 and 0229 that group A of wave 3 takes; the later pull request to merge renumbers (A34, A2304), and `Migrate` accepts a gap.
--
-- Four functions, all for console_read only, each of the login's OWN tenant (console_login_tenant(), migration 0100), none taking a tenant:
--   * console_health_connectors_t()    the newest qualification record of each connector command: its connector, command, tier and window. The columns are the ones the record's own trigger binds to its signed bytes
--                                      (0050); the signature is checked by the core before it uses a tier, not here, and the page says so.
--   * console_health_acknowledged_t()  when the newest write a target ACKNOWLEDGED was dispatched, or NULL when none was. An acknowledgement is not an outcome (AGENT-21), and the page says so.
--   * console_health_failovers_t()     how many PROVIDER_FAILOVER events the Record holds for the tenant and the time of the newest: two columns, no body, hash, payload or object reference. A NULL time and a total of 0
--                                      are the console's "No data", never a zero it shows.
--   * console_health_keys_t()          for each signing identity: the registration time of its newest ACTIVE key (NULL when none is active), and how many keys are RETIRED and how many REVOKED. The key table holds the
--                                      PUBLIC Ed25519 keys of the receipt signers and has no tenant column: it is the platform's, the same for every tenant (decision D-3 of status/UI-08-console-6.md). No key id, public
--                                      key or compromise time leaves.
-- They are SECURITY DEFINER functions owned by record_append, which already owns the Record's writers and holds SELECT on record_event, signing_key and connector_qualification; the owner is given one
-- tenant-bound policy for the console's login on each tenant table the four read, and one column-listed SELECT on execution_receipt. console_read itself gains no privilege on any table and no EXECUTE on any other
-- function (the matrix of platform/db/console_read_test.go asks every one).
--
-- Two partial indexes name the query paths of the Record and of the receipts, so neither read scans a tenant's whole history.

GRANT CREATE ON SCHEMA public TO record_append;

-- connector_qualification: record_append already holds SELECT (0083) and a policy for the control plane's login; one more policy lets it read the console login's own tenant.
CREATE POLICY connector_qualification_console_read ON public.connector_qualification FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

-- execution_receipt: three columns, and the console login's own tenant. (The signature, the document and the idempotency key are not granted.)
GRANT SELECT (tenant_id, execution_state, dispatched_at) ON public.execution_receipt TO record_append;
CREATE POLICY execution_receipt_console_read ON public.execution_receipt FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

-- record_event: record_append already holds SELECT (0010) for the Record's writers, bound to the decision login's tenant (0018); one more policy for the console login's own tenant. The one function that reads
-- it takes the event type and the time and nothing else.
CREATE POLICY record_event_console_read ON public.record_event FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

CREATE INDEX record_event_failover_idx ON public.record_event (tenant_id, at) WHERE event_type = 'PROVIDER_FAILOVER';
CREATE INDEX execution_receipt_acknowledged_idx ON public.execution_receipt (tenant_id, dispatched_at DESC) WHERE execution_state = 'ACKNOWLEDGED';

CREATE FUNCTION public.console_health_connectors_t()
RETURNS TABLE (o_connector_id text, o_command text, o_tier text, o_qualified_at timestamptz, o_valid_until timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT DISTINCT ON (q.connector_id, q.command) q.connector_id, q.command, q.tier, q.qualified_at, q.valid_until
      FROM public.connector_qualification q WHERE q.tenant_id = v_tenant
     ORDER BY q.connector_id, q.command, q.qualified_at DESC;
END $$;
ALTER FUNCTION public.console_health_connectors_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_health_connectors_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_health_connectors_t() TO console_read;

CREATE FUNCTION public.console_health_acknowledged_t() RETURNS timestamptz
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN (SELECT max(r.dispatched_at) FROM public.execution_receipt r WHERE r.tenant_id = v_tenant AND r.execution_state = 'ACKNOWLEDGED');
END $$;
ALTER FUNCTION public.console_health_acknowledged_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_health_acknowledged_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_health_acknowledged_t() TO console_read;

CREATE FUNCTION public.console_health_failovers_t() RETURNS TABLE (o_total bigint, o_latest timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY SELECT count(*), max(e.at) FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = 'PROVIDER_FAILOVER';
END $$;
ALTER FUNCTION public.console_health_failovers_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_health_failovers_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_health_failovers_t() TO console_read;

CREATE FUNCTION public.console_health_keys_t() RETURNS TABLE (o_identity text, o_active_since timestamptz, o_retired bigint, o_revoked bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF public.console_login_tenant() IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT k.identity, max(k.registered_at) FILTER (WHERE k.status = 'ACTIVE'), count(*) FILTER (WHERE k.status = 'RETIRED'), count(*) FILTER (WHERE k.status = 'REVOKED')
      FROM public.signing_key k GROUP BY k.identity ORDER BY k.identity;
END $$;
ALTER FUNCTION public.console_health_keys_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_health_keys_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_health_keys_t() TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
