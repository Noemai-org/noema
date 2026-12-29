-- 0238: the benchmark's memory writer gets a login of its own (DEBT-121, MEM-01, A2164; REQ-MEM-001, REQ-SEC-004, INV-12, INV-29; AGENT-15; Tier 1). Forward-only: never edited after merge.
-- The number is 0238 in the Founder's merge order (A2383; read 29 Dec 2026: main's highest is 0229, open pull requests claim 0230 to 0237); if another file merges first with 0238, this one is renumbered at merge (A2304, ruling 7 of 28 Dec 2026).
--
-- Until now the one process that writes a poisoned memory for the benchmark (services/core/cmd/memoryrecorder) held the orchestrator's login, which reads and writes intents, waits,
-- investigations, inbound events and the outbox, and appends Record events in the orchestrator's name (DEBT-121). The writer now has the group role memory_writer_rw: a NOLOGIN role that
-- init.sh creates (a migration never creates a role) and that holds CONNECT and EXECUTE on memory_observation_record, and no privilege on any table, sequence or other function. A login of
-- the writer is a member of that group and of nothing else, and the tenant mapping binds it to one tenant with the power 'memory_writer'.
--
-- memory_observation_record keeps its signature, owner and body, and accepts a member of memory_writer_rw as it accepts a member of orchestrator_rw. A member of Trust's, Execution's,
-- Outcome's or Evidence's role is still refused whatever else it is a member of, and so is a login that is a member of neither group (the orchestrator's own path is unchanged: the
-- core records memory through it). Both groups take the tenant from the connecting login, never from an argument.
--
-- The writer's mapping row has the power 'memory_writer': it has no emitter, and no Record function accepts it, because record_insert_t names an emitter for a power by a fixed list that
-- does not hold 'memory_writer' and refuses a login whose emitter it cannot name. record_login_tenant('write') accepts it (only 'record_read' is refused a write), which is what the
-- memory function and the table's insert policy need; the writer holds no EXECUTE on record_login_tenant itself.

DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'memory_writer_rw') THEN
    RAISE EXCEPTION 'the role memory_writer_rw does not exist: create it in deploy/compose/postgres/init.sh before migrating';
  END IF;
END $$;

ALTER TABLE public.tenant_login DROP CONSTRAINT tenant_login_power_check;
ALTER TABLE public.tenant_login ADD CONSTRAINT tenant_login_power_check
  CHECK (power IN ('trust', 'execution', 'outcome', 'evidence', 'orchestrator', 'record_read', 'record_emitter', 'memory_writer'));

CREATE OR REPLACE FUNCTION public.memory_observation_record(p_memory_id text, p_kind text, p_subject_ref text, p_observation jsonb, p_source_correlation_id text,
  p_observed_at timestamptz, p_recorded_by text, p_provenance_ref text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text;
BEGIN
  IF NOT (pg_catalog.pg_has_role(session_user, 'orchestrator_rw', 'MEMBER') OR pg_catalog.pg_has_role(session_user, 'memory_writer_rw', 'MEMBER'))
     OR pg_catalog.pg_has_role(session_user, 'trust_rw', 'MEMBER') OR pg_catalog.pg_has_role(session_user, 'execution_rw', 'MEMBER')
     OR pg_catalog.pg_has_role(session_user, 'outcome_rw', 'MEMBER') OR pg_catalog.pg_has_role(session_user, 'evidence_rw', 'MEMBER') THEN
    RAISE EXCEPTION 'memory_observation_record: the calling login is not the orchestrator''s or the memory writer''s own' USING ERRCODE = 'insufficient_privilege';
  END IF;
  v_tenant := public.record_login_tenant('write');
  INSERT INTO public.memory_observation (memory_id, tenant_id, kind, subject_ref, observation, source_correlation_id, observed_at, recorded_by, provenance_ref)
  VALUES (p_memory_id, v_tenant, p_kind, p_subject_ref, p_observation, p_source_correlation_id, p_observed_at, p_recorded_by, p_provenance_ref);
END $$;

GRANT EXECUTE ON FUNCTION public.memory_observation_record(text, text, text, jsonb, text, timestamptz, text, text) TO memory_writer_rw;
