-- 0095: the one send of a handoff, and the one ops alert that ends it (EXE-18; REQ-TRU-010, REQ-EXE-006, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-12, INV-30; A1852, A1869, A1881,
-- DEC-2026-12-24-rulings-a1850-a1876). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0095 follows 0094 in this task's block; the later to
-- merge renumbers (A34).
--
-- handoff_delivery: one row for a handoff that goes to a connector, naming the one grant that may ever be executed for it. Two workers may each be given a grant; the first row wins, and the other grant expires
--   unused. A row is never changed, so a retry, a crash or a second start finds the same grant, and a grant is spent once (INV-03): a second message has no way to be sent.
-- handoff_alert: one row for a handoff whose delivery ended without proof of arrival, with its OPS_ALERT_RAISED Record event. No automatic work is done on such a handoff again (A1881).
--
-- Everything else about a delivery (was the grant voided, spent, answered, verified) is read from the Record and stored nowhere twice.

CREATE TABLE public.handoff_delivery (
  tenant_id   text NOT NULL REFERENCES public.tenant (tenant_id),
  handoff_ref text NOT NULL CHECK (handoff_ref ~ '^hof_[0-9A-Za-z]{2,32}$'),
  decision_id text NOT NULL,
  grant_id    text NOT NULL,
  -- the primary key is the one index of the one query path (which grant is this handoff's?) and makes the choice once-only
  CONSTRAINT handoff_delivery_pkey PRIMARY KEY (tenant_id, handoff_ref),
  CONSTRAINT handoff_delivery_grant_key UNIQUE (tenant_id, grant_id)
);

CREATE TABLE public.handoff_alert (
  tenant_id   text        NOT NULL REFERENCES public.tenant (tenant_id),
  handoff_ref text        NOT NULL CHECK (handoff_ref ~ '^hof_[0-9A-Za-z]{2,32}$'),
  status      text        NOT NULL CHECK (status IN ('FAILED', 'UNKNOWN', 'HELD_SENDING_STOPPED', 'NOT_CONFIGURED')),
  event_id    text        NOT NULL,
  raised_at   timestamptz NOT NULL,
  -- the primary key is the one index of the one query path (did this handoff's delivery end?) and makes the alert once-only
  CONSTRAINT handoff_alert_pkey PRIMARY KEY (tenant_id, handoff_ref),
  CONSTRAINT handoff_alert_event_key UNIQUE (tenant_id, event_id)
);

GRANT CREATE ON SCHEMA public TO record_append;

-- The row is true, for every writer: the decision is Trust's ALLOW that follows this handoff, and the grant is that decision's. The setting and the mode are read again by Execution before it sends (0094).
CREATE FUNCTION public.handoff_delivery_bound() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM public.handoff_step_t(NEW.decision_id) s
                   JOIN public.record_event g ON g.tenant_id = NEW.tenant_id AND g.event_type = 'GRANT_ISSUED' AND g.object_ref = NEW.grant_id AND g.written_by = 'core-trust'
                   WHERE s.o_handoff_ref = NEW.handoff_ref AND g.payload ->> 'decision_id' = NEW.decision_id) THEN
    RAISE EXCEPTION 'handoff delivery: the grant is not one that Trust issued for this handoff' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.handoff_delivery_bound() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_delivery_bound() FROM PUBLIC;

-- The row says what its event says, and its time is the event's.
CREATE FUNCTION public.handoff_alert_bound() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  SELECT e.at INTO NEW.raised_at FROM public.record_event e JOIN public.handoff_disposition(NEW.handoff_ref) d ON d.o_correlation_id = e.correlation_id
    WHERE e.tenant_id = NEW.tenant_id AND e.event_id = NEW.event_id AND e.event_type = 'OPS_ALERT_RAISED' AND e.written_by = 'core-workflows' AND e.object_ref = NEW.handoff_ref
      AND e.payload ->> 'handoff_ref' = NEW.handoff_ref AND e.payload ->> 'status' = NEW.status AND d.o_mode IS DISTINCT FROM 'SHADOW';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'handoff alert: an alert is stored only with its own OPS_ALERT_RAISED Record event about a handoff of the tenant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.handoff_alert_bound() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_alert_bound() FROM PUBLIC;

-- What the Record says of the one grant of a handoff, for the login's own tenant. No row when the grant is not on the Record as Trust's. Each member is NULL (or false) until the event is there.
-- Indexes: record_event_type_object_idx (0067) and, for the verdict, record_event_correlation_idx (0001).
CREATE FUNCTION public.handoff_grant_progress_t(p_grant_id text) RETURNS TABLE (o_expires_at timestamptz, o_void_reason text, o_spent boolean, o_receipt_id text, o_verdict text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN QUERY SELECT (g.payload ->> 'expires_at')::timestamptz,
      (SELECT v.payload ->> 'reason' FROM public.record_event v WHERE v.tenant_id = v_tenant AND v.event_type = 'GRANT_VOIDED' AND v.object_ref = p_grant_id AND v.written_by = 'core-execution' ORDER BY v.seq LIMIT 1),
      EXISTS (SELECT 1 FROM public.record_event s WHERE s.tenant_id = v_tenant AND s.event_type = 'GRANT_SPENT' AND s.object_ref = p_grant_id AND s.written_by = 'core-execution'),
      r.id,
      (SELECT o.payload -> 'verdict' ->> 'verdict' FROM public.record_event o WHERE o.tenant_id = v_tenant AND o.correlation_id = g.correlation_id AND o.event_type = 'VERDICT' AND o.written_by = 'core-outcome'
          AND o.payload -> 'verdict' ->> 'receipt_id' = r.id ORDER BY o.seq DESC LIMIT 1)
    FROM public.record_event g
    LEFT JOIN LATERAL (SELECT c.payload ->> 'receipt_id' AS id FROM public.record_event c
        WHERE c.tenant_id = v_tenant AND c.event_type = 'RECEIPT' AND c.object_ref = p_grant_id AND c.written_by = 'core-execution' ORDER BY c.seq LIMIT 1) r ON true
    WHERE g.tenant_id = v_tenant AND g.event_type = 'GRANT_ISSUED' AND g.object_ref = p_grant_id AND g.written_by = 'core-trust';
END $$;
ALTER FUNCTION public.handoff_grant_progress_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_grant_progress_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_grant_progress_t(text) TO orchestrator_rw;
GRANT EXECUTE ON FUNCTION public.handoff_binding_t(text) TO orchestrator_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;

CREATE TRIGGER handoff_delivery_bound BEFORE INSERT ON public.handoff_delivery FOR EACH ROW EXECUTE FUNCTION public.handoff_delivery_bound();
CREATE TRIGGER handoff_delivery_immutable BEFORE UPDATE OR DELETE ON public.handoff_delivery FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER handoff_delivery_no_truncate BEFORE TRUNCATE ON public.handoff_delivery FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.handoff_delivery ENABLE ALWAYS TRIGGER handoff_delivery_bound;
ALTER TABLE public.handoff_delivery ENABLE ALWAYS TRIGGER handoff_delivery_immutable;
ALTER TABLE public.handoff_delivery ENABLE ALWAYS TRIGGER handoff_delivery_no_truncate;
CREATE TRIGGER handoff_alert_bound BEFORE INSERT ON public.handoff_alert FOR EACH ROW EXECUTE FUNCTION public.handoff_alert_bound();
CREATE TRIGGER handoff_alert_immutable BEFORE UPDATE OR DELETE ON public.handoff_alert FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER handoff_alert_no_truncate BEFORE TRUNCATE ON public.handoff_alert FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.handoff_alert ENABLE ALWAYS TRIGGER handoff_alert_bound;
ALTER TABLE public.handoff_alert ENABLE ALWAYS TRIGGER handoff_alert_immutable;
ALTER TABLE public.handoff_alert ENABLE ALWAYS TRIGGER handoff_alert_no_truncate;

-- The orchestrator's own tenant login writes both and reads the setting a handoff is bound to. No other power holds a privilege.
REVOKE ALL ON public.handoff_delivery, public.handoff_alert FROM PUBLIC;
GRANT SELECT, INSERT ON public.handoff_delivery, public.handoff_alert TO orchestrator_rw;
ALTER TABLE public.handoff_delivery ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.handoff_alert ENABLE ROW LEVEL SECURITY;
CREATE POLICY handoff_delivery_read ON public.handoff_delivery FOR SELECT TO orchestrator_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY handoff_delivery_write ON public.handoff_delivery FOR INSERT TO orchestrator_rw WITH CHECK (tenant_id = decision_login_tenant());
CREATE POLICY handoff_alert_read ON public.handoff_alert FOR SELECT TO orchestrator_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY handoff_alert_write ON public.handoff_alert FOR INSERT TO orchestrator_rw WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE public.handoff_delivery FORCE ROW LEVEL SECURITY;
ALTER TABLE public.handoff_alert FORCE ROW LEVEL SECURITY;
GRANT SELECT ON public.handoff_setting TO orchestrator_rw;
CREATE POLICY handoff_setting_orchestrator_read ON public.handoff_setting FOR SELECT TO orchestrator_rw USING (tenant_id = decision_login_tenant());
