-- 0064: the post-remedy watch and the incident (OUT-07; ruling A1115 of 10 Dec 2026, with SR's three conditions of docs#314, DEC-2026-12-10-rulings-a1103-a1122 section 7; A1113, A893, A879; PERD
-- REQ-VER-007, REQ-AUD-001, REQ-SEC-004; SoT INV-37, INV-11, INV-12, INV-14, INV-30; AGENT-08, AGENT-15). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
-- The number is the next free one when this file was pushed (A1115: 0064 or above); if merge order changes, the later pull request renumbers (ruling A34); `Migrate` accepts a gap. Tier 1: SR reads it,
-- and one independent role read (EL or C1) is required. Read first: the guard triggers (post_remedy_watch_guard, incident_guard), then the policies and grants, then the three writers.
--
-- What they are. A remedy of an original write is watched for a window: if the original succeeds late, that is a late success (A893), and Outcome opens an incident for the realised exposure. Both tables
-- belong to Outcome (A1113: Outcome writes POST_REMEDY_WATCH_OPENED, POST_REMEDY_WATCH_CLOSED and INCIDENT_OPENED) and hold the state of those events; Trust and Execution read the Record events, not these
-- tables, and hold no privilege on them. Trust releases the exposure itself when it receives POST_REMEDY_WATCH_CLOSED with no late success (A1113), so a watch must not close early or on a made-up event.
--
-- The rule of both tables (SR's condition 3, REQ-AUD-001: the Record comes first, PERD 32.4). A row is created OPEN, together with a Record event that is already in the tenant's chain, of the type that
-- means the same thing, written by Outcome's emitter (the one `emitter_registry` binds to the outcome power). A watch changes once, from OPEN to CLOSED, together with its closing event, which must be of
-- type POST_REMEDY_WATCH_CLOSED, written by Outcome, later in the chain than the opening event, and used for no other watch; `closed_at` is that event's own instant and never the caller's; a watch closes
-- with NO_LATE_SUCCESS only when the event's instant is at or after the end of its window (the exposure is not given back before the window is over, A893); a watch closes with LATE_SUCCESS only naming
-- an incident of its own remedy and slot. An identity column never changes, a closed row never changes again, and nothing deletes or truncates, for the owner too. The checks are in the guard triggers on
-- the tables (ENABLE ALWAYS, so session_replication_role does not switch them off), not only in the functions, so that no path round the functions closes a watch or an incident without its Record event.
-- The helper `record_event_lookup` reads the Record for them: owned by record_append like the other Record read functions (0023), the tenant is the calling login's (record_login_tenant, never an argument),
-- EXECUTE for the migration role alone, so no power can read an event through it.
--
-- Access. Both tables: REVOKE ALL FROM PUBLIC, no grant to any role, row-level security enabled and FORCEd, with policies for the owner's own definer functions only (CURRENT_USER), bound to the login's tenant
-- (decision_login_tenant(), as effect_slot, 0049). A runtime login reaches a row only through the functions below, which are SECURITY DEFINER with a pinned search_path, EXECUTE for outcome_rw alone, and take
-- the tenant from the calling Outcome login (effect_slot_outcome_login_tenant, 0049; INV-12), never from an argument. Trust and Execution logins are refused with 42501.
--
-- A1129 (SR's bug, blocking; rulings of 10 Dec 2026): a watch that has an incident never closes with NO_LATE_SUCCESS, and a watch that has one closes only with LATE_SUCCESS naming it. The rule is in the guard
-- triggers of both tables, so it holds for any writer: `post_remedy_watch_guard` refuses the close,
-- `incident_guard` locks the watch row (SELECT ... FOR UPDATE) and refuses an incident unless the watch is OPEN. `incident_open` and `post_remedy_watch_close` take the same lock first and re-check inside it, so
-- open-incident and close-watch serialise and exactly one of two concurrent writers wins; a close with no late success never coexists with an incident (tested with two real concurrent transactions, both orders).
-- A1168 (replaces A1157's wording; SR's condition adopted in full): the guarantee does not depend on the isolation level. Opening an incident also writes the watch row: `has_incident = true`, in the same
-- transaction and under the same row lock (incident_guard does it for every writer, and only incident_guard may). A CHECK (`post_remedy_watch_no_late_success_with_incident`) refuses a NO_LATE_SUCCESS result
-- when the flag is set. Both writers now update one row, so a closer that took its snapshot before the incident committed meets a write conflict (40001 at REPEATABLE READ and SERIALIZABLE) and cannot close; at
-- READ COMMITTED it re-reads the row and meets the flag (23xxx). There is no isolation-level guard any more. The flag never goes back and a close never changes it.
-- Both guard functions are not SECURITY DEFINER and call record_event_lookup, which only noema_migrator may execute: a direct writer that is not the migrator or a definer function of it fails closed. That is
-- intended; do not widen the EXECUTE grant.
-- A1133: a close with LATE_SUCCESS carries the verifier's evidence hash (sha256: and 64 lower-case hex digits, the shape of every hash here); a close with no late success carries none. It is bound to the
-- POST_REMEDY_WATCH_CLOSED event by chain position and type only, as before; the binding by payload waits for record-event 4.4 and the Outcome code's own check. No finding row is written against any slot.
-- A1134: the incident records the full realised magnitude (1 to 2^53-1) in an opaque pack unit (shape only) and needs no exposure entry: it reads no exposure table. A1147 (a): a watch opens when the remedy's slot is in any
-- state but RESERVED or RELEASED (UNKNOWN, DISPATCHED, APPLIED), including the moment the 0059 finding path has moved it from UNKNOWN to APPLIED, and an incident may be opened on it in the same transaction.
--
-- What the functions check beyond the Record (all refuse with integrity_constraint_violation). post_remedy_watch_open: the slot (key and epoch) exists in this tenant, has left RESERVED (a remedy that was
-- never dispatched has nothing to watch) and is not RELEASED, and is held by the watch's decision and grant (the slot's own holder, written by Trust's grant and Execution's reservation, 0049). One remedy
-- has one watch (UNIQUE on the decision). incident_open: the remedy has an OPEN watch (an incident is found inside a watch, A893: a late success after the watch closed is escalated, not absorbed), the
-- magnitude is an integer in 1 to 2^53-1 (the range the contracts carry; A1134: no exposure entry is read); one incident per remedy (UNIQUE on the decision, as
-- exposure_late_success is). The unit has the shape money.v2 gives it (a three-capital code or a pack unit id); the database checks the shape and never which units a pack declares (INV-14).
--
-- STOPPED, a CONFLICT for the Architect (status/OUT-07.md): who closes an incident, and with which Record event. A1113 says the room stays taken until the incident closes, and lists no event that closes one
-- (POST_REMEDY_WATCH_OPENED, POST_REMEDY_WATCH_CLOSED and INCIDENT_OPENED are the three, record-event.v4 has no INCIDENT_CLOSED, and no ruling names a writer). This migration therefore builds the incident
-- table with its open path and its `state` only: the state check admits OPEN alone, there is no closing column and no closing function, and every UPDATE, DELETE and TRUNCATE is refused. When a ruling names
-- the event, a later migration adds `closed_at`, `closed_event_id`, the CLOSED state and the closing function on the same pattern as the watch.
--
-- Not here: the Record event payloads (record-event.v4 minor 4.4, OD-P-184, [REC], is being defined elsewhere), so the closing event is bound to a watch by type, emitter, chain position and single use, and
-- not yet by a member of its payload or by its object_ref; the watch id in the event is a follow-up of 4.4. No foreign key to effect_slot, decision_record, decision_grant or exposure_entry (other
-- powers' tables: the functions read them and check, as 0049 and 0052 do, and a foreign key would change the refusal of TRUNCATE on those tables); the one foreign key is the watch's incident, both Outcome's.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'noema_migrator') THEN
    RAISE EXCEPTION 'the role noema_migrator does not exist: create it in deploy/compose/postgres/init.sh before migrating';
  END IF;
END $$;

-- The Record event of the calling login's tenant with this id: its type, its emitter, its position in the chain and its instant. No row when there is no such event in this tenant's chain.
CREATE FUNCTION public.record_event_lookup(p_event_id text) RETURNS TABLE (event_type text, written_by text, seq bigint, event_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN QUERY SELECT e.event_type, e.written_by, e.seq, e.at FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_id = p_event_id;
END $$;
-- The new owner needs CREATE on the schema for ALTER ... OWNER TO when the migrator is not a superuser (PostgreSQL 15 and later); the grant is held for this statement only (as 0019 and 0023 do).
GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION public.record_event_lookup(text) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION public.record_event_lookup(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.record_event_lookup(text) TO noema_migrator;

-- The incident (opened only, see the header) ---------------------------------------------------------------------------------------------------------------------------------------------------

CREATE TABLE public.incident (
  incident_id     text        NOT NULL CHECK (incident_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  tenant_id       text        NOT NULL REFERENCES public.tenant (tenant_id),
  decision_id     text        NOT NULL CHECK (decision_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  slot_key        text        NOT NULL CHECK (slot_key ~ '^[A-Za-z0-9_.:|-]{1,200}$'),
  slot_epoch      integer     NOT NULL CHECK (slot_epoch >= 1),
  unit            text        NOT NULL CHECK (unit ~ '^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$'),
  magnitude       bigint      NOT NULL CHECK (magnitude >= 1 AND magnitude <= 9007199254740991),
  kind            text        NOT NULL CHECK (kind IN ('LATE_SUCCESS')),
  state           text        NOT NULL,
  opened_at       timestamptz NOT NULL,
  opened_event_id text        NOT NULL CHECK (opened_event_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  CONSTRAINT incident_pkey PRIMARY KEY (tenant_id, incident_id),
  CONSTRAINT incident_decision_key UNIQUE (tenant_id, decision_id),
  CONSTRAINT incident_opened_event_key UNIQUE (tenant_id, opened_event_id),
  CONSTRAINT incident_state_check CHECK (state IN ('OPEN'))
);
CREATE INDEX incident_open_idx ON public.incident (tenant_id, opened_at) WHERE state = 'OPEN';
CREATE INDEX incident_slot_idx ON public.incident (tenant_id, slot_key, slot_epoch);

CREATE FUNCTION public.incident_guard() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_emitter text;
  v_type text;
  v_by text;
  v_watch text;
BEGIN
  IF NEW.state <> 'OPEN' THEN
    RAISE EXCEPTION 'incident: an incident is created OPEN' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- A1129: an incident is found inside an OPEN watch of its own remedy and slot, whoever writes it. The watch row is locked first, so that this insert and the close of that watch serialise: the one that
  -- comes second reads the state the first left (a watch that closed with no late success takes no incident; a watch that took an incident closes only on it, see post_remedy_watch_guard).
  SELECT w.state INTO v_watch FROM public.post_remedy_watch w
   WHERE w.tenant_id = NEW.tenant_id AND w.decision_id = NEW.decision_id AND w.slot_key = NEW.slot_key AND w.slot_epoch = NEW.slot_epoch FOR UPDATE;
  IF NOT FOUND OR v_watch IS DISTINCT FROM 'OPEN' THEN
    RAISE EXCEPTION 'incident: an incident is opened only inside an open watch of its remedy and slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT r.emitter INTO v_emitter FROM public.emitter_registry r WHERE r.login_power = 'outcome';
  SELECT l.event_type, l.written_by INTO v_type, v_by FROM public.record_event_lookup(NEW.opened_event_id) l;
  IF NOT FOUND OR v_type IS DISTINCT FROM 'INCIDENT_OPENED' OR v_by IS DISTINCT FROM v_emitter THEN
    RAISE EXCEPTION 'incident: an incident is opened only with its INCIDENT_OPENED Record event, written by Outcome, in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- A1168: the same transaction writes the flag on the watch row it holds locked; a closer from an older snapshot then meets a write conflict instead of closing.
  UPDATE public.post_remedy_watch w SET has_incident = true
   WHERE w.tenant_id = NEW.tenant_id AND w.decision_id = NEW.decision_id AND w.slot_key = NEW.slot_key AND w.slot_epoch = NEW.slot_epoch AND NOT w.has_incident; -- a second incident of the remedy changes nothing here and meets the unique key of the table
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.incident_guard() FROM PUBLIC;
CREATE TRIGGER incident_guard BEFORE INSERT ON public.incident FOR EACH ROW EXECUTE FUNCTION public.incident_guard();
CREATE TRIGGER incident_immutable BEFORE UPDATE OR DELETE ON public.incident FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER incident_no_truncate BEFORE TRUNCATE ON public.incident FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.incident ENABLE ALWAYS TRIGGER incident_guard;
ALTER TABLE public.incident ENABLE ALWAYS TRIGGER incident_immutable;
ALTER TABLE public.incident ENABLE ALWAYS TRIGGER incident_no_truncate;

REVOKE ALL ON public.incident FROM PUBLIC;
ALTER TABLE public.incident ENABLE ROW LEVEL SECURITY;
CREATE POLICY incident_read_definer ON public.incident FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY incident_insert_definer ON public.incident FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE public.incident FORCE ROW LEVEL SECURITY;

-- The post-remedy watch ------------------------------------------------------------------------------------------------------------------------------------------------------------------------

CREATE TABLE public.post_remedy_watch (
  post_remedy_watch_id text        NOT NULL CHECK (post_remedy_watch_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  tenant_id            text        NOT NULL REFERENCES public.tenant (tenant_id),
  decision_id          text        NOT NULL CHECK (decision_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  slot_key             text        NOT NULL CHECK (slot_key ~ '^[A-Za-z0-9_.:|-]{1,200}$'),
  slot_epoch           integer     NOT NULL CHECK (slot_epoch >= 1),
  grant_id             text        NOT NULL CHECK (grant_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  opens_at             timestamptz NOT NULL,
  closes_at            timestamptz NOT NULL,
  state                text        NOT NULL CHECK (state IN ('OPEN', 'CLOSED')),
  has_incident         boolean     NOT NULL DEFAULT false,
  result               text        CHECK (result IN ('NO_LATE_SUCCESS', 'LATE_SUCCESS')),
  closed_at            timestamptz,
  incident_id          text,
  evidence_hash        text        CHECK (evidence_hash ~ '^sha256:[0-9a-f]{64}$'),
  opened_event_id      text        NOT NULL CHECK (opened_event_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  closed_event_id      text        CHECK (closed_event_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  CONSTRAINT post_remedy_watch_pkey PRIMARY KEY (tenant_id, post_remedy_watch_id),
  CONSTRAINT post_remedy_watch_decision_key UNIQUE (tenant_id, decision_id),
  CONSTRAINT post_remedy_watch_opened_event_key UNIQUE (tenant_id, opened_event_id),
  CONSTRAINT post_remedy_watch_closed_event_key UNIQUE (tenant_id, closed_event_id),
  CONSTRAINT post_remedy_watch_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES public.incident (tenant_id, incident_id),
  CONSTRAINT post_remedy_watch_window CHECK (closes_at > opens_at),
  CONSTRAINT post_remedy_watch_events_differ CHECK (closed_event_id IS NULL OR closed_event_id <> opened_event_id),
  -- A1168: a watch that has an incident never holds the result NO_LATE_SUCCESS, and one that names an incident has the flag
  CONSTRAINT post_remedy_watch_no_late_success_with_incident CHECK (NOT (has_incident AND result = 'NO_LATE_SUCCESS')),
  CONSTRAINT post_remedy_watch_incident_flag CHECK (has_incident OR incident_id IS NULL),
  -- OPEN has no result, no closing instant, no closing event, no incident and no evidence hash; CLOSED has a result, an instant and an event, and an incident and the verifier's evidence hash exactly when the
  -- result is LATE_SUCCESS (A1133)
  CONSTRAINT post_remedy_watch_state_result CHECK (
    (state = 'OPEN' AND result IS NULL AND closed_at IS NULL AND closed_event_id IS NULL AND incident_id IS NULL AND evidence_hash IS NULL)
    OR (state = 'CLOSED' AND result IS NOT NULL AND closed_at IS NOT NULL AND closed_event_id IS NOT NULL
        AND ((result = 'LATE_SUCCESS') = (incident_id IS NOT NULL)) AND ((result = 'LATE_SUCCESS') = (evidence_hash IS NOT NULL))))
);
-- the sweeper's path: the open watches of a tenant, the window that ends first at the head
CREATE INDEX post_remedy_watch_open_due_idx ON public.post_remedy_watch (tenant_id, closes_at, post_remedy_watch_id) WHERE state = 'OPEN';
CREATE INDEX post_remedy_watch_slot_idx ON public.post_remedy_watch (tenant_id, slot_key, slot_epoch);
CREATE INDEX post_remedy_watch_incident_idx ON public.post_remedy_watch (tenant_id, incident_id) WHERE incident_id IS NOT NULL;

CREATE FUNCTION public.post_remedy_watch_guard() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_emitter text;
  v_type text;
  v_by text;
  v_seq bigint;
  v_at timestamptz;
  v_opened_seq bigint;
  v_inc_event text;
  v_inc_seq bigint;
  v_inc_at timestamptz;
BEGIN
  SELECT r.emitter INTO v_emitter FROM public.emitter_registry r WHERE r.login_power = 'outcome';
  IF TG_OP = 'INSERT' THEN
    IF NEW.has_incident OR NEW.state <> 'OPEN' OR NEW.result IS NOT NULL OR NEW.closed_at IS NOT NULL OR NEW.closed_event_id IS NOT NULL OR NEW.incident_id IS NOT NULL OR NEW.evidence_hash IS NOT NULL THEN
      RAISE EXCEPTION 'post_remedy_watch: a watch is created OPEN, with no result' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    SELECT l.event_type, l.written_by INTO v_type, v_by FROM public.record_event_lookup(NEW.opened_event_id) l;
    IF NOT FOUND OR v_type IS DISTINCT FROM 'POST_REMEDY_WATCH_OPENED' OR v_by IS DISTINCT FROM v_emitter THEN
      RAISE EXCEPTION 'post_remedy_watch: a watch is opened only with its POST_REMEDY_WATCH_OPENED Record event, written by Outcome, in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.state <> 'OPEN' THEN
    RAISE EXCEPTION 'post_remedy_watch: a closed watch never changes' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF (NEW.post_remedy_watch_id, NEW.tenant_id, NEW.decision_id, NEW.slot_key, NEW.slot_epoch, NEW.grant_id, NEW.opens_at, NEW.closes_at, NEW.opened_event_id)
     IS DISTINCT FROM (OLD.post_remedy_watch_id, OLD.tenant_id, OLD.decision_id, OLD.slot_key, OLD.slot_epoch, OLD.grant_id, OLD.opens_at, OLD.closes_at, OLD.opened_event_id) THEN
    RAISE EXCEPTION 'post_remedy_watch: the identity and the window of a watch never change' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- A1168: the one change of an OPEN watch that is not its close is the flag, false to true, written by incident_guard (trigger depth 2) while it holds this row; it never goes back, and a close never changes it.
  IF NEW.state = 'OPEN' THEN
    IF OLD.has_incident OR NOT NEW.has_incident OR pg_trigger_depth() < 2 THEN
      RAISE EXCEPTION 'post_remedy_watch: the only changes of a watch are the flag of its incident, written by the incident guard, and OPEN to CLOSED, once' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF NEW.state <> 'CLOSED' OR NEW.has_incident IS DISTINCT FROM OLD.has_incident THEN
    RAISE EXCEPTION 'post_remedy_watch: the only change of a watch is OPEN to CLOSED, once, and a close never changes the flag of its incident' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT l.event_type, l.written_by, l.seq, l.event_at INTO v_type, v_by, v_seq, v_at FROM public.record_event_lookup(NEW.closed_event_id) l;
  IF NOT FOUND OR v_type IS DISTINCT FROM 'POST_REMEDY_WATCH_CLOSED' OR v_by IS DISTINCT FROM v_emitter THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch closes only with its POST_REMEDY_WATCH_CLOSED Record event, written by Outcome, in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT l.seq INTO v_opened_seq FROM public.record_event_lookup(OLD.opened_event_id) l;
  IF NOT FOUND OR v_seq <= v_opened_seq THEN
    RAISE EXCEPTION 'post_remedy_watch: the closing event must come after the opening event in the chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.closed_at IS DISTINCT FROM v_at THEN
    RAISE EXCEPTION 'post_remedy_watch: closed_at is the instant of the closing event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.result = 'NO_LATE_SUCCESS' AND v_at < OLD.closes_at THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch closes with no late success only when its window is over' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- A1129, A1168: a watch that has an incident never closes with no late success; it closes only on a late success naming that incident (below). The flag is the guarantee at every isolation level: it is
  -- written under the row lock, so a closer from an older snapshot meets a write conflict (40001) before it gets here, and a closer at READ COMMITTED reads the flag in OLD. The incident rows are asked
  -- as well, for a row that never got the flag.
  IF NEW.result = 'NO_LATE_SUCCESS' AND (OLD.has_incident OR EXISTS (SELECT 1 FROM public.incident i WHERE i.tenant_id = NEW.tenant_id AND i.decision_id = NEW.decision_id)) THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch that has an incident does not close with no late success' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.result = 'LATE_SUCCESS' AND NOT EXISTS (SELECT 1 FROM public.incident i WHERE i.tenant_id = NEW.tenant_id AND i.incident_id = NEW.incident_id
       AND i.decision_id = NEW.decision_id AND i.slot_key = NEW.slot_key AND i.slot_epoch = NEW.slot_epoch) THEN
    RAISE EXCEPTION 'post_remedy_watch: a late success names an incident of the same remedy and slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- the late close comes after the INCIDENT_OPENED event of the incident it names, in the chain and in time (as a close with no late success comes after the opening event of its watch)
  IF NEW.result = 'LATE_SUCCESS' THEN
    SELECT i.opened_event_id INTO v_inc_event FROM public.incident i WHERE i.tenant_id = NEW.tenant_id AND i.incident_id = NEW.incident_id;
    SELECT l.seq, l.event_at INTO v_inc_seq, v_inc_at FROM public.record_event_lookup(v_inc_event) l;
    IF NOT FOUND OR v_seq <= v_inc_seq OR v_at < v_inc_at THEN
      RAISE EXCEPTION 'post_remedy_watch: a late success closes only after the INCIDENT_OPENED event of its incident' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.post_remedy_watch_guard() FROM PUBLIC;
CREATE TRIGGER post_remedy_watch_guard BEFORE INSERT OR UPDATE ON public.post_remedy_watch FOR EACH ROW EXECUTE FUNCTION public.post_remedy_watch_guard();
CREATE TRIGGER post_remedy_watch_no_delete BEFORE DELETE ON public.post_remedy_watch FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER post_remedy_watch_no_truncate BEFORE TRUNCATE ON public.post_remedy_watch FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.post_remedy_watch ENABLE ALWAYS TRIGGER post_remedy_watch_guard;
ALTER TABLE public.post_remedy_watch ENABLE ALWAYS TRIGGER post_remedy_watch_no_delete;
ALTER TABLE public.post_remedy_watch ENABLE ALWAYS TRIGGER post_remedy_watch_no_truncate;

REVOKE ALL ON public.post_remedy_watch FROM PUBLIC;
ALTER TABLE public.post_remedy_watch ENABLE ROW LEVEL SECURITY;
CREATE POLICY post_remedy_watch_read_definer ON public.post_remedy_watch FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY post_remedy_watch_insert_definer ON public.post_remedy_watch FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
CREATE POLICY post_remedy_watch_close_definer ON public.post_remedy_watch FOR UPDATE TO CURRENT_USER USING (tenant_id = decision_login_tenant()) WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE public.post_remedy_watch FORCE ROW LEVEL SECURITY;

-- The writers and the readers: SECURITY DEFINER, EXECUTE for outcome_rw alone, the tenant from the calling Outcome login ---------------------------------------------------------------------------

-- Open the watch of a remedy. The slot is the remedy's: it exists in this tenant, has been dispatched (it is not RESERVED) and is not RELEASED, and is held by this decision and this grant (A944: a slot
-- that has left RESERVED keeps its grant and its decision). The opening event is checked by the guard trigger.
CREATE FUNCTION public.post_remedy_watch_open(p_watch_id text, p_decision_id text, p_slot_key text, p_slot_epoch integer, p_grant_id text, p_opens_at timestamptz, p_closes_at timestamptz, p_opened_event_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_slot public.effect_slot%ROWTYPE;
BEGIN
  SELECT * INTO v_slot FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
  IF NOT FOUND OR v_slot.state IN ('RESERVED', 'RELEASED')
     OR v_slot.holder_decision_id IS DISTINCT FROM p_decision_id OR v_slot.last_grant_id IS DISTINCT FROM p_grant_id THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch is of a dispatched slot of this tenant, held by its decision and its grant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.post_remedy_watch (post_remedy_watch_id, tenant_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, opened_event_id)
  VALUES (p_watch_id, v_tenant, p_decision_id, p_slot_key, p_slot_epoch, p_grant_id, p_opens_at, p_closes_at, 'OPEN', p_opened_event_id);
END $$;

-- Close a watch, once, with the Record event that says so. `closed_at` is the instant of that event, read from the Record here and checked again by the guard trigger; the result, the incident, the
-- evidence hash (the verifier's, of a late success only, A1133) and the rules of the closing event are the guard's. No effect finding is written against any slot by this function or any other here.
CREATE FUNCTION public.post_remedy_watch_close(p_watch_id text, p_result text, p_incident_id text, p_evidence_hash text, p_closed_event_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_row public.post_remedy_watch%ROWTYPE;
  v_at timestamptz;
BEGIN
  SELECT * INTO v_row FROM public.post_remedy_watch w WHERE w.tenant_id = v_tenant AND w.post_remedy_watch_id = p_watch_id FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'post_remedy_watch: no such watch' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_row.state <> 'OPEN' THEN
    RAISE EXCEPTION 'post_remedy_watch: the watch is closed already' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- A1129: the incident is looked for after the lock on the watch row is held, so an incident opened by a concurrent transaction is seen (incident_open takes the same lock); the guard trigger asks again.
  IF p_result = 'NO_LATE_SUCCESS' AND (v_row.has_incident OR EXISTS (SELECT 1 FROM public.incident i WHERE i.tenant_id = v_tenant AND i.decision_id = v_row.decision_id)) THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch that has an incident does not close with no late success' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT l.event_at INTO v_at FROM public.record_event_lookup(p_closed_event_id) l;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'post_remedy_watch: a watch closes only with a Record event that is in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  UPDATE public.post_remedy_watch w SET state = 'CLOSED', result = p_result, closed_at = v_at, incident_id = p_incident_id, evidence_hash = p_evidence_hash, closed_event_id = p_closed_event_id
  WHERE w.tenant_id = v_tenant AND w.post_remedy_watch_id = p_watch_id;
END $$;

-- Open the incident of a late success. It is found inside an OPEN watch of the remedy (the watch row is locked, A1129); `opened_at` is the instant of the INCIDENT_OPENED event. It records the FULL realised
-- magnitude (A1134) and needs no exposure entry: the reservation may already be released, and a real effect is never refused from the Record. The unit is an opaque pack code, only its shape is checked.
CREATE FUNCTION public.incident_open(p_incident_id text, p_decision_id text, p_slot_key text, p_slot_epoch integer, p_unit text, p_magnitude bigint, p_opened_event_id text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_state text;
  v_at timestamptz;
BEGIN
  -- A1129: the watch row is locked (open-incident and close-watch serialise on it), and the watch is read as OPEN inside the lock; incident_guard asks again for any other writer.
  SELECT w.state INTO v_state FROM public.post_remedy_watch w
   WHERE w.tenant_id = v_tenant AND w.decision_id = p_decision_id AND w.slot_key = p_slot_key AND w.slot_epoch = p_slot_epoch FOR UPDATE;
  IF NOT FOUND OR v_state IS DISTINCT FROM 'OPEN' THEN
    RAISE EXCEPTION 'incident: an incident is opened inside an open watch of its remedy and slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT l.event_at INTO v_at FROM public.record_event_lookup(p_opened_event_id) l;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'incident: an incident is opened only with a Record event that is in this tenant''s chain' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.incident (incident_id, tenant_id, decision_id, slot_key, slot_epoch, unit, magnitude, kind, state, opened_at, opened_event_id)
  VALUES (p_incident_id, v_tenant, p_decision_id, p_slot_key, p_slot_epoch, p_unit, p_magnitude, 'LATE_SUCCESS', 'OPEN', v_at, p_opened_event_id);
END $$;

-- The readers: the calling Outcome login's tenant's rows, and no other.
CREATE FUNCTION public.post_remedy_watch_read(p_watch_id text) RETURNS SETOF public.post_remedy_watch
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.effect_slot_outcome_login_tenant();
BEGIN
  RETURN QUERY SELECT w.* FROM public.post_remedy_watch w WHERE w.tenant_id = v_tenant AND w.post_remedy_watch_id = p_watch_id;
END $$;

-- The open watches, the window that ends first at the head (the sweeper's path), at most p_limit of them.
CREATE FUNCTION public.post_remedy_watch_list_open(p_limit integer) RETURNS SETOF public.post_remedy_watch
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.effect_slot_outcome_login_tenant();
BEGIN
  IF p_limit IS NULL OR p_limit < 1 THEN
    RAISE EXCEPTION 'post_remedy_watch: a list asks for at least one row' USING ERRCODE = 'check_violation';
  END IF;
  RETURN QUERY SELECT w.* FROM public.post_remedy_watch w WHERE w.tenant_id = v_tenant AND w.state = 'OPEN' ORDER BY w.closes_at, w.post_remedy_watch_id LIMIT p_limit;
END $$;

CREATE FUNCTION public.incident_read(p_incident_id text) RETURNS SETOF public.incident
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.effect_slot_outcome_login_tenant();
BEGIN
  RETURN QUERY SELECT i.* FROM public.incident i WHERE i.tenant_id = v_tenant AND i.incident_id = p_incident_id;
END $$;

REVOKE ALL ON FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, timestamptz, timestamptz, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.post_remedy_watch_close(text, text, text, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.incident_open(text, text, text, integer, text, bigint, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.post_remedy_watch_read(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.post_remedy_watch_list_open(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.incident_read(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.post_remedy_watch_open(text, text, text, integer, text, timestamptz, timestamptz, text) TO outcome_rw;
GRANT EXECUTE ON FUNCTION public.post_remedy_watch_close(text, text, text, text, text) TO outcome_rw;
GRANT EXECUTE ON FUNCTION public.incident_open(text, text, text, integer, text, bigint, text) TO outcome_rw;
GRANT EXECUTE ON FUNCTION public.post_remedy_watch_read(text) TO outcome_rw;
GRANT EXECUTE ON FUNCTION public.post_remedy_watch_list_open(integer) TO outcome_rw;
GRANT EXECUTE ON FUNCTION public.incident_read(text) TO outcome_rw;
