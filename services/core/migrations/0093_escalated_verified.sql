-- 0093: an investigation is ESCALATED only when its handoff was verified, and only from ESCALATING (EXE-18; REQ-TRU-010, REQ-STM-001, REQ-SEC-004; INV-04, INV-30; A1869, A1879, A1882, A1891,
-- DEC-2026-12-24-rulings-a1850-a1876). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0093 follows 0092 in this task's block; the later to
-- merge renumbers (A34).
--
-- What it changes: investigation_guard (0025) keeps its two rules (a new row is RECEIVED at version 0; a row moves by exactly one version) and gains one for a move to ESCALATED. The code asks first
-- and leaves the investigation ESCALATING when nothing is verified; this holds every other writer to the same rule. A row that is ESCALATED already is not read again and nothing stored is rewritten.
--
-- Which handoff is the investigation's: the one that the latest ESCALATE disposition Trust recorded for its correlation belongs to (handoff_one, 0090; A2037). An earlier one for another reason that arrived
-- proves nothing about it. An ESCALATE of a step of a handoff is no disposition (0090) and is passed over.

GRANT CREATE ON SCHEMA public TO record_append;

-- The reference of the correlation's latest handoff, or NULL, for the login's own tenant. The orchestrator cannot read the Record; this tells it that one reference and nothing else.
-- Index: record_event_correlation_idx (0001).
CREATE FUNCTION public.correlation_handoff_t(p_correlation_id text) RETURNS text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN public.handoff_one(v_tenant, (SELECT d.handoff_ref FROM public.handoff_decision d WHERE d.tenant_id = v_tenant AND d.correlation_id = p_correlation_id ORDER BY d.seq DESC LIMIT 1));
END $$;
ALTER FUNCTION public.correlation_handoff_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.correlation_handoff_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.correlation_handoff_t(text) TO orchestrator_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;

-- Runs as the writer: it reads handoff_verified under that table's own policy and the Record only through the function above.
CREATE OR REPLACE FUNCTION public.investigation_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.state <> 'RECEIVED' OR NEW.state_version <> 0 THEN
      RAISE EXCEPTION 'investigation: a new investigation is RECEIVED at version 0' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF NEW.state_version <> OLD.state_version + 1 THEN
    RAISE EXCEPTION 'investigation: a row moves by exactly one version (from % to %)', OLD.state_version, NEW.state_version USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.state = 'ESCALATED' THEN
    IF OLD.state <> 'ESCALATING' THEN
      RAISE EXCEPTION 'investigation: ESCALATED is reached only from ESCALATING' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM public.handoff_verified v WHERE v.tenant_id = NEW.tenant_id AND v.handoff_ref = public.correlation_handoff_t(NEW.correlation_id)) THEN
      RAISE EXCEPTION 'investigation: ESCALATED needs a verified handoff' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.investigation_guard() FROM PUBLIC;

-- The query path of the sweep that moves them: the tenant's investigations that are ESCALATING.
CREATE INDEX investigation_escalating_idx ON public.investigation (tenant_id, investigation_id) WHERE state = 'ESCALATING';
