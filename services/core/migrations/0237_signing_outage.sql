-- 0237: what a signing outage refused, kept until its one summary Record event is written (SEC-24; A2133, A2139, A2141, A2018; REQ-AUD-001, REQ-SEC-001, REQ-SEC-004; INV-07; SoT v1.18 §47.4). Forward-only: never edited after merge.
-- Number: this was a PLACEHOLDER (0150) until it took the next free number after 0236 (A2008, A2304: the first to merge keeps its number; the later renumbers). `Migrate` accepts a gap and a number that arrives after a higher one.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- Why a table, and not the Record. While a signing service is down, the Record cannot be signed either: the refusal cannot be written to it when it happens, and an outage that refused a grant before
-- anything was dispatched leaves nothing else behind. So the start, the end and the counts are kept here, in the database that survives a restart, and the one summary event is written from them after recovery.
--
-- signing_outage: one row for each outage of one tenant. The row opens at the first refusal (the start) and counts, by class, the work that signing refused: grant issuance, decision records, receipts, Record
-- appends. For each class a flag says that signing of that class worked again after its last refusal; the outage ends, and ended_at is set, when every class that refused something has recovered, so a signer that is
-- still down is never taken for a recovered one because another signer worked. There is no debounce and no threshold: an outage is a refusal followed by the recovery of what it refused (A2133).
-- summary_event_id is the SIGNING_OUTAGE_RECOVERED event of the outage, set in the SAME transaction as the event itself: a tenant has at most one event for an outage (the unique index below), and a summary
-- whose append failed leaves the row unsummarised, to be retried, never lost. Counts only grow, an ended outage is never reopened and a summarised one is never changed; nothing is deleted.
-- The tenant is the login's (record_login_tenant). Four functions take it as a check argument and refuse a different one (42501); the summary function takes none (A2390a). Only the orchestrator's login may execute them (A2390a, INV-29).

CREATE TABLE signing_outage (
  tenant_id                          text NOT NULL REFERENCES tenant (tenant_id),
  outage_id                          text NOT NULL CHECK (outage_id ~ '^sgo_[0-7][0-9A-HJKMNP-TV-Z]{25}$'),
  started_at                         timestamptz NOT NULL,
  ended_at                           timestamptz,
  grant_issuance                     bigint NOT NULL DEFAULT 0 CHECK (grant_issuance >= 0),
  record_decision_signing            bigint NOT NULL DEFAULT 0 CHECK (record_decision_signing >= 0),
  receipt_signing                    bigint NOT NULL DEFAULT 0 CHECK (receipt_signing >= 0),
  record_append_signing              bigint NOT NULL DEFAULT 0 CHECK (record_append_signing >= 0),
  grant_issuance_recovered           boolean NOT NULL DEFAULT false,
  record_decision_signing_recovered  boolean NOT NULL DEFAULT false,
  receipt_signing_recovered          boolean NOT NULL DEFAULT false,
  record_append_signing_recovered    boolean NOT NULL DEFAULT false,
  summary_event_id                   text CHECK (summary_event_id IS NULL OR summary_event_id ~ '^recev_[0-9A-Za-z]{2,32}$'),
  CONSTRAINT signing_outage_pkey PRIMARY KEY (tenant_id, outage_id),
  CONSTRAINT signing_outage_refused_something CHECK (grant_issuance + record_decision_signing + receipt_signing + record_append_signing >= 1),
  CONSTRAINT signing_outage_end_not_before_start CHECK (ended_at IS NULL OR ended_at >= started_at),
  CONSTRAINT signing_outage_summary_after_end CHECK (summary_event_id IS NULL OR ended_at IS NOT NULL)
);

-- the query paths: the one open outage of a tenant (a refusal joins it), and the unsummarised outages of a tenant, oldest first (the sweeper settles them)
CREATE UNIQUE INDEX signing_outage_one_open ON signing_outage (tenant_id) WHERE ended_at IS NULL;
CREATE INDEX signing_outage_unsummarised ON signing_outage (tenant_id, started_at) WHERE summary_event_id IS NULL;
CREATE UNIQUE INDEX signing_outage_one_summary ON signing_outage (tenant_id, summary_event_id) WHERE summary_event_id IS NOT NULL;

CREATE FUNCTION signing_outage_guard() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF NEW.tenant_id <> OLD.tenant_id OR NEW.outage_id <> OLD.outage_id OR NEW.started_at <> OLD.started_at THEN
    RAISE EXCEPTION 'signing outage: the tenant, the identifier and the start of an outage are never changed' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF OLD.summary_event_id IS NOT NULL THEN
    RAISE EXCEPTION 'signing outage: an outage with its summary event is never changed' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.grant_issuance < OLD.grant_issuance OR NEW.record_decision_signing < OLD.record_decision_signing OR NEW.receipt_signing < OLD.receipt_signing OR NEW.record_append_signing < OLD.record_append_signing THEN
    RAISE EXCEPTION 'signing outage: a count only grows' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF OLD.ended_at IS NOT NULL AND (NEW.ended_at IS DISTINCT FROM OLD.ended_at
     OR NEW.grant_issuance <> OLD.grant_issuance OR NEW.record_decision_signing <> OLD.record_decision_signing
     OR NEW.receipt_signing <> OLD.receipt_signing OR NEW.record_append_signing <> OLD.record_append_signing
     OR NEW.grant_issuance_recovered <> OLD.grant_issuance_recovered OR NEW.record_decision_signing_recovered <> OLD.record_decision_signing_recovered
     OR NEW.receipt_signing_recovered <> OLD.receipt_signing_recovered OR NEW.record_append_signing_recovered <> OLD.record_append_signing_recovered) THEN
    RAISE EXCEPTION 'signing outage: an ended outage is never reopened or recounted' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER signing_outage_guard BEFORE UPDATE ON signing_outage FOR EACH ROW EXECUTE FUNCTION signing_outage_guard();
CREATE TRIGGER signing_outage_no_delete BEFORE DELETE ON signing_outage FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER signing_outage_no_truncate BEFORE TRUNCATE ON signing_outage FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON signing_outage FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON signing_outage TO record_append;   -- the owner of the functions below; the policy admits it for the calling login's own tenant only

ALTER TABLE signing_outage ENABLE ROW LEVEL SECURITY;
CREATE POLICY signing_outage_own_tenant ON signing_outage FOR ALL TO record_append
  USING (tenant_id = public.record_login_tenant('write')) WITH CHECK (tenant_id = public.record_login_tenant('write'));
ALTER TABLE signing_outage FORCE ROW LEVEL SECURITY;

GRANT CREATE ON SCHEMA public TO record_append;

-- A refusal. It opens the tenant's outage when none is open (the start is p_at, the identifier is p_outage) and counts one more of the class either way; the class's recovered flag goes back to false,
-- because the class has refused again. One statement, so two refusals at once open one outage.
CREATE FUNCTION public.signing_outage_refused_t(p_tenant text, p_outage text, p_class text, p_at timestamptz) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  IF p_tenant IS DISTINCT FROM v_tenant THEN
    RAISE EXCEPTION 'signing outage: this login is not that tenant''s' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_class IS NULL OR p_class NOT IN ('GRANT_ISSUANCE', 'DECISION_RECORD_SIGNING', 'RECEIPT_SIGNING', 'RECORD_APPEND_SIGNING') OR p_outage IS NULL OR p_at IS NULL THEN
    RAISE EXCEPTION 'signing outage: the class, the outage and the time are needed, and the class is one the core has' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  INSERT INTO public.signing_outage AS o (tenant_id, outage_id, started_at, grant_issuance, record_decision_signing, receipt_signing, record_append_signing)
  VALUES (v_tenant, p_outage, p_at, (p_class = 'GRANT_ISSUANCE')::int, (p_class = 'DECISION_RECORD_SIGNING')::int, (p_class = 'RECEIPT_SIGNING')::int, (p_class = 'RECORD_APPEND_SIGNING')::int)
  ON CONFLICT (tenant_id) WHERE ended_at IS NULL DO UPDATE SET
    grant_issuance = o.grant_issuance + EXCLUDED.grant_issuance,
    record_decision_signing = o.record_decision_signing + EXCLUDED.record_decision_signing,
    receipt_signing = o.receipt_signing + EXCLUDED.receipt_signing,
    record_append_signing = o.record_append_signing + EXCLUDED.record_append_signing,
    grant_issuance_recovered = o.grant_issuance_recovered AND p_class <> 'GRANT_ISSUANCE',
    record_decision_signing_recovered = o.record_decision_signing_recovered AND p_class <> 'DECISION_RECORD_SIGNING',
    receipt_signing_recovered = o.receipt_signing_recovered AND p_class <> 'RECEIPT_SIGNING',
    record_append_signing_recovered = o.record_append_signing_recovered AND p_class <> 'RECORD_APPEND_SIGNING';
END $$;
ALTER FUNCTION public.signing_outage_refused_t(text, text, text, timestamptz) OWNER TO record_append;

-- Signing of one class worked. It marks the class recovered in the open outage, and ends the outage (at p_at) when every class that refused something is recovered. It returns true when this call ended the
-- outage. An end before the start is refused by the table's CHECK (23514) and leaves the outage open.
CREATE FUNCTION public.signing_outage_recovered_t(p_tenant text, p_class text, p_at timestamptz) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write'); v_ended int;
BEGIN
  IF p_tenant IS DISTINCT FROM v_tenant THEN
    RAISE EXCEPTION 'signing outage: this login is not that tenant''s' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_class IS NULL OR p_class NOT IN ('GRANT_ISSUANCE', 'DECISION_RECORD_SIGNING', 'RECEIPT_SIGNING', 'RECORD_APPEND_SIGNING') OR p_at IS NULL THEN
    RAISE EXCEPTION 'signing outage: the class and the time are needed, and the class is one the core has' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  UPDATE public.signing_outage o SET
    grant_issuance_recovered = o.grant_issuance_recovered OR (p_class = 'GRANT_ISSUANCE' AND o.grant_issuance > 0),
    record_decision_signing_recovered = o.record_decision_signing_recovered OR (p_class = 'DECISION_RECORD_SIGNING' AND o.record_decision_signing > 0),
    receipt_signing_recovered = o.receipt_signing_recovered OR (p_class = 'RECEIPT_SIGNING' AND o.receipt_signing > 0),
    record_append_signing_recovered = o.record_append_signing_recovered OR (p_class = 'RECORD_APPEND_SIGNING' AND o.record_append_signing > 0)
  WHERE o.tenant_id = v_tenant AND o.ended_at IS NULL;
  UPDATE public.signing_outage o SET ended_at = p_at
  WHERE o.tenant_id = v_tenant AND o.ended_at IS NULL
    AND (o.grant_issuance = 0 OR o.grant_issuance_recovered) AND (o.record_decision_signing = 0 OR o.record_decision_signing_recovered)
    AND (o.receipt_signing = 0 OR o.receipt_signing_recovered) AND (o.record_append_signing = 0 OR o.record_append_signing_recovered);
  GET DIAGNOSTICS v_ended = ROW_COUNT;
  RETURN v_ended > 0;
END $$;
ALTER FUNCTION public.signing_outage_recovered_t(text, text, timestamptz) OWNER TO record_append;

-- The classes of the tenant's open outage that refused something and have not signed since: what a process that restarted still has to wait for.
CREATE FUNCTION public.signing_outage_waiting_t(p_tenant text) RETURNS SETOF text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  IF p_tenant IS DISTINCT FROM v_tenant THEN
    RAISE EXCEPTION 'signing outage: this login is not that tenant''s' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT c FROM public.signing_outage o, LATERAL (VALUES
      ('GRANT_ISSUANCE', o.grant_issuance > 0 AND NOT o.grant_issuance_recovered),
      ('DECISION_RECORD_SIGNING', o.record_decision_signing > 0 AND NOT o.record_decision_signing_recovered),
      ('RECEIPT_SIGNING', o.receipt_signing > 0 AND NOT o.receipt_signing_recovered),
      ('RECORD_APPEND_SIGNING', o.record_append_signing > 0 AND NOT o.record_append_signing_recovered)) AS w (c, waiting)
    WHERE o.tenant_id = v_tenant AND o.ended_at IS NULL AND w.waiting;
END $$;
ALTER FUNCTION public.signing_outage_waiting_t(text) OWNER TO record_append;

-- The oldest outage of the tenant that has no summary event, locked for the caller's transaction: a second caller waits here, and when the first commits the row no longer matches and the second finds none
-- (one event for each outage). Only an ended outage is returned: a summary is written after recovery, never before.
CREATE FUNCTION public.signing_outage_next_t(p_tenant text) RETURNS TABLE (outage_id text, started_at timestamptz, ended_at timestamptz, grant_issuance bigint, record_decision_signing bigint, receipt_signing bigint, record_append_signing bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  IF p_tenant IS DISTINCT FROM v_tenant THEN
    RAISE EXCEPTION 'signing outage: this login is not that tenant''s' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT o.outage_id, o.started_at, o.ended_at, o.grant_issuance, o.record_decision_signing, o.receipt_signing, o.record_append_signing
    FROM public.signing_outage o WHERE o.tenant_id = v_tenant AND o.summary_event_id IS NULL AND o.ended_at IS NOT NULL
    ORDER BY o.started_at, o.outage_id LIMIT 1 FOR UPDATE;
END $$;
ALTER FUNCTION public.signing_outage_next_t(text) OWNER TO record_append;

-- The summary event of an outage was appended in this transaction: the row takes its identifier (A2390a). The tenant is the calling login's own (record_login_tenant), never an argument, so a call cannot name
-- another tenant's outage or event. The event must EXIST in that tenant's Record, be a SIGNING_OUTAGE_RECOVERED and be about this outage (its object_ref): an identifier that names no such event, another type,
-- another outage's summary or another tenant's event is refused (P0002, no_data_found) and the row stays unsummarised. The outage must be ended and have none yet (otherwise no_data_found).
CREATE FUNCTION public.signing_outage_summarised_t(p_outage text, p_event text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  IF p_outage IS NULL OR p_event IS NULL THEN
    RAISE EXCEPTION 'signing outage: the outage and its event are needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  PERFORM 1 FROM public.record_event e
   WHERE e.tenant_id = v_tenant AND e.event_id = p_event AND e.event_type = 'SIGNING_OUTAGE_RECOVERED' AND e.object_ref = p_outage;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'signing outage: the Record of this tenant has no summary event with that identifier for that outage' USING ERRCODE = 'no_data_found';
  END IF;
  UPDATE public.signing_outage o SET summary_event_id = p_event
  WHERE o.tenant_id = v_tenant AND o.outage_id = p_outage AND o.summary_event_id IS NULL AND o.ended_at IS NOT NULL;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'signing outage: no ended outage of this tenant without a summary has that identifier' USING ERRCODE = 'no_data_found';
  END IF;
END $$;
ALTER FUNCTION public.signing_outage_summarised_t(text, text) OWNER TO record_append;

REVOKE ALL ON FUNCTION public.signing_outage_refused_t(text, text, text, timestamptz), public.signing_outage_recovered_t(text, text, timestamptz), public.signing_outage_waiting_t(text),
  public.signing_outage_next_t(text), public.signing_outage_summarised_t(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.signing_outage_refused_t(text, text, text, timestamptz), public.signing_outage_recovered_t(text, text, timestamptz), public.signing_outage_waiting_t(text),
  public.signing_outage_next_t(text), public.signing_outage_summarised_t(text, text)
  TO orchestrator_rw;   -- the orchestrator's login alone (A2390a; INV-29): no other power's, no emitter group's (record_emitter holds the logins of the edge and the publisher), no reader's, no model service's

REVOKE CREATE ON SCHEMA public FROM record_append;
