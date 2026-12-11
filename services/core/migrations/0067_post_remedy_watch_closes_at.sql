-- 0067_post_remedy_watch_closes_at.sql
-- OUT-06 (A1194, A1198, A1200; REQ-VER-007, REQ-AUD-001; INV-37, INV-21, INV-11; AGENT-08, AGENT-16). The database computes where a watch ends: closes_at = opens_at + window_ms. 0064 and 0066 left
-- `closes_at` to the caller, so a caller could name a window of any length (one already over included) and close the watch with no late success at once, and Trust would release the room on that event.
-- The number is the next free one when this file was pushed (0065 is noema#1488's, unmerged); if merge order changes, the later pull request renumbers (ruling A34). Forward-only: 0064 and 0066 are not edited.
--
-- What changes. post_remedy_watch_open takes `p_window_ms` (the length of the window in milliseconds) and no `p_opens_at` and no `p_closes_at`. opens_at is the instant of the opening Record event, read
-- from the Record here (record_event_lookup); closes_at is that instant plus the window. The database never reads now() for either, so a replay of the Record gives the same watch (INV-21). The window's
-- length is the pack's `late_arrival_watch_ms` (A1187), a value the database cannot read: Outcome's writer takes it from the pack's manifest-verified limits and passes it, and a window that is not
-- positive is refused here and in the writer. The old function is dropped: a caller that still names a closing instant has no function to name it to.
--
-- Three refusals (all integrity_constraint_violation, A1200): (1) a window of zero or less (or none); (2) an opening event that is not a POST_REMEDY_WATCH_OPENED of this tenant's chain; (3) an
-- opening event whose instant is earlier than the remedy's dispatch event, that is the latest DISPATCH_ATTEMPTED of the slot's grant on the Record (a remedy with no dispatch on the Record has nothing
-- to watch). The dispatch event is found by the new `record_event_lookup_by_object`, which has the shape and the grant of record_event_lookup (owned by record_append, EXECUTE for noema_migrator alone,
-- the tenant is the calling login's, never an argument).
--
-- Not here: the binding of the dispatch event to the remedy beyond its grant (the object_ref of a DISPATCH_ATTEMPTED is the grant), and the pack's value (Outcome's writer, tested in outcome/postremedy).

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

DROP FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, timestamptz, timestamptz, text);

CREATE FUNCTION public.post_remedy_watch_open(p_watch_id text, p_decision_id text, p_slot_key text, p_slot_epoch integer, p_grant_id text, p_window_ms bigint, p_opened_event_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_slot public.effect_slot%ROWTYPE;
  v_type text;
  v_opens timestamptz;
  v_dispatched timestamptz;
BEGIN
  IF p_window_ms IS NULL OR p_window_ms <= 0 THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch has a window of at least one millisecond' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT * INTO v_slot FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
  IF NOT FOUND OR v_slot.state IN ('RESERVED', 'RELEASED')
     OR v_slot.holder_decision_id IS DISTINCT FROM p_decision_id OR v_slot.last_grant_id IS DISTINCT FROM p_grant_id THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch is of a dispatched slot of this tenant, held by its decision and its grant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT l.event_type, l.event_at INTO v_type, v_opens FROM public.record_event_lookup(p_opened_event_id) l;
  IF NOT FOUND OR v_type IS DISTINCT FROM 'POST_REMEDY_WATCH_OPENED' THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch opens with a POST_REMEDY_WATCH_OPENED event that is in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT max(l.event_at) INTO v_dispatched FROM public.record_event_lookup_by_object('DISPATCH_ATTEMPTED', p_grant_id) l;
  IF v_dispatched IS NULL OR v_opens < v_dispatched THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch opens at or after the dispatch of its remedy' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, opened_event_id)
  VALUES (p_watch_id, v_tenant, p_decision_id, p_slot_key, p_slot_epoch, p_grant_id, v_opens, v_opens + (p_window_ms * interval '1 millisecond'), 'OPEN', p_opened_event_id);
END $$;
REVOKE ALL ON FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, bigint, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, bigint, text) TO outcome_rw;
