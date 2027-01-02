-- 0234: what the console's approvals and actions screens read (UI-08 slice 4; REQ-UI-003, REQ-SEC-004, REQ-AUD-001, REQ-TRU-017; INV-04, INV-12, INV-25, AGENT-13, AGENT-21; A1901 items 4 and 6, A1903, A2028;
-- docs/design/operator-console.md sections 4 and 8). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- PLACEHOLDER NUMBER: the next free number above main's highest (0216) at the time of writing; the later pull request to merge renumbers (A34, A2008), and `Migrate` accepts a gap.
--
-- Nothing new is stored. Two functions, both for console_read only, both of the login's OWN tenant (console_login_tenant(), migration 0100) and neither takes a tenant:
--   * console_approvals_t(p_filter, p_request, p_after_at, p_after_id, p_limit)  the confirmation requests of the tenant with their stored approval packet (text and hash, which the page's backend
--       re-checks), the one answer if there is one, whether the request expired, whether a newer request replaced it, and what the action did after: the action's state and the Record's last verdict. A request
--       that a newer one replaced is left out (the newer one stands for the action). The request's own stored binding_hash comes with it (one scalar, never shown on a page): the console tells the enterprise's identity provider, with the approver's step-up, which request the approver token must be bound to (A2305). WAITING: not answered, not expired, not replaced, soonest expiry first. ALL: newest first. ONE: the request named.
--   * console_actions_t(p_ref, p_after_at, p_after_id, p_limit)  the investigations of the tenant, newest change first, each with the facts of the Record that say how far it got: the first time of each event
--       the timeline names, the latest decision (its outcome, mode and first reason code), the latest verdict, the capability the action names and the masked target of its approval packet. NO payload, no
--       event body, no hash and no subject leaves: each column is one scalar the function picked out.
-- They are SECURITY DEFINER functions owned by record_append, which already reads these tables for the calling login's own tenant by decision_login_tenant() (0018, 0061). The owner is given a column list of
-- SELECT and one tenant-bound policy for the console's login on each table it did not have one for. console_read itself gains no privilege on any table and no EXECUTE on any other function (the matrix of
-- platform/db/console_read_test.go). record_event and decision_record already carry a policy that matches a console login (decision_login_tenant() maps any tenant login by session_user).

GRANT CREATE ON SCHEMA public TO record_append;

GRANT SELECT (correlation_id, requested_at, binding_hash) ON public.confirmation_request TO record_append;
GRANT SELECT (response, answered_at) ON public.confirmation_answer TO record_append;
GRANT SELECT (tenant_id, confirmation_request_id) ON public.confirmation_expiry TO record_append;
CREATE POLICY confirmation_expiry_console_read ON public.confirmation_expiry FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (tenant_id, confirmation_request_id, packet_hash, packet_json) ON public.approval_packet TO record_append;
CREATE POLICY approval_packet_console_read ON public.approval_packet FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
GRANT SELECT (state, updated_at) ON public.investigation TO record_append;

CREATE FUNCTION public.console_approvals_t(p_filter text, p_request text, p_after_at timestamptz, p_after_id text, p_limit integer)
RETURNS TABLE (o_now timestamptz, o_request_id text, o_correlation_id text, o_capability text, o_requested_at timestamptz, o_expires_at timestamptz, o_packet_hash text, o_packet_json text,
               o_response text, o_answered_at timestamptz, o_expired boolean, o_investigation_id text, o_investigation_state text, o_verdict text, o_dispatched boolean, o_slot_unknown boolean, o_binding_hash text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_filter IS NULL OR p_filter NOT IN ('WAITING', 'ALL', 'ONE') OR p_limit IS NULL OR p_limit < 1 OR p_limit > 1000 THEN
    RAISE EXCEPTION 'console: the filter and the page size are not valid' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  IF p_filter = 'ONE' AND (p_request IS NULL OR p_request !~ '^cfr_[0-9A-Za-z]{2,32}$') THEN
    RAISE EXCEPTION 'console: the request is not a confirmation request ID' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY
  SELECT now(), r.confirmation_request_id, r.correlation_id, r.capability_id, r.requested_at, r.expires_at, p.packet_hash, p.packet_json, a.response, a.answered_at,
         (a.response IS NULL AND (x.confirmation_request_id IS NOT NULL OR r.expires_at <= now())), i.investigation_id, i.state,
         vc.verdict,
         EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = r.correlation_id AND e.event_type IN ('DISPATCH_ATTEMPTED', 'RECEIPT')),
         EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = r.correlation_id AND e.event_type = 'EFFECT_SLOT_UNKNOWN'),
         r.binding_hash
    FROM public.confirmation_request r
    LEFT JOIN public.approval_packet p ON p.tenant_id = r.tenant_id AND p.confirmation_request_id = r.confirmation_request_id
    LEFT JOIN public.confirmation_answer a ON a.tenant_id = r.tenant_id AND a.confirmation_request_id = r.confirmation_request_id
    LEFT JOIN LATERAL (WITH vs AS (SELECT COALESCE(e.payload -> 'verdict' ->> 'receipt_id', e.payload ->> 'receipt_id') AS rid, COALESCE(e.payload -> 'verdict' ->> 'verdict', e.payload ->> 'verdict') AS verdict, e.seq
                                    FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = r.correlation_id AND e.event_type = 'VERDICT'),
                            lv AS (SELECT DISTINCT ON (vs.rid) vs.rid, vs.verdict, vs.seq FROM vs WHERE vs.rid IS NOT NULL ORDER BY vs.rid, vs.seq DESC),
                            rs AS (SELECT e.payload ->> 'receipt_id' AS rid FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = r.correlation_id AND e.event_type = 'RECEIPT' AND e.payload ? 'receipt_id'
                                   UNION SELECT lv.rid FROM lv)
                       SELECT CASE WHEN (SELECT count(*) FROM vs WHERE vs.rid IS NULL) > 0 THEN NULL
                                   WHEN EXISTS (SELECT 1 FROM lv WHERE lv.verdict <> 'ACHIEVED') THEN (SELECT lv.verdict FROM lv WHERE lv.verdict <> 'ACHIEVED' ORDER BY lv.seq DESC LIMIT 1)
                                   WHEN (SELECT count(*) FROM rs) = 0 THEN NULL
                                   WHEN EXISTS (SELECT 1 FROM rs LEFT JOIN lv ON lv.rid = rs.rid WHERE lv.verdict IS NULL) THEN NULL
                                   WHEN (SELECT count(*) FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = r.correlation_id AND e.event_type = 'DISPATCH_ATTEMPTED') > (SELECT count(*) FROM rs) THEN NULL
                                   ELSE 'ACHIEVED' END AS verdict) vc ON true
    LEFT JOIN public.confirmation_expiry x ON x.tenant_id = r.tenant_id AND x.confirmation_request_id = r.confirmation_request_id
    LEFT JOIN LATERAL (SELECT min(v.investigation_id) AS investigation_id, min(v.state) AS state FROM public.investigation v
                         WHERE v.tenant_id = v_tenant AND v.correlation_id = r.correlation_id HAVING count(*) = 1) i ON true
    WHERE r.tenant_id = v_tenant
      AND NOT EXISTS (SELECT 1 FROM public.confirmation_request n WHERE n.tenant_id = r.tenant_id AND n.supersedes_request_id = r.confirmation_request_id)
      AND CASE p_filter
            WHEN 'ONE' THEN r.confirmation_request_id = p_request
            WHEN 'WAITING' THEN a.response IS NULL AND x.confirmation_request_id IS NULL AND r.expires_at > now()
                                AND (p_after_at IS NULL OR (r.expires_at, r.confirmation_request_id) > (p_after_at, p_after_id))
            ELSE p_after_at IS NULL OR (r.requested_at, r.confirmation_request_id) < (p_after_at, p_after_id)
          END
    ORDER BY CASE WHEN p_filter = 'WAITING' THEN r.expires_at END ASC, CASE WHEN p_filter = 'WAITING' THEN r.confirmation_request_id END ASC,
             CASE WHEN p_filter <> 'WAITING' THEN r.requested_at END DESC, CASE WHEN p_filter <> 'WAITING' THEN r.confirmation_request_id END DESC
    LIMIT p_limit;
END $$;
ALTER FUNCTION public.console_approvals_t(text, text, timestamptz, text, integer) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_approvals_t(text, text, timestamptz, text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_approvals_t(text, text, timestamptz, text, integer) TO console_read;

CREATE FUNCTION public.console_actions_t(p_ref text, p_after_at timestamptz, p_after_id text, p_limit integer)
RETURNS TABLE (o_now timestamptz, o_action_ref text, o_state text, o_updated_at timestamptz, o_started_at timestamptz, o_capability text, o_target_masked text,
               o_understood_at timestamptz, o_gate_refused_at timestamptz, o_evidence_at timestamptz, o_decision_at timestamptz, o_decision_outcome text, o_decision_mode text, o_decision_reason text,
               o_approval_requested_at timestamptz, o_approval_response text, o_approval_answered_at timestamptz, o_approval_expired boolean,
               o_grant_at timestamptz, o_grant_void_at timestamptz, o_dispatch_at timestamptz, o_slot_unknown_at timestamptz, o_verdict_at timestamptz, o_verdict text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_limit IS NULL OR p_limit < 1 OR p_limit > 1000 OR (p_ref IS NOT NULL AND p_ref !~ '^inv_[0-9A-Za-z]{2,32}$') THEN
    RAISE EXCEPTION 'console: the page size or the action is not valid' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY
  SELECT now(), i.investigation_id, i.state, i.updated_at, ev.first_at,
         (SELECT e.payload ->> 'capability_id' FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id AND e.payload ? 'capability_id' ORDER BY e.seq DESC LIMIT 1),
         (SELECT p.packet_json::jsonb -> 'action' ->> 'target' FROM public.confirmation_request r JOIN public.approval_packet p ON p.tenant_id = r.tenant_id AND p.confirmation_request_id = r.confirmation_request_id
            WHERE r.tenant_id = v_tenant AND r.correlation_id = i.correlation_id ORDER BY r.requested_at DESC LIMIT 1),
         ev.understood_at, ev.gate_refused_at, ev.evidence_at, d.at, d.outcome, d.mode, d.reason,
         ev.approval_requested_at, ap.response, ap.answered_at, ap.expired,
         ev.grant_at, ev.grant_void_at, ev.dispatch_at, ev.slot_unknown_at, vd.at, vc.verdict
    FROM public.investigation i
    LEFT JOIN LATERAL (SELECT min(e.at) AS first_at,
                              min(e.at) FILTER (WHERE e.event_type = 'INTENT_ADMITTED') AS understood_at,
                              min(e.at) FILTER (WHERE e.event_type = 'INTENT_REJECTED_AT_GATE') AS gate_refused_at,
                              min(e.at) FILTER (WHERE e.event_type = 'EVIDENCE_READ') AS evidence_at,
                              min(e.at) FILTER (WHERE e.event_type = 'CONFIRMATION_REQUESTED') AS approval_requested_at,
                              min(e.at) FILTER (WHERE e.event_type = 'GRANT_ISSUED') AS grant_at,
                              min(e.at) FILTER (WHERE e.event_type = 'GRANT_VOIDED') AS grant_void_at,
                              min(e.at) FILTER (WHERE e.event_type IN ('DISPATCH_ATTEMPTED', 'RECEIPT')) AS dispatch_at,
                              min(e.at) FILTER (WHERE e.event_type = 'EFFECT_SLOT_UNKNOWN') AS slot_unknown_at
                         FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id) ev ON true
    LEFT JOIN LATERAL (SELECT e.at, e.payload ->> 'decision_outcome' AS outcome, e.payload ->> 'mode' AS mode, e.payload -> 'reason_codes' ->> 0 AS reason
                         FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id AND e.event_type = 'DECISION_MADE'
                          AND NOT e.payload ? 'disposition_decision_id' ORDER BY e.seq DESC LIMIT 1) d ON true
    LEFT JOIN LATERAL (SELECT max(e.at) AS at FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id AND e.event_type = 'VERDICT') vd ON true
    LEFT JOIN LATERAL (WITH vs AS (SELECT COALESCE(e.payload -> 'verdict' ->> 'receipt_id', e.payload ->> 'receipt_id') AS rid, COALESCE(e.payload -> 'verdict' ->> 'verdict', e.payload ->> 'verdict') AS verdict, e.seq
                                    FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id AND e.event_type = 'VERDICT'),
                            lv AS (SELECT DISTINCT ON (vs.rid) vs.rid, vs.verdict, vs.seq FROM vs WHERE vs.rid IS NOT NULL ORDER BY vs.rid, vs.seq DESC),
                            rs AS (SELECT e.payload ->> 'receipt_id' AS rid FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id AND e.event_type = 'RECEIPT' AND e.payload ? 'receipt_id'
                                   UNION SELECT lv.rid FROM lv)
                       SELECT CASE WHEN (SELECT count(*) FROM vs WHERE vs.rid IS NULL) > 0 THEN NULL
                                   WHEN EXISTS (SELECT 1 FROM lv WHERE lv.verdict <> 'ACHIEVED') THEN (SELECT lv.verdict FROM lv WHERE lv.verdict <> 'ACHIEVED' ORDER BY lv.seq DESC LIMIT 1)
                                   WHEN (SELECT count(*) FROM rs) = 0 THEN NULL
                                   WHEN EXISTS (SELECT 1 FROM rs LEFT JOIN lv ON lv.rid = rs.rid WHERE lv.verdict IS NULL) THEN NULL
                                   WHEN (SELECT count(*) FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.correlation_id = i.correlation_id AND e.event_type = 'DISPATCH_ATTEMPTED') > (SELECT count(*) FROM rs) THEN NULL
                                   ELSE 'ACHIEVED' END AS verdict) vc ON true
    LEFT JOIN LATERAL (SELECT a.response, a.answered_at, (a.response IS NULL AND (x.confirmation_request_id IS NOT NULL OR r.expires_at <= now())) AS expired
                         FROM public.confirmation_request r
                         LEFT JOIN public.confirmation_answer a ON a.tenant_id = r.tenant_id AND a.confirmation_request_id = r.confirmation_request_id
                         LEFT JOIN public.confirmation_expiry x ON x.tenant_id = r.tenant_id AND x.confirmation_request_id = r.confirmation_request_id
                        WHERE r.tenant_id = v_tenant AND r.correlation_id = i.correlation_id ORDER BY r.requested_at DESC, r.confirmation_request_id DESC LIMIT 1) ap ON true
    WHERE i.tenant_id = v_tenant AND (p_ref IS NULL OR i.investigation_id = p_ref)
      AND (p_after_at IS NULL OR (i.updated_at, i.investigation_id) < (p_after_at, p_after_id))
    ORDER BY i.updated_at DESC, i.investigation_id DESC
    LIMIT p_limit;
END $$;
ALTER FUNCTION public.console_actions_t(text, timestamptz, text, integer) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_actions_t(text, timestamptz, text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_actions_t(text, timestamptz, text, integer) TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;

-- The query paths: a tenant's investigations newest change first, and a tenant's requests by correlation and by expiry. (The Record's correlation index is 0001's.)
CREATE INDEX investigation_console_idx ON public.investigation (tenant_id, updated_at DESC, investigation_id DESC);
CREATE INDEX confirmation_request_console_idx ON public.confirmation_request (tenant_id, requested_at DESC, confirmation_request_id DESC);
CREATE INDEX confirmation_request_correlation_idx ON public.confirmation_request (tenant_id, correlation_id);
