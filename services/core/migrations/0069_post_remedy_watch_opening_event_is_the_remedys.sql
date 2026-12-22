-- 0069_post_remedy_watch_opening_event_is_the_remedys.sql
-- OUT-06 follow-up of noema#1508 (finding F1 of C1's read of 0067; A1194, A1217, A1220; REQ-VER-007, REQ-AUD-001; INV-37, INV-21; AGENT-15). 0067 copies a watch's window from the opening Record event the call
-- names, and checks that the event is a POST_REMEDY_WATCH_OPENED of this tenant's chain. It did not check that the event is THIS remedy's: the payload names the watch, the decision, the slot and the grant
-- (record-event.v4 PostRemedyWatchOpenedPayload, all four required), and nothing compared them with the row, so one remedy's event could give another remedy its window. `opened_event_id` is unique per
-- watch, so one event opens one watch; the gap was which one.
--
-- What changes: the guard on the table, post_remedy_watch_event_times(), also requires that the event's `post_remedy_watch_id`, `decision_id`, `slot_key` and `grant_id` are JSON strings equal to the row's.
-- The guard runs on every insert whoever writes it (ENABLE ALWAYS, 0067), so post_remedy_watch_open, which builds the row from its arguments, is covered without being replaced. A member that is missing, null or
-- not a string is a refusal (integrity_constraint_violation, like every refusal of 0067). The slot epoch is not in the payload, so it is not compared.
-- Also (nit 1 of C1's read of 0067): post_remedy_watch_payload_times is relabelled STABLE. It casts text to timestamptz, which PostgreSQL treats as STABLE (it depends on TimeZone); the input always
-- carries Z, so the value never varies, but IMMUTABLE allows constant folding and use in an index and is not the honest label. ALTER FUNCTION changes the label only: the body, the owner and the privileges stay.
-- CREATE OR REPLACE keeps the trigger, its ENABLE ALWAYS, the owner and the privileges. Forward-only: 0067 is not edited. The number is a claim: the next free one when this file was pushed (A34).

CREATE OR REPLACE FUNCTION public.post_remedy_watch_event_times() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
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
  IF jsonb_typeof(v_payload) IS DISTINCT FROM 'object'
     OR jsonb_typeof(v_payload -> 'post_remedy_watch_id') IS DISTINCT FROM 'string' OR (v_payload ->> 'post_remedy_watch_id') IS DISTINCT FROM NEW.post_remedy_watch_id
     OR jsonb_typeof(v_payload -> 'decision_id') IS DISTINCT FROM 'string' OR (v_payload ->> 'decision_id') IS DISTINCT FROM NEW.decision_id
     OR jsonb_typeof(v_payload -> 'slot_key') IS DISTINCT FROM 'string' OR (v_payload ->> 'slot_key') IS DISTINCT FROM NEW.slot_key
     OR jsonb_typeof(v_payload -> 'grant_id') IS DISTINCT FROM 'string' OR (v_payload ->> 'grant_id') IS DISTINCT FROM NEW.grant_id THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch opens with the opening event of its own remedy: the watch, the decision, the slot and the grant of the event are the row''s' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT t.opens_at, t.closes_at INTO v_opens, v_closes FROM public.post_remedy_watch_payload_times(v_payload) t;
  IF NEW.opens_at IS DISTINCT FROM v_opens OR NEW.closes_at IS DISTINCT FROM v_closes THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch has the opens_at and the closes_at of its opening event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;

ALTER FUNCTION public.post_remedy_watch_payload_times(jsonb) STABLE;
