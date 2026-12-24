-- 0079: the freeze rows of one target are read by target (RES-02, DEBT-60; REQ-RES-002, REQ-SEC-004; INV-11, INV-12, INV-20). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole).
--
-- Why. Whether a target is frozen is asked for every step of a plan and for every decision that finds a contradiction or a confirmed compensation. The only read path was record_read_chain_t, so each
-- question read the tenant's whole chain.
--
-- What it does. record_read_freezes_t gives the CONTRADICTION_FREEZE_SET and CONTRADICTION_FREEZE_CLEARED events recorded under one object reference, and every CONTRADICTION_FREEZE_CLEARED that
-- `admin` wrote: an operator's clearing names the freeze row it lifts and not the target (A802), so the reader decides which of them count. The columns, their order and the order of the rows are
-- those of record_read_chain_t. The tenant is the login's own (record_login_tenant); no argument names one. It decides nothing.
-- Index: record_event_freeze_idx (partial, the two freeze types only) serves this query path.
-- Privileges: as record_read_chain_t: owned by record_append (CREATE on the schema is given for the change of owner alone, so the non-superuser migration login can apply this file), nothing for PUBLIC,
-- EXECUTE for record_read only. No table privilege changes.

CREATE INDEX record_event_freeze_idx ON record_event (tenant_id, seq) WHERE event_type IN ('CONTRADICTION_FREEZE_SET', 'CONTRADICTION_FREEZE_CLEARED');

CREATE FUNCTION record_read_freezes_t(p_object_ref text) RETURNS TABLE (
  seq bigint, event_id text, prev_hash text, hash text, written_by text, actor text, event_type text, object_ref text,
  payload_hash text, correlation_id text, schema_version text, body text, payload text
)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path TO 'pg_catalog', 'pg_temp' AS $$
DECLARE v_tenant text := public.record_login_tenant('read');
BEGIN
  RETURN QUERY SELECT e.seq, e.event_id, e.prev_hash, e.hash, e.written_by, e.actor, e.event_type, e.object_ref, e.payload_hash,
         e.correlation_id, e.schema_version, e.body::text, e.payload::text
  FROM public.record_event e
  WHERE e.tenant_id = v_tenant AND e.event_type IN ('CONTRADICTION_FREEZE_SET', 'CONTRADICTION_FREEZE_CLEARED')
    AND (e.object_ref = p_object_ref OR (e.event_type = 'CONTRADICTION_FREEZE_CLEARED' AND e.written_by = 'admin'))
  ORDER BY e.seq;
END $$;

GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION record_read_freezes_t(text) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION record_read_freezes_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION record_read_freezes_t(text) TO record_read;
