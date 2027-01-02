-- 0243: the open holds of a tenant are read from the Record (TRU-14; R16, R20 of 2 Jan 2027 (OD-P-428); REQ-TRU-010, REQ-STM-001, REQ-SEC-004; INV-11, INV-12, INV-20, INV-30). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The number is a claim: the later pull request to merge renumbers above main's highest (A2237).
--
-- Why. R20: an open hold is an ACTION_HELD with no closing event (HOLD_RELEASED, HOLD_REFUSED or HOLD_EXPIRED that names it in held_event_id), and the counts that bound the holds, and the operator's list, are read
-- from the Record. The only read path was record_read_chain_t, so each question read the tenant's whole chain.
--
-- What it does. record_read_open_holds_t gives one page of the open ACTION_HELD events of the login's own tenant after a cursor (the seq of the last row of the page before), at most p_limit rows, in chain order, with
-- the columns and their order of record_read_chain_t. record_count_open_holds_t gives the number of open holds of the login and the number of them whose actor is p_actor. The tenant is the login's own
-- (record_login_tenant); no argument names one. Neither decides anything: the ceilings are Trust's (trust/hold), and their values are configuration with no default.
-- Indexes: record_event_hold_idx (partial, the four hold types) serves the query paths; record_event_hold_closing_idx serves the lookup of a closing event by the event it names.
-- Privileges: as record_read_freezes_t (0223): owned by record_append (CREATE on the schema is given for the change of owner alone), nothing for PUBLIC, EXECUTE for record_read only. No table privilege changes.

CREATE INDEX record_event_hold_idx ON record_event (tenant_id, seq) WHERE event_type IN ('ACTION_HELD', 'HOLD_RELEASED', 'HOLD_REFUSED', 'HOLD_EXPIRED');
CREATE INDEX record_event_hold_closing_idx ON record_event (tenant_id, (payload ->> 'held_event_id')) WHERE event_type IN ('HOLD_RELEASED', 'HOLD_REFUSED', 'HOLD_EXPIRED');

CREATE FUNCTION record_read_open_holds_t(p_after bigint, p_limit integer) RETURNS TABLE (
  seq bigint, event_id text, prev_hash text, hash text, written_by text, actor text, event_type text, object_ref text,
  payload_hash text, correlation_id text, schema_version text, body text, payload text
)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path TO 'pg_catalog', 'pg_temp' AS $$
DECLARE v_tenant text := public.record_login_tenant('read');
BEGIN
  IF p_limit IS NULL OR p_limit < 1 OR p_after IS NULL OR p_after < 0 THEN
    RAISE EXCEPTION 'open holds: the page needs a positive limit and a cursor of zero or more' USING ERRCODE = '22023';
  END IF;
  RETURN QUERY SELECT e.seq, e.event_id, e.prev_hash, e.hash, e.written_by, e.actor, e.event_type, e.object_ref, e.payload_hash,
         e.correlation_id, e.schema_version, e.body::text, e.payload::text
  FROM public.record_event e
  WHERE e.tenant_id = v_tenant AND e.event_type = 'ACTION_HELD' AND e.seq > p_after
    AND NOT EXISTS (SELECT 1 FROM public.record_event c
                    WHERE c.tenant_id = v_tenant AND c.event_type IN ('HOLD_RELEASED', 'HOLD_REFUSED', 'HOLD_EXPIRED') AND (c.payload ->> 'held_event_id') = e.event_id)
  ORDER BY e.seq
  LIMIT p_limit;
END $$;

CREATE FUNCTION record_count_open_holds_t(p_actor text) RETURNS TABLE (open_all bigint, open_actor bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path TO 'pg_catalog', 'pg_temp' AS $$
DECLARE v_tenant text := public.record_login_tenant('read');
BEGIN
  RETURN QUERY SELECT count(*)::bigint, count(*) FILTER (WHERE e.actor = p_actor)::bigint
  FROM public.record_event e
  WHERE e.tenant_id = v_tenant AND e.event_type = 'ACTION_HELD'
    AND NOT EXISTS (SELECT 1 FROM public.record_event c
                    WHERE c.tenant_id = v_tenant AND c.event_type IN ('HOLD_RELEASED', 'HOLD_REFUSED', 'HOLD_EXPIRED') AND (c.payload ->> 'held_event_id') = e.event_id);
END $$;

-- record_count_hold_events_t: the events whose object is p_proposal (on_hold), and the events whose object is any open hold's proposal (on_open_holds), for the held-event caps of R35 (50 a hold, 5,000 for the
-- tenant, open holds only). The terminal events that close a hold are always admitted by Trust, so they are never refused by these counts.
CREATE FUNCTION record_count_hold_events_t(p_proposal text) RETURNS TABLE (on_hold bigint, on_open_holds bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path TO 'pg_catalog', 'pg_temp' AS $$
DECLARE v_tenant text := public.record_login_tenant('read');
BEGIN
  RETURN QUERY SELECT count(*) FILTER (WHERE e.object_ref = p_proposal)::bigint,
    count(*) FILTER (WHERE e.object_ref IN (
      SELECT h.object_ref FROM public.record_event h
      WHERE h.tenant_id = v_tenant AND h.event_type = 'ACTION_HELD'
        AND NOT EXISTS (SELECT 1 FROM public.record_event c
                        WHERE c.tenant_id = v_tenant AND c.event_type IN ('HOLD_RELEASED', 'HOLD_REFUSED', 'HOLD_EXPIRED') AND (c.payload ->> 'held_event_id') = h.event_id)))::bigint
  FROM public.record_event e
  WHERE e.tenant_id = v_tenant;
END $$;

GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION record_read_open_holds_t(bigint, integer) OWNER TO record_append;
ALTER FUNCTION record_count_open_holds_t(text) OWNER TO record_append;
ALTER FUNCTION record_count_hold_events_t(text) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION record_read_open_holds_t(bigint, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION record_count_open_holds_t(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION record_count_hold_events_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION record_read_open_holds_t(bigint, integer) TO record_read;
GRANT EXECUTE ON FUNCTION record_count_open_holds_t(text) TO record_read;
GRANT EXECUTE ON FUNCTION record_count_hold_events_t(text) TO record_read;
