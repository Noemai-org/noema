-- 0092: a handoff that arrived (EXE-18; REQ-TRU-010, REQ-SEC-004, REQ-AUD-001; INV-04, INV-12, INV-30; A1869, A1879, A1891, DEC-2026-12-24-rulings-a1850-a1876). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0092 follows 0091 in this task's block; the later to merge renumbers (A34).
--
-- handoff_verified: one row for a handoff that Outcome verified, on one of two bases and no other:
--   OPENED         the handoff's own setting says console only, an operator opened it (0090), and Outcome read that opening back and said so in a VERDICT event about the handoff;
--   STEP_VERIFIED  a receipt of a step of that handoff has an ACHIEVED verdict of Outcome, whose VERDICT event the row names (A2048). It needs no setting: the step itself was verified.
-- A trigger holds every row to that, for every writer, against the Record and Outcome's own tables. "Its own setting" is the version its decision was bound to (DECISION_MADE handoff_setting), never the
-- current one. With no setting an opening proves nothing. Only a handoff whose decision names ASSISTED or GOVERNED is ever verified (handoff_mode_live, 0090). A step of any decision of the matter is a step of
-- its one handoff, and only that handoff's reference is stored (handoff_one, 0090; A2037). Which step hands a matter over is not the database's to know; the verifier asks for those alone (INV-14).
--
-- Who writes it: Outcome's own tenant login. Trust, Execution and the orchestrator read their tenant's rows. Insert-only.

CREATE TABLE public.handoff_verified (
  tenant_id        text        NOT NULL REFERENCES public.tenant (tenant_id),
  handoff_ref      text        NOT NULL CHECK (handoff_ref ~ '^hof_[0-9A-Za-z]{2,32}$'),
  correlation_id   text        NOT NULL,
  basis            text        NOT NULL CHECK (basis IN ('OPENED', 'STEP_VERIFIED')),
  verdict_event_id text        NOT NULL,
  verified_at      timestamptz NOT NULL,
  -- the primary key is the one index of the one query path (is this handoff verified?) and makes the fact once-only
  CONSTRAINT handoff_verified_pkey PRIMARY KEY (tenant_id, handoff_ref),
  CONSTRAINT handoff_verified_verdict_key UNIQUE (tenant_id, verdict_event_id)
);

GRANT CREATE ON SCHEMA public TO record_append;

-- handoff_one (0090), with one rule before the others: a handoff that was verified stands for its matter, whatever is decided later. Its proof is used once (handoff_verified_verdict_key), so a later decision that took
-- its place could never be verified by it: the matter would wait in the console, and its investigation would stay ESCALATING, for ever. The rest of the order is 0090's, unchanged. The function runs as its
-- owner, which reads the rows of the calling login's tenant alone.
GRANT SELECT ON public.handoff_verified TO record_append;
CREATE POLICY handoff_verified_owner_read ON public.handoff_verified FOR SELECT TO record_append USING (tenant_id = public.decision_login_tenant());
CREATE OR REPLACE FUNCTION public.handoff_one(p_tenant text, p_handoff_ref text) RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.handoff_ref
    FROM public.record_event e
    JOIN public.handoff_decision d ON d.tenant_id = e.tenant_id AND d.seq = e.seq
    JOIN public.handoff_decision s ON s.tenant_id = d.tenant_id AND s.correlation_id = d.correlation_id
      AND (s.seq = d.seq OR s.payload -> 'reason_codes' ->> 0 = d.payload -> 'reason_codes' ->> 0)
    WHERE e.tenant_id = p_tenant AND e.object_ref = 'dec_' || substr(p_handoff_ref, 5) AND d.handoff_ref = p_handoff_ref
    ORDER BY EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = s.tenant_id AND v.handoff_ref = s.handoff_ref) DESC,
      public.handoff_mode_live(s.payload ->> 'mode') DESC, (s.payload -> 'handoff_setting' ->> 'config_version' IS NOT NULL) DESC, s.seq LIMIT 1
$$;

-- What 0090's handoff_disposition says of a reference, for Outcome's login: the one handoff it belongs to, with its correlation, its mode and the setting version it is bound to (NULL when none).
CREATE FUNCTION public.handoff_binding_t(p_handoff_ref text)
RETURNS TABLE (o_handoff_ref text, o_correlation_id text, o_mode text, o_capability_id text, o_config_version bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT * FROM public.handoff_disposition(p_handoff_ref) $$;
ALTER FUNCTION public.handoff_binding_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_binding_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_binding_t(text) TO outcome_rw;

-- The VERDICT events of Outcome about one object: a verdict's own id, or a handoff's reference. The verdict and the evidence are the stored document's.
CREATE FUNCTION public.verdict_event_t(p_object_ref text) RETURNS TABLE (o_event_id text, o_verdict text, o_evidence jsonb, o_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN QUERY SELECT e.event_id, e.payload -> 'verdict' ->> 'verdict', e.payload -> 'verdict' -> 'evidence_reads', e.at FROM public.record_event e
    WHERE e.tenant_id = v_tenant AND e.event_type = 'VERDICT' AND e.object_ref = p_object_ref AND e.written_by = 'core-outcome';
END $$;
ALTER FUNCTION public.verdict_event_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.verdict_event_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.verdict_event_t(text) TO outcome_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;

-- Outcome reads the setting a handoff is bound to.
GRANT SELECT ON public.handoff_setting TO outcome_rw;
CREATE POLICY handoff_setting_outcome_read ON public.handoff_setting FOR SELECT TO outcome_rw USING (tenant_id = decision_login_tenant());

-- The row is true. It runs as the writer, which reads Outcome's tables under their own policies and the Record through the two functions above: both answer for the login's tenant alone.
CREATE FUNCTION public.handoff_verified_bound() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE b record; v_destination text; v_true boolean;
BEGIN
  SELECT * INTO b FROM public.handoff_binding_t(NEW.handoff_ref);
  IF NOT FOUND OR b.o_handoff_ref <> NEW.handoff_ref OR b.o_correlation_id <> NEW.correlation_id OR NOT public.handoff_mode_live(b.o_mode) THEN
    RAISE EXCEPTION 'handoff verified: the reference names no handoff that can be verified' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT s.destination INTO v_destination FROM public.handoff_setting s
    WHERE s.tenant_id = NEW.tenant_id AND s.capability_id = b.o_capability_id AND s.config_version = b.o_config_version;
  IF NEW.basis = 'OPENED' AND v_destination = 'CONSOLE_ONLY' THEN
    SELECT EXISTS (SELECT 1 FROM public.handoff_opened o JOIN public.verdict_event_t(NEW.handoff_ref) v ON v.o_event_id = NEW.verdict_event_id
                    WHERE o.tenant_id = NEW.tenant_id AND o.handoff_ref = NEW.handoff_ref AND v.o_verdict = 'ACHIEVED' AND v.o_evidence = jsonb_build_array(o.event_id) AND v.o_at = NEW.verified_at) INTO v_true;
  ELSIF NEW.basis = 'STEP_VERIFIED' THEN
    SELECT EXISTS (SELECT 1 FROM public.decision_record d
                    JOIN public.decision_grant g ON g.tenant_id = d.tenant_id AND g.decision_id = d.decision_id
                    JOIN public.execution_receipt r ON r.tenant_id = g.tenant_id AND r.grant_id = g.grant_id
                    JOIN public.outcome_verdict o ON o.tenant_id = r.tenant_id AND o.receipt_id = r.receipt_id AND o.verdict = 'ACHIEVED' AND o.correlation_id = NEW.correlation_id
                    JOIN LATERAL public.verdict_event_t(o.verdict_id) v ON v.o_event_id = NEW.verdict_event_id
                    JOIN LATERAL public.handoff_binding_t('hof_' || substr(d.disposition_decision_id, 5)) h ON h.o_handoff_ref = NEW.handoff_ref
                    WHERE d.tenant_id = NEW.tenant_id AND d.disposition_decision_id IS NOT NULL AND v.o_verdict = 'ACHIEVED' AND v.o_at = NEW.verified_at) INTO v_true;
  END IF;
  IF v_true IS NOT TRUE THEN
    RAISE EXCEPTION 'handoff verified: nothing on the Record proves that this handoff arrived' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.handoff_verified_bound() FROM PUBLIC;

CREATE TRIGGER handoff_verified_bound BEFORE INSERT ON public.handoff_verified FOR EACH ROW EXECUTE FUNCTION public.handoff_verified_bound();
CREATE TRIGGER handoff_verified_immutable BEFORE UPDATE OR DELETE ON public.handoff_verified FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER handoff_verified_no_truncate BEFORE TRUNCATE ON public.handoff_verified FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.handoff_verified ENABLE ALWAYS TRIGGER handoff_verified_bound;
ALTER TABLE public.handoff_verified ENABLE ALWAYS TRIGGER handoff_verified_immutable;
ALTER TABLE public.handoff_verified ENABLE ALWAYS TRIGGER handoff_verified_no_truncate;

REVOKE ALL ON public.handoff_verified FROM PUBLIC;
GRANT SELECT, INSERT ON public.handoff_verified TO outcome_rw;
GRANT SELECT ON public.handoff_verified TO trust_rw, execution_rw, orchestrator_rw;
ALTER TABLE public.handoff_verified ENABLE ROW LEVEL SECURITY;
CREATE POLICY handoff_verified_read ON public.handoff_verified FOR SELECT TO outcome_rw, trust_rw, execution_rw, orchestrator_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY handoff_verified_write ON public.handoff_verified FOR INSERT TO outcome_rw WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE public.handoff_verified FORCE ROW LEVEL SECURITY;
