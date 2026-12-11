-- 0066_post_remedy_watch_opens_at.sql
-- OUT-06 (A1182, EL finding 1 of #1487; REQ-VER-007, REQ-AUD-001; INV-37, INV-11; AGENT-08). A watch opens at the instant of its opening Record event and at no other. 0064 left `opens_at`
-- and `closes_at` to the caller, so a caller could name a window that was already over and close the watch with no late success at once, and Trust would release the room on that event.
-- This migration ties `opens_at` to the instant of the POST_REMEDY_WATCH_OPENED event the row names, on INSERT, in a second guard trigger (0064 is merged and is not edited). `closes_at` stays the
-- caller's: the length of the window is the pack's `late_arrival_watch_ms` (A1187), a value the database cannot read, and Outcome's writer takes it from the pack (SR rules on a further binding).
-- Like post_remedy_watch_guard, the function is not SECURITY DEFINER and calls record_event_lookup, which only noema_migrator may execute: a direct writer that is not the migrator or a definer
-- function of it fails closed. Forward-only.

CREATE FUNCTION public.post_remedy_watch_opening_instant() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_at timestamptz;
BEGIN
  SELECT l.event_at INTO v_at FROM public.record_event_lookup(NEW.opened_event_id) l;
  IF NOT FOUND OR NEW.opens_at IS DISTINCT FROM v_at THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch opens at the instant of its POST_REMEDY_WATCH_OPENED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.post_remedy_watch_opening_instant() FROM PUBLIC;
CREATE TRIGGER post_remedy_watch_opening_instant BEFORE INSERT ON public.post_remedy_watch FOR EACH ROW EXECUTE FUNCTION public.post_remedy_watch_opening_instant();
ALTER TABLE public.post_remedy_watch ENABLE ALWAYS TRIGGER post_remedy_watch_opening_instant;
