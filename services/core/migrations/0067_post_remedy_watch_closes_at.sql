-- 0067_post_remedy_watch_closes_at.sql
-- OUT-06 (A1194, A1198, A1200, A1211, A1217; REQ-VER-007, REQ-AUD-001; INV-37, INV-21, INV-11; AGENT-08, AGENT-15, AGENT-16). A watch's window is the opening Record event's, copied. 0064 and 0066 left
-- `closes_at` to the caller, so a caller could name a window of any length (one already over included) and close the watch with no late success at once, and Trust would release the room on that event.
-- The number is the next free one when this file was pushed (0065 is unmerged: the first of noema#1501 and noema#1488 to merge keeps it, the other renumbers at merge, A1217; if merge order puts this
-- pull request before the number it follows, it renumbers the same way, ruling A34). Forward-only: 0064 and 0066 are not edited.
--
-- Where the window comes from (A1217, which replaces A1200's computation and A1211's reading of a window). Outcome computes `closes_at` once, as `opens_at` plus the pack's window
-- (`late_arrival_watch_ms`, A1187: a value the database cannot read), and writes both in the payload of the POST_REMEDY_WATCH_OPENED event under its own Record key (record-event.v5
-- PostRemedyWatchOpenedPayload requires both: no contract change). post_remedy_watch_open takes neither a window nor an instant and COPIES `opens_at` and `closes_at` from that payload, in the Record,
-- and computes nothing. The database never reads now() (a replay of the Record gives the same watch, INV-21). The payload column is the Record's: its hash is in the signed body, and record-chain
-- verification, not this function, is what proves the column is the one that was signed.
--
-- What the database refuses (all integrity_constraint_violation, A1200, A1217): (1) an opening event whose `closes_at` is not later than its `opens_at`; (2) an opening event with no `opens_at` or no
-- `closes_at`, or one that is not a string of the contract's Timestamp shape (RFC 3339, UTC, Z: the shape is matched before the cast, because timestamptz input also reads words such as `tomorrow` and
-- `now`, and those read the clock); (3) a row whose `opens_at` or `closes_at` differs from the event's, whoever inserts it: a second guard trigger on the table (ENABLE ALWAYS) reads the event and
-- compares, so the rule holds for any writer and not only for the function; (4) an opening event that is not a POST_REMEDY_WATCH_OPENED of this tenant's chain; (5) a watch that opens before the remedy's
-- dispatch event, the latest DISPATCH_ATTEMPTED of the slot's grant on the Record, and a remedy with no dispatch on the Record (A1200; A1217 does not drop it). 0066's guard (opens_at is the event's own
-- instant) stays. The old functions are dropped: a caller that still names a window or a closing instant has no function to name it to.
--
-- Two readers of the Record are added, with the shape and the grant of record_event_lookup (0064: owned by record_append, EXECUTE for noema_migrator alone, the tenant is the calling login's, never an
-- argument): record_event_lookup_payload (the type, the instant and the payload of one event) and record_event_lookup_by_object (the events of a type and an object_ref). The second is read through
-- the named index below, record_event_type_object_idx on (tenant_id, event_type, object_ref) (A1211, kept by A1217), so the dispatch event is found without reading the tenant's rows one by one.
--
-- Not here: the binding of the dispatch event to the remedy beyond its grant (the object_ref of a DISPATCH_ATTEMPTED is the grant), and the pack's value (Outcome's writer, tested in outcome/postremedy).

CREATE INDEX record_event_type_object_idx ON public.record_event (tenant_id, event_type, object_ref);

-- The type, the instant and the payload of the Record event of the calling login's tenant with this id. No row when there is no such event in this tenant's chain.
CREATE FUNCTION public.record_event_lookup_payload(p_event_id text) RETURNS TABLE (event_type text, event_at timestamptz, payload jsonb)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN QUERY SELECT e.event_type, e.at, e.payload FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_id = p_event_id;
END $$;
GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION public.record_event_lookup_payload(text) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION public.record_event_lookup_payload(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.record_event_lookup_payload(text) TO noema_migrator;

-- The Record events of the calling login's tenant with this type and this object_ref: their id, emitter, position in the chain and instant. No row when there is none.
CREATE FUNCTION public.record_event_lookup_by_object(p_event_type text, p_object_ref text) RETURNS TABLE (event_id text, written_by text, seq bigint, event_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN QUERY SELECT e.event_id, e.written_by, e.seq, e.at FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = p_event_type AND e.object_ref = p_object_ref;
END $$;
GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION public.record_event_lookup_by_object(text, text) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION public.record_event_lookup_by_object(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.record_event_lookup_by_object(text, text) TO noema_migrator;

-- The two times of a POST_REMEDY_WATCH_OPENED payload, or a refusal: both are strings of the contract's Timestamp shape, and the end is later than the start. Reads no clock.
CREATE FUNCTION public.post_remedy_watch_payload_times(p_payload jsonb) RETURNS TABLE (opens_at timestamptz, closes_at timestamptz)
LANGUAGE plpgsql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE
  c_shape constant text := '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$';
  v_opens timestamptz;
  v_closes timestamptz;
BEGIN
  IF p_payload IS NULL OR jsonb_typeof(p_payload) IS DISTINCT FROM 'object'
     OR jsonb_typeof(p_payload -> 'opens_at') IS DISTINCT FROM 'string' OR jsonb_typeof(p_payload -> 'closes_at') IS DISTINCT FROM 'string'
     OR (p_payload ->> 'opens_at') !~ c_shape OR (p_payload ->> 'closes_at') !~ c_shape THEN
    RAISE EXCEPTION 'post_remedy_watch: the opening event names its opens_at and its closes_at, each an RFC 3339 instant in UTC' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  BEGIN
    v_opens := (p_payload ->> 'opens_at')::timestamptz;
    v_closes := (p_payload ->> 'closes_at')::timestamptz;
  EXCEPTION WHEN data_exception THEN
    RAISE EXCEPTION 'post_remedy_watch: the opening event names its opens_at and its closes_at, each an RFC 3339 instant in UTC' USING ERRCODE = 'integrity_constraint_violation';
  END;
  IF v_closes <= v_opens THEN
    RAISE EXCEPTION 'post_remedy_watch: the opening event closes the watch after it opens' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN QUERY SELECT v_opens, v_closes;
END $$;
REVOKE ALL ON FUNCTION public.post_remedy_watch_payload_times(jsonb) FROM PUBLIC;

-- The guard on the table: a row has the times of the opening event it names, whoever inserts it. Like post_remedy_watch_opening_instant (0066) it is not SECURITY DEFINER and calls a reader of the
-- Record that only noema_migrator may execute: a direct writer that is not the migrator or a definer function of it fails closed.
CREATE FUNCTION public.post_remedy_watch_event_times() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_type text;
  v_payload jsonb;
  v_opens timestamptz;
  v_closes timestamptz;
BEGIN
  SELECT l.event_type, l.payload INTO v_type, v_payload FROM public.record_event_lookup_payload(NEW.opened_event_id) l;
  IF NOT FOUND OR v_type IS DISTINCT FROM 'POST_REMEDY_WATCH_OPENED' THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch names a POST_REMEDY_WATCH_OPENED opening event that is in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT t.opens_at, t.closes_at INTO v_opens, v_closes FROM public.post_remedy_watch_payload_times(v_payload) t;
  IF NEW.opens_at IS DISTINCT FROM v_opens OR NEW.closes_at IS DISTINCT FROM v_closes THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch has the opens_at and the closes_at of its opening event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.post_remedy_watch_event_times() FROM PUBLIC;
CREATE TRIGGER post_remedy_watch_event_times BEFORE INSERT ON public.post_remedy_watch FOR EACH ROW EXECUTE FUNCTION public.post_remedy_watch_event_times();
ALTER TABLE public.post_remedy_watch ENABLE ALWAYS TRIGGER post_remedy_watch_event_times;

DROP FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, timestamptz, timestamptz, text);

CREATE FUNCTION public.post_remedy_watch_open(p_watch_id text, p_decision_id text, p_slot_key text, p_slot_epoch integer, p_grant_id text, p_opened_event_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_slot public.effect_slot%ROWTYPE;
  v_type text;
  v_payload jsonb;
  v_opens timestamptz;
  v_closes timestamptz;
  v_dispatched timestamptz;
BEGIN
  SELECT * INTO v_slot FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
  IF NOT FOUND OR v_slot.state IN ('RESERVED', 'RELEASED')
     OR v_slot.holder_decision_id IS DISTINCT FROM p_decision_id OR v_slot.last_grant_id IS DISTINCT FROM p_grant_id THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch is of a dispatched slot of this tenant, held by its decision and its grant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT l.event_type, l.payload INTO v_type, v_payload FROM public.record_event_lookup_payload(p_opened_event_id) l;
  IF NOT FOUND OR v_type IS DISTINCT FROM 'POST_REMEDY_WATCH_OPENED' THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch opens with a POST_REMEDY_WATCH_OPENED event that is in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT t.opens_at, t.closes_at INTO v_opens, v_closes FROM public.post_remedy_watch_payload_times(v_payload) t;
  SELECT max(l.event_at) INTO v_dispatched FROM public.record_event_lookup_by_object('DISPATCH_ATTEMPTED', p_grant_id) l;
  IF v_dispatched IS NULL OR v_opens < v_dispatched THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch opens at or after the dispatch of its remedy' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, opened_event_id)
  VALUES (p_watch_id, v_tenant, p_decision_id, p_slot_key, p_slot_epoch, p_grant_id, v_opens, v_closes, 'OPEN', p_opened_event_id);
END $$;
REVOKE ALL ON FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, text) TO outcome_rw;
