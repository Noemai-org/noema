-- 0242: what the console reads to count the resolution and autonomy rates (UI-08 console analytics; TRU-RELEASE-2b; REQ-UI-003, REQ-AUD-003, REQ-SEC-004; INV-04, INV-12, INV-25, AGENT-21; A1903, A2306).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). PLACEHOLDER NUMBER: above the highest open claim (0241); the later pull request to merge renumbers (A34,
-- A2304). It reads nothing that migration 0235 does not already open to its owner except the column payload of record_event, which record_append holds (0010) under the console policy of 0233.
--
-- Nothing is stored. One read function of the login's OWN tenant (console_login_tenant(), 0230; none takes a tenant) gives, for each action that console_analytics_actions_t (0235) gives in the same window:
--   * o_needs_write       whether the request needed a write, as the NEWEST DECISION_MADE of the action that carries a boolean `write_needed` recorded it (record-event.v4 minor 4.16, written where Trust asks the
--                         pack's rule). Newest is the Record's own sequence number, never the stamp, which a clock can move. A decision that does not say (a clarification, or a Record written before 4.16) is
--                         passed over; none that says is NULL: unknown is never "no write" and never "a write". A member that is not a boolean is not the member.
--   * o_recorded_mode     the mode of that same decision, one of OFF, SHADOW, ASSISTED, GOVERNED, else NULL. The mode is recorded only with the member (trust/recorder), so it is the mode the decision was made in.
--   * o_verdicts_differ  true when, for some receipt of the action, the verdict newest by stamp and the verdict newest by id are not the same verdict. A verifier whose clock is wrong can stamp an old ACHIEVED
--                         later than a newer UNKNOWN; the console then never counts the action as achieved, whichever way the two orders disagree (AGENT-21, INV-04).
-- It is a SECURITY DEFINER function owned by record_append, the owner of the console's other reads. console_read gains EXECUTE on this one function and no privilege on any table. It reads the clock never
-- and writes nothing, shows no payload beyond the two members above, and keeps the window of 0235 (half open; console_window_ok).

GRANT CREATE ON SCHEMA public TO record_append;

CREATE FUNCTION public.console_action_requirements_t(p_from timestamptz, p_to timestamptz)
RETURNS TABLE (o_investigation_id text, o_needs_write boolean, o_recorded_mode text, o_verdicts_differ boolean)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  RETURN QUERY
  WITH dm AS (
    SELECT DISTINCT ON (e.correlation_id) e.correlation_id AS corr, (e.payload ->> 'write_needed')::boolean AS needs_write,
           CASE WHEN e.payload ->> 'mode' IN ('OFF', 'SHADOW', 'ASSISTED', 'GOVERNED') THEN e.payload ->> 'mode' END AS mode
      FROM public.record_event e
     WHERE e.tenant_id = v_tenant AND e.event_type = 'DECISION_MADE' AND jsonb_typeof(e.payload -> 'write_needed') = 'boolean'
     ORDER BY e.correlation_id, e.seq DESC
  ), by_stamp AS (
    SELECT DISTINCT ON (v.receipt_id) v.receipt_id, v.correlation_id AS corr, v.verdict FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant ORDER BY v.receipt_id, v.verified_at DESC, v.verdict_id DESC
  ), by_id AS (
    SELECT DISTINCT ON (v.receipt_id) v.receipt_id, v.verdict FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant ORDER BY v.receipt_id, v.verdict_id DESC
  ), differ AS (
    SELECT DISTINCT s.corr FROM by_stamp s JOIN by_id i ON i.receipt_id = s.receipt_id WHERE i.verdict <> s.verdict
  )
  SELECT i.investigation_id, dm.needs_write, dm.mode, (differ.corr IS NOT NULL)
    FROM public.investigation i
    LEFT JOIN public.record_event ie ON ie.tenant_id = i.tenant_id AND ie.event_id = i.input_received_ref
    LEFT JOIN dm ON dm.corr = i.correlation_id
    LEFT JOIN differ ON differ.corr = i.correlation_id
   WHERE i.tenant_id = v_tenant
     AND ((ie.at >= p_from AND ie.at < p_to) OR (i.state IN ('COMPLETED', 'REJECTED', 'ESCALATED', 'EXPIRED') AND i.updated_at >= p_from AND i.updated_at < p_to))
   ORDER BY i.investigation_id;
END $$;
ALTER FUNCTION public.console_action_requirements_t(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_action_requirements_t(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_action_requirements_t(timestamptz, timestamptz) TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
