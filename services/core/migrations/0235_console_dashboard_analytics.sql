-- 0235: what the console's dashboard and analytics read (UI-08 CONSOLE-5; REQ-UI-003, REQ-SEC-004, REQ-AUD-001, REQ-AUD-003; INV-04, INV-12, INV-25, AGENT-21; A1901 items 1 and 2, A1903, A1904, A2028;
-- docs/design/operator-console.md sections 4, 8 and 12; docs/design/console-metrics.md).
-- Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). PLACEHOLDER NUMBER: above main's highest at the time of writing (0216); the later pull request
-- to merge renumbers (A34, A2008), and `Migrate` accepts a gap.
--
-- Nothing is stored. Seven read functions of the login's OWN tenant (console_login_tenant(), migration 0100; none takes a tenant) give FACTS, one row for each action, decision, receipt, approval, handoff,
-- exposure or version change, and the page's backend (console/metrics) counts them. They give no words, read no clock (the period and the instant are the caller's), write nothing and show no payload:
--   * console_analytics_actions_t(from, to)       one row per action (an investigation) that was requested or ended in the window: its state, when it was requested (the Record's time of the input), its channel,
--                                     capability, pack version and mode, when it was decided, what its verdicts say (every receipt achieved; the latest unknown) and where its approval stands.
--   * console_decisions_t(from, to)   one row per decision recorded in the window: its outcome, its reason codes, its pack version, and the service-level phase of its plan.
--   * console_receipts_t(from, to)    one row per receipt dispatched or verified in the window, or whose outcome is unknown now: its state, its latest verdict and whether it was ever unknown.
--   * console_approvals_t(from, to, as_of)  one row per approval request made in the window or still waiting: when asked, when it expires, how it ended.
--   * console_handoff_facts_t(from, to)     one row per handoff made in the window: its mode, when it was made, when it was opened (the same view the handoff list reads).
--   * console_exposure_t(from, to)    one row per exposure reservation made in the window or still held, per unit, with when its receipt was verified ACHIEVED; and console_exposure_limits_t()
--                                     the tenant's limit for each unit.
--   * console_versions_t(from, to)    the policy, pack and mode changes of the window.
-- They are SECURITY DEFINER functions owned by record_append. The owner is given column-listed SELECT and one tenant-bound policy for the console's login on each table they read (the pattern of
-- 0101 and 0103). console_read itself gains EXECUTE on these eight functions and on nothing else, and no privilege on any table. The helper console_action_attrs() is not granted to it.
-- Reviewed risk for C1 and SR: the owner reads decision_record.json and admitted_intent.json (columns the functions only open for `reason_codes`, `pack_version`, `issued_at`, `correlation_id` and
-- `source.channel`); the owner is the Record's appender and has no network path, and the console's login can run only the eight functions, whose output holds no document.

GRANT CREATE ON SCHEMA public TO record_append;

GRANT SELECT (input_received_ref, state, updated_at) ON public.investigation TO record_append;
-- the SELECT policy record_event_console_read on record_event is 0233's (the same tenant line); it is not created a second time here (UI-08 fold of the console stack).
GRANT SELECT (tenant_id, decision_id, outcome, json, created_at) ON public.decision_record TO record_append;
CREATE POLICY decision_record_console_read ON public.decision_record FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, verdict_id, correlation_id, receipt_id, verdict, verified_at) ON public.outcome_verdict TO record_append;
CREATE POLICY outcome_verdict_console_read ON public.outcome_verdict FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, receipt_id, grant_id, logical_action, execution_state, dispatched_at) ON public.execution_receipt TO record_append;
-- the SELECT policy execution_receipt_console_read on execution_receipt is 0233's (the same tenant line); it is not created a second time here (UI-08 fold of the console stack).
GRANT SELECT (decision_id, created_at) ON public.decision_grant TO record_append;
GRANT SELECT (effective_mode) ON public.grant_mode_binding TO record_append;
GRANT SELECT (correlation_id, requested_at) ON public.confirmation_request TO record_append;
GRANT SELECT (response, answered_at) ON public.confirmation_answer TO record_append;
GRANT SELECT (tenant_id, confirmation_request_id, observed_at) ON public.confirmation_expiry TO record_append;
-- the SELECT policy confirmation_expiry_console_read on confirmation_expiry is 0234's (the same tenant line); it is not created a second time here (UI-08 fold of the console stack).
GRANT SELECT (tenant_id, decision_id, capabilities, sla_phase) ON public.decision_plan_inputs TO record_append;
CREATE POLICY decision_plan_inputs_console_read ON public.decision_plan_inputs FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, correlation_id, version, json) ON public.admitted_intent TO record_append;
CREATE POLICY admitted_intent_console_read ON public.admitted_intent FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, decision_id, unit, magnitude, recorded_at) ON public.exposure_entry TO record_append;
CREATE POLICY exposure_entry_console_read ON public.exposure_entry FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, decision_id, released_at) ON public.exposure_release TO record_append;
CREATE POLICY exposure_release_console_read ON public.exposure_release FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, unit, limit_magnitude) ON public.exposure_envelope TO record_append;
CREATE POLICY exposure_envelope_console_read ON public.exposure_envelope FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, policy_id, version, published_at) ON public.policy_publication TO record_append;
CREATE POLICY policy_publication_console_read ON public.policy_publication FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, pack_ref, bound_at) ON public.tenant_pack_set TO record_append;
CREATE POLICY tenant_pack_set_console_read ON public.tenant_pack_set FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());

-- The tenant of the console login, or a refusal: the one guard of every function below.
CREATE FUNCTION public.console_tenant_required() RETURNS text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN v_tenant;
END $$;
ALTER FUNCTION public.console_tenant_required() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_tenant_required() FROM PUBLIC;

CREATE FUNCTION public.console_window_ok(p_from timestamptz, p_to timestamptz) RETURNS void
LANGUAGE plpgsql IMMUTABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF p_from IS NULL OR p_to IS NULL OR p_from >= p_to OR p_to - p_from > interval '800 days' THEN
    RAISE EXCEPTION 'console: the window is a half-open interval of at most 800 days' USING ERRCODE = 'invalid_parameter_value';
  END IF;
END $$;
ALTER FUNCTION public.console_window_ok(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_window_ok(timestamptz, timestamptz) FROM PUBLIC;

-- What an action is about, once for each correlation: its capability (the grant's, else the approval request's, else the single capability its plan was made for; none when there is no single one), the
-- channel of its latest admitted intent, the pack version of its latest decision and the mode its latest grant was bound to.
CREATE FUNCTION public.console_action_attrs()
RETURNS TABLE (correlation_id text, capability text, channel text, pack_version text, mode text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  WITH cand AS (
    SELECT d.json ->> 'correlation_id' AS corr, 1 AS prio, b.capability_id AS cap
      FROM public.decision_grant g
      JOIN public.grant_mode_binding b ON b.tenant_id = g.tenant_id AND b.grant_id = g.grant_id
      JOIN public.decision_record d ON d.tenant_id = g.tenant_id AND d.decision_id = g.decision_id
     WHERE g.tenant_id = public.console_tenant_required()
    UNION ALL
    SELECT q.correlation_id, 2, q.capability_id FROM public.confirmation_request q WHERE q.tenant_id = public.console_tenant_required()
    UNION ALL
    SELECT d.json ->> 'correlation_id', 3, (p.capabilities ->> 0)
      FROM public.decision_plan_inputs p JOIN public.decision_record d ON d.tenant_id = p.tenant_id AND d.decision_id = p.decision_id
     WHERE p.tenant_id = public.console_tenant_required() AND jsonb_array_length(p.capabilities) = 1
  ), best AS (
    SELECT corr, min(prio) AS prio FROM cand WHERE corr IS NOT NULL GROUP BY corr
  ), cap AS (
    SELECT c.corr, CASE WHEN count(DISTINCT c.cap) = 1 THEN min(c.cap) END AS capability
      FROM cand c JOIN best b ON b.corr = c.corr AND b.prio = c.prio GROUP BY c.corr
  ), chan AS (
    SELECT DISTINCT ON (a.correlation_id) a.correlation_id AS corr, a.json #>> '{source,channel}' AS channel
      FROM public.admitted_intent a WHERE a.tenant_id = public.console_tenant_required() ORDER BY a.correlation_id, a.version DESC
  ), pack AS (
    SELECT DISTINCT ON (d.json ->> 'correlation_id') d.json ->> 'correlation_id' AS corr, d.json ->> 'pack_version' AS pack_version
      FROM public.decision_record d WHERE d.tenant_id = public.console_tenant_required() ORDER BY d.json ->> 'correlation_id', d.created_at DESC
  ), md AS (
    SELECT DISTINCT ON (d.json ->> 'correlation_id') d.json ->> 'correlation_id' AS corr, b.effective_mode AS mode
      FROM public.decision_grant g
      JOIN public.grant_mode_binding b ON b.tenant_id = g.tenant_id AND b.grant_id = g.grant_id
      JOIN public.decision_record d ON d.tenant_id = g.tenant_id AND d.decision_id = g.decision_id
     WHERE g.tenant_id = public.console_tenant_required() ORDER BY d.json ->> 'correlation_id', g.created_at DESC
  )
  SELECT i.corr, cap.capability, chan.channel, pack.pack_version, md.mode
    FROM (SELECT DISTINCT n.correlation_id AS corr FROM public.investigation n WHERE n.tenant_id = public.console_tenant_required()) i
    LEFT JOIN cap ON cap.corr = i.corr LEFT JOIN chan ON chan.corr = i.corr LEFT JOIN pack ON pack.corr = i.corr LEFT JOIN md ON md.corr = i.corr
$$;
ALTER FUNCTION public.console_action_attrs() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_action_attrs() FROM PUBLIC;

CREATE FUNCTION public.console_analytics_actions_t(p_from timestamptz, p_to timestamptz, p_as_of timestamptz)
RETURNS TABLE (o_investigation_id text, o_correlation_id text, o_state text, o_requested_at timestamptz, o_updated_at timestamptz, o_channel text, o_capability text, o_pack_version text, o_mode text,
               o_first_decision_at timestamptz, o_allow_issued_at timestamptz, o_has_grant boolean, o_receipts integer, o_all_achieved boolean, o_latest_unknown boolean, o_first_achieved_at timestamptz,
               o_approval text, o_approval_requested_at timestamptz, o_approval_answered_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  IF p_as_of IS NULL THEN RAISE EXCEPTION 'console: the instant is needed' USING ERRCODE = 'invalid_parameter_value'; END IF;
  RETURN QUERY
  WITH a AS (SELECT * FROM public.console_action_attrs()),
  lv AS (
    SELECT DISTINCT ON (v.receipt_id) v.receipt_id, v.verdict FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant ORDER BY v.receipt_id, v.verified_at DESC, v.verdict_id DESC
  ), rc AS (
    -- every receipt of an action, whether or not a check ever reached it: a receipt with no verdict is NOT achieved (AGENT-21, INV-04)
    SELECT r.receipt_id, d.json ->> 'correlation_id' AS corr
      FROM public.execution_receipt r JOIN public.decision_grant g ON g.tenant_id = r.tenant_id AND g.grant_id = r.grant_id
      JOIN public.decision_record d ON d.tenant_id = g.tenant_id AND d.decision_id = g.decision_id WHERE r.tenant_id = v_tenant
  ), vs AS (
    SELECT rc.corr, count(*)::integer AS n, bool_and(COALESCE(lv.verdict, '') = 'ACHIEVED') AS all_ach, bool_or(lv.verdict = 'UNKNOWN') AS unk FROM rc LEFT JOIN lv ON lv.receipt_id = rc.receipt_id GROUP BY rc.corr
  ), fa AS (
    SELECT v.correlation_id AS corr, min(v.verified_at) AS at FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant AND v.verdict = 'ACHIEVED' GROUP BY v.correlation_id
  ), dec AS (
    SELECT d.json ->> 'correlation_id' AS corr, min(d.created_at) AS first_at,
           min(CASE WHEN d.outcome = 'ALLOW' THEN (d.json ->> 'issued_at')::timestamptz END) AS allow_at
      FROM public.decision_record d WHERE d.tenant_id = v_tenant GROUP BY d.json ->> 'correlation_id'
  ), gr AS (
    SELECT DISTINCT d.json ->> 'correlation_id' AS corr
      FROM public.decision_grant g JOIN public.decision_record d ON d.tenant_id = g.tenant_id AND d.decision_id = g.decision_id WHERE g.tenant_id = v_tenant
  ), ap AS (
    SELECT DISTINCT ON (q.correlation_id) q.correlation_id AS corr, q.requested_at, an.response, an.answered_at,
           CASE WHEN an.confirmation_request_id IS NOT NULL THEN an.response
                WHEN ex.confirmation_request_id IS NOT NULL OR q.expires_at <= p_as_of THEN 'EXPIRED'
                ELSE 'WAITING' END AS st
      FROM public.confirmation_request q
      LEFT JOIN public.confirmation_answer an ON an.tenant_id = q.tenant_id AND an.confirmation_request_id = q.confirmation_request_id
      LEFT JOIN public.confirmation_expiry ex ON ex.tenant_id = q.tenant_id AND ex.confirmation_request_id = q.confirmation_request_id
     WHERE q.tenant_id = v_tenant
       AND NOT EXISTS (SELECT 1 FROM public.confirmation_request n WHERE n.tenant_id = q.tenant_id AND n.supersedes_request_id = q.confirmation_request_id)
     ORDER BY q.correlation_id, q.requested_at DESC
  )
  SELECT i.investigation_id, i.correlation_id, i.state, e.at, i.updated_at, a.channel, a.capability, a.pack_version, a.mode, dec.first_at, dec.allow_at, (gr.corr IS NOT NULL),
         COALESCE(vs.n, 0), vs.all_ach, vs.unk, fa.at, COALESCE(ap.st, 'NONE'), ap.requested_at, ap.answered_at
    FROM public.investigation i
    LEFT JOIN public.record_event e ON e.tenant_id = i.tenant_id AND e.event_id = i.input_received_ref
    LEFT JOIN a ON a.correlation_id = i.correlation_id
    LEFT JOIN vs ON vs.corr = i.correlation_id LEFT JOIN fa ON fa.corr = i.correlation_id LEFT JOIN dec ON dec.corr = i.correlation_id
    LEFT JOIN gr ON gr.corr = i.correlation_id LEFT JOIN ap ON ap.corr = i.correlation_id
   WHERE i.tenant_id = v_tenant
     AND ((e.at >= p_from AND e.at < p_to) OR (i.state IN ('COMPLETED', 'REJECTED', 'ESCALATED', 'EXPIRED') AND i.updated_at >= p_from AND i.updated_at < p_to))
   ORDER BY i.investigation_id;
END $$;
ALTER FUNCTION public.console_analytics_actions_t(timestamptz, timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_analytics_actions_t(timestamptz, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_analytics_actions_t(timestamptz, timestamptz, timestamptz) TO console_read;

CREATE FUNCTION public.console_decisions_t(p_from timestamptz, p_to timestamptz)
RETURNS TABLE (o_decision_id text, o_correlation_id text, o_created_at timestamptz, o_outcome text, o_reasons text[], o_pack_version text, o_capability text, o_channel text, o_mode text, o_sla_phase text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  RETURN QUERY
  WITH a AS (SELECT * FROM public.console_action_attrs())
  SELECT d.decision_id, d.json ->> 'correlation_id', d.created_at, d.outcome,
         COALESCE((SELECT array_agg(r.code ORDER BY r.ord) FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(d.json -> 'reason_codes') = 'array' THEN d.json -> 'reason_codes' ELSE '[]'::jsonb END) WITH ORDINALITY r(code, ord)), ARRAY[]::text[]),
         d.json ->> 'pack_version', a.capability, a.channel, a.mode, p.sla_phase
    FROM public.decision_record d
    LEFT JOIN a ON a.correlation_id = d.json ->> 'correlation_id'
    LEFT JOIN public.decision_plan_inputs p ON p.tenant_id = d.tenant_id AND p.decision_id = d.decision_id
   WHERE d.tenant_id = v_tenant AND d.created_at >= p_from AND d.created_at < p_to
   ORDER BY d.created_at, d.decision_id;
END $$;
ALTER FUNCTION public.console_decisions_t(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_decisions_t(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_decisions_t(timestamptz, timestamptz) TO console_read;

CREATE FUNCTION public.console_receipts_t(p_from timestamptz, p_to timestamptz)
RETURNS TABLE (o_receipt_id text, o_state text, o_action text, o_dispatched_at timestamptz, o_latest_verdict text, o_latest_verified_at timestamptz, o_unknown_at timestamptz[], o_capability text, o_channel text, o_pack_version text, o_mode text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  RETURN QUERY
  WITH a AS (SELECT * FROM public.console_action_attrs()),
  lv AS (
    SELECT DISTINCT ON (v.receipt_id) v.receipt_id, v.correlation_id AS corr, v.verdict, v.verified_at FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant ORDER BY v.receipt_id, v.verified_at DESC, v.verdict_id DESC
  ), fu AS (
    SELECT v.receipt_id, array_agg(v.verified_at ORDER BY v.verified_at) AS ats FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant AND v.verdict = 'UNKNOWN' GROUP BY v.receipt_id
  )
  SELECT r.receipt_id, r.execution_state, r.logical_action, r.dispatched_at, lv.verdict, lv.verified_at, fu.ats, a.capability, a.channel, a.pack_version, a.mode
    FROM public.execution_receipt r
    LEFT JOIN lv ON lv.receipt_id = r.receipt_id LEFT JOIN fu ON fu.receipt_id = r.receipt_id LEFT JOIN a ON a.correlation_id = lv.corr
   WHERE r.tenant_id = v_tenant
     AND ((r.dispatched_at >= p_from AND r.dispatched_at < p_to) OR EXISTS (SELECT 1 FROM unnest(fu.ats) u WHERE u >= p_from AND u < p_to) OR (lv.verified_at >= p_from AND lv.verified_at < p_to)
          OR COALESCE(lv.verdict, CASE WHEN r.execution_state = 'OUTCOME_UNKNOWN' THEN 'UNKNOWN' END) = 'UNKNOWN')
   ORDER BY r.receipt_id;
END $$;
ALTER FUNCTION public.console_receipts_t(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_receipts_t(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_receipts_t(timestamptz, timestamptz) TO console_read;

CREATE FUNCTION public.console_approvals_t(p_from timestamptz, p_to timestamptz, p_as_of timestamptz)
RETURNS TABLE (o_request_id text, o_requested_at timestamptz, o_expires_at timestamptz, o_state text, o_answered_at timestamptz, o_capability text, o_channel text, o_pack_version text, o_mode text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  IF p_as_of IS NULL THEN RAISE EXCEPTION 'console: the instant is needed' USING ERRCODE = 'invalid_parameter_value'; END IF;
  RETURN QUERY
  WITH a AS (SELECT * FROM public.console_action_attrs())
  SELECT q.confirmation_request_id, q.requested_at, q.expires_at,
         CASE WHEN an.confirmation_request_id IS NOT NULL THEN an.response
              WHEN ex.confirmation_request_id IS NOT NULL OR q.expires_at <= p_as_of THEN 'EXPIRED'
              ELSE 'WAITING' END,
         an.answered_at, COALESCE(a.capability, q.capability_id), a.channel, a.pack_version, a.mode
    FROM public.confirmation_request q
    LEFT JOIN public.confirmation_answer an ON an.tenant_id = q.tenant_id AND an.confirmation_request_id = q.confirmation_request_id
    LEFT JOIN public.confirmation_expiry ex ON ex.tenant_id = q.tenant_id AND ex.confirmation_request_id = q.confirmation_request_id
    LEFT JOIN a ON a.correlation_id = q.correlation_id
   WHERE q.tenant_id = v_tenant
     AND NOT EXISTS (SELECT 1 FROM public.confirmation_request n WHERE n.tenant_id = q.tenant_id AND n.supersedes_request_id = q.confirmation_request_id)
     AND ((q.requested_at >= p_from AND q.requested_at < p_to)
          OR (an.answered_at >= p_from AND an.answered_at < p_to)
          OR (an.confirmation_request_id IS NULL AND q.expires_at >= p_from AND q.expires_at < p_to)
          OR (an.confirmation_request_id IS NULL AND ex.confirmation_request_id IS NULL AND q.expires_at > p_as_of))
   ORDER BY q.expires_at, q.confirmation_request_id;
END $$;
ALTER FUNCTION public.console_approvals_t(timestamptz, timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_approvals_t(timestamptz, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_approvals_t(timestamptz, timestamptz, timestamptz) TO console_read;

CREATE FUNCTION public.console_handoff_facts_t(p_from timestamptz, p_to timestamptz)
RETURNS TABLE (o_at timestamptz, o_mode text, o_opened_at timestamptz, o_capability text, o_channel text, o_pack_version text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  RETURN QUERY
  WITH a AS (SELECT * FROM public.console_action_attrs())
  SELECT h.at, h.payload ->> 'mode', h.opened_at, a.capability, a.channel, a.pack_version
    FROM public.handoff_item h LEFT JOIN a ON a.correlation_id = h.correlation_id
   WHERE h.tenant_id = v_tenant AND ((h.at >= p_from AND h.at < p_to) OR (h.opened_at >= p_from AND h.opened_at < p_to))
   ORDER BY h.seq;
END $$;
ALTER FUNCTION public.console_handoff_facts_t(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_handoff_facts_t(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_handoff_facts_t(timestamptz, timestamptz) TO console_read;

CREATE FUNCTION public.console_exposure_t(p_from timestamptz, p_to timestamptz)
RETURNS TABLE (o_unit text, o_magnitude bigint, o_released boolean, o_achieved_at timestamptz, o_capability text, o_channel text, o_pack_version text, o_mode text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  PERFORM public.console_window_ok(p_from, p_to);
  RETURN QUERY
  WITH a AS (SELECT * FROM public.console_action_attrs()),
  lv AS (
    SELECT DISTINCT ON (v.receipt_id) v.receipt_id, v.verdict, v.verified_at FROM public.outcome_verdict v WHERE v.tenant_id = v_tenant ORDER BY v.receipt_id, v.verified_at DESC, v.verdict_id DESC
  ), ach AS (
    SELECT g.decision_id, min(lv.verified_at) AS at, count(*) AS n, bool_and(COALESCE(lv.verdict, '') = 'ACHIEVED') AS all_ach
      FROM public.decision_grant g JOIN public.execution_receipt r ON r.tenant_id = g.tenant_id AND r.grant_id = g.grant_id LEFT JOIN lv ON lv.receipt_id = r.receipt_id
     WHERE g.tenant_id = v_tenant GROUP BY g.decision_id
  )
  SELECT x.unit, x.magnitude, (rel.decision_id IS NOT NULL), CASE WHEN ach.all_ach THEN ach.at END, a.capability, a.channel, a.pack_version, a.mode
    FROM public.exposure_entry x
    JOIN public.decision_record d ON d.tenant_id = x.tenant_id AND d.decision_id = x.decision_id
    LEFT JOIN public.exposure_release rel ON rel.tenant_id = x.tenant_id AND rel.decision_id = x.decision_id
    LEFT JOIN ach ON ach.decision_id = x.decision_id
    LEFT JOIN a ON a.correlation_id = d.json ->> 'correlation_id'
   WHERE x.tenant_id = v_tenant AND x.unit ~ '^[A-Z]{3}$'
     AND ((x.recorded_at >= p_from AND x.recorded_at < p_to) OR (ach.all_ach AND ach.at >= p_from AND ach.at < p_to) OR rel.decision_id IS NULL)
   ORDER BY x.unit, x.decision_id;
END $$;
ALTER FUNCTION public.console_exposure_t(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_exposure_t(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_exposure_t(timestamptz, timestamptz) TO console_read;

CREATE FUNCTION public.console_exposure_limits_t() RETURNS TABLE (o_unit text, o_limit bigint, o_other_units bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
  WITH o AS (SELECT count(*) AS n FROM public.exposure_envelope x WHERE x.tenant_id = v_tenant AND x.unit !~ '^[A-Z]{3}$'),
       c AS (SELECT x.unit, x.limit_magnitude FROM public.exposure_envelope x WHERE x.tenant_id = v_tenant AND x.unit ~ '^[A-Z]{3}$')
  SELECT c.unit, c.limit_magnitude, o.n FROM c CROSS JOIN o
  UNION ALL
  SELECT NULL::text, NULL::bigint, o.n FROM o WHERE NOT EXISTS (SELECT 1 FROM c)
  ORDER BY 1;
END $$;
ALTER FUNCTION public.console_exposure_limits_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_exposure_limits_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_exposure_limits_t() TO console_read;

CREATE FUNCTION public.console_versions_t(p_from timestamptz, p_to timestamptz)
RETURNS TABLE (o_at timestamptz, o_kind text, o_capability text, o_mode_word text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  PERFORM public.console_window_ok(p_from, p_to);
  RETURN QUERY
  SELECT u.at, u.kind, u.cap, u.word FROM (
    SELECT p.published_at AS at, 'POLICY'::text AS kind, NULL::text AS cap, NULL::text AS word FROM public.policy_publication p WHERE p.tenant_id = v_tenant
    UNION ALL
    SELECT s.bound_at, 'PACK', NULL, NULL FROM public.tenant_pack_set s WHERE s.tenant_id = v_tenant
    UNION ALL
    SELECT c.changed_at, 'MODE', c.capability_id, CASE WHEN c.write_mode = 'OFF' AND NOT c.read_enabled THEN 'OFF' WHEN c.write_mode = 'OFF' THEN 'READ' ELSE c.write_mode END
      FROM public.capability_mode_config c WHERE c.tenant_id = v_tenant AND c.segment = ''
  ) u WHERE u.at >= p_from AND u.at < p_to ORDER BY u.at, u.kind, u.cap;
END $$;
ALTER FUNCTION public.console_versions_t(timestamptz, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_versions_t(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_versions_t(timestamptz, timestamptz) TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
