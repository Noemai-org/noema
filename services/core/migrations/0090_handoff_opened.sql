-- 0090: the once-only opening of a handoff (EXE-18; REQ-TRU-010, REQ-SEC-004, REQ-AUD-001; INV-12, INV-30; A1875, A1879, A1891, DEC-2026-12-24-rulings-a1850-a1876). Forward-only: never edited after
-- merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0090 is free beside the blocks the open pull requests hold (0074, 0080 to 0084, 0100 to 0109); the later to merge renumbers (A34).
--
-- What a handoff is. There is no handoff table: a handoff is the ESCALATE disposition decision the Record already holds (A1906: no second handoff record). Its reference is the decision's own, with the prefix
-- changed: `hof_X` is the handoff of `dec_X`. The decisions of one matter for one reason are one handoff (handoff_one, A2037), so each of their references names it. A reference that names no ESCALATE decision of
-- the login's tenant is no handoff. Nor is a decision on one step of a handoff: it names the disposition it follows.
--
-- handoff_opened: one row for a handoff an authorised operator opened, keyed by (tenant, reference). The row says nothing of its own: a trigger compares who, when and which event with the HANDOFF_OPENED Record
-- event it names, for every writer, the owner and a superuser included, so a row cannot exist without its event, nor name another person, time or handoff. A second opening finds the row and writes nothing.
-- Insert-only: no row is edited, deleted or truncated by any role.
--
-- Who writes it: the tenant's admin emitter login (0042) through the two functions below, in the transaction that appends HANDOFF_OPENED. The tenant is the login's, never an argument (INV-12). Outcome reads it
-- (it issues the verdict of a console-only handoff, A1891); no other power holds a privilege.
-- A handoff is opened only when its decision event names a mode in which a matter is handed off (`mode`: ASSISTED or GOVERNED; handoff_mode_live). SHADOW is refused (A1891), and so are no mode, OFF, READ and a
-- word that is no mode.

CREATE TABLE public.handoff_opened (
  tenant_id   text        NOT NULL REFERENCES public.tenant (tenant_id),
  handoff_ref text        NOT NULL CHECK (handoff_ref ~ '^hof_[0-9A-Za-z]{2,32}$'),
  opened_by   text        NOT NULL CHECK (opened_by ~ '^operator:.'),
  opened_at   timestamptz NOT NULL,
  event_id    text        NOT NULL,
  -- the primary key is the one index of the one query path (is this handoff open?) and the unique column that makes the opening once-only
  CONSTRAINT handoff_opened_pkey PRIMARY KEY (tenant_id, handoff_ref),
  CONSTRAINT handoff_opened_event_key UNIQUE (tenant_id, event_id)
);

-- The modes of a decision in which its matter is handed off, for the opening, the verification (0092) and the count of what waits (0094). It names what is allowed: anything else, NULL included, is false, never NULL.
CREATE FUNCTION public.handoff_mode_live(p_mode text) RETURNS boolean
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$ SELECT COALESCE(p_mode IN ('ASSISTED', 'GOVERNED'), false) $$;
REVOKE ALL ON FUNCTION public.handoff_mode_live(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_mode_live(text) TO record_append, outcome_rw;

GRANT CREATE ON SCHEMA public TO record_append;

-- The decisions that hand a matter over: Trust's ESCALATE decisions of their own. A decision on one step of a handoff names the disposition it follows, and is none.
CREATE VIEW public.handoff_decision AS
  SELECT e.tenant_id, e.seq, e.at, e.correlation_id, e.payload, 'hof_' || substr(e.object_ref, 5) AS handoff_ref FROM public.record_event e
    WHERE e.event_type = 'DECISION_MADE' AND e.payload ->> 'decision_outcome' = 'ESCALATE' AND NOT e.payload ? 'disposition_decision_id' AND e.written_by = 'core-trust'
      AND e.object_ref ~ '^dec_[0-9A-Za-z]{2,32}$';
ALTER VIEW public.handoff_decision OWNER TO record_append;
REVOKE ALL ON public.handoff_decision FROM PUBLIC;

-- One handoff for each matter and reason (A2037). An evaluation that runs again over newer evidence (after a crash, a WAIT or beside another one) puts one more ESCALATE on the Record. None is dropped or
-- rewritten: the decisions of one correlation with the same first reason are one handoff, and this function alone says which of them stands for it. It is the first one that can arrive: decided in a live mode
-- before any that was not, bound to a setting before any that was not (opening one with no setting proves nothing), and then the oldest. So a later decision takes the place of an earlier one only when that one
-- could never arrive. A decision that gives no reason is one of its own. NULL: the reference names no handoff of the tenant.
-- 0092 puts one rule before these, once there is a verification to ask about: a handoff that arrived stands for its matter for good.
-- The list, the count, the opening, the verification and the move of the investigation all ask here (0092 to 0094). Index: record_event_correlation_idx (0001). No login may call it.
CREATE FUNCTION public.handoff_one(p_tenant text, p_handoff_ref text) RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT s.handoff_ref
    FROM public.record_event e
    JOIN public.handoff_decision d ON d.tenant_id = e.tenant_id AND d.seq = e.seq
    JOIN public.handoff_decision s ON s.tenant_id = d.tenant_id AND s.correlation_id = d.correlation_id
      AND (s.seq = d.seq OR s.payload -> 'reason_codes' ->> 0 = d.payload -> 'reason_codes' ->> 0)
    WHERE e.tenant_id = p_tenant AND e.object_ref = 'dec_' || substr(p_handoff_ref, 5) AND d.handoff_ref = p_handoff_ref
    ORDER BY public.handoff_mode_live(s.payload ->> 'mode') DESC, (s.payload -> 'handoff_setting' ->> 'config_version' IS NOT NULL) DESC, s.seq LIMIT 1
$$;
ALTER FUNCTION public.handoff_one(text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_one(text, text) FROM PUBLIC;

-- The handoff a reference belongs to, in the calling login's tenant: the reference that stands for it, and that decision's correlation, mode (NULL when it recorded none) and bound setting. No row when the
-- reference names no handoff of the tenant.
CREATE FUNCTION public.handoff_disposition(p_handoff_ref text)
RETURNS TABLE (o_handoff_ref text, o_correlation_id text, o_mode text, o_capability_id text, o_config_version bigint)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write'); v_ref text := public.handoff_one(v_tenant, p_handoff_ref);
BEGIN
  RETURN QUERY SELECT d.handoff_ref, d.correlation_id, d.payload ->> 'mode', d.payload -> 'handoff_setting' ->> 'capability_id', (d.payload -> 'handoff_setting' ->> 'config_version')::bigint
    FROM public.record_event e JOIN public.handoff_decision d ON d.tenant_id = e.tenant_id AND d.seq = e.seq
    WHERE e.tenant_id = v_tenant AND e.object_ref = 'dec_' || substr(v_ref, 5);
END $$;
ALTER FUNCTION public.handoff_disposition(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_disposition(text) FROM PUBLIC;

-- The row says what its event says. SECURITY DEFINER and owned by record_append, which reads the Record; the tenant is the row's, and the policies below admit the row only for the login's own.
CREATE FUNCTION public.handoff_opened_bound() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = NEW.tenant_id AND e.event_id = NEW.event_id AND e.event_type = 'HANDOFF_OPENED' AND e.written_by = 'admin'
                   AND e.object_ref = NEW.handoff_ref AND e.payload ->> 'handoff_ref' = NEW.handoff_ref AND e.actor = NEW.opened_by AND e.at = NEW.opened_at) THEN
    RAISE EXCEPTION 'handoff opened: a handoff is opened only with its own HANDOFF_OPENED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.handoff_opened_bound() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_opened_bound() FROM PUBLIC;

CREATE TRIGGER handoff_opened_bound BEFORE INSERT ON public.handoff_opened FOR EACH ROW EXECUTE FUNCTION public.handoff_opened_bound();
CREATE TRIGGER handoff_opened_immutable BEFORE UPDATE OR DELETE ON public.handoff_opened FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER handoff_opened_no_truncate BEFORE TRUNCATE ON public.handoff_opened FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.handoff_opened ENABLE ALWAYS TRIGGER handoff_opened_bound;
ALTER TABLE public.handoff_opened ENABLE ALWAYS TRIGGER handoff_opened_immutable;
ALTER TABLE public.handoff_opened ENABLE ALWAYS TRIGGER handoff_opened_no_truncate;

REVOKE ALL ON public.handoff_opened FROM PUBLIC;
GRANT SELECT ON public.handoff_opened TO outcome_rw;
GRANT SELECT, INSERT ON public.handoff_opened TO record_append;   -- the owner of the functions; the policies admit it for an admin emitter login's own tenant only
ALTER TABLE public.handoff_opened ENABLE ROW LEVEL SECURITY;
CREATE POLICY handoff_opened_outcome_read ON public.handoff_opened FOR SELECT TO outcome_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY handoff_opened_control_plane_read ON public.handoff_opened FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY handoff_opened_control_plane_write ON public.handoff_opened FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
ALTER TABLE public.handoff_opened FORCE ROW LEVEL SECURITY;

-- The lock and the read. It serialises the openings of one matter and returns the login's tenant, the reference of the handoff that p_handoff_ref belongs to, its decision's correlation and mode and, when it is open
-- already, the first opening. No row when the reference names no handoff of the login's tenant (another tenant's reads the same as none). A login that is not a tenant's admin emitter login is refused (42501).
-- It writes nothing.
CREATE FUNCTION public.handoff_open_lock_t(p_handoff_ref text)
RETURNS TABLE (o_tenant_id text, o_handoff_ref text, o_correlation_id text, o_mode text, o_opened_by text, o_opened_at timestamptz, o_event_id text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_correlation text;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff opened: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT d.o_correlation_id INTO v_correlation FROM public.handoff_disposition(p_handoff_ref) d;
  PERFORM pg_advisory_xact_lock(hashtextextended('handoff-opened:' || v_tenant || '/' || COALESCE(v_correlation, ''), 0));
  RETURN QUERY SELECT v_tenant, d.o_handoff_ref, d.o_correlation_id, d.o_mode, h.opened_by, h.opened_at, h.event_id
    FROM public.handoff_disposition(p_handoff_ref) d LEFT JOIN public.handoff_opened h ON h.tenant_id = v_tenant AND h.handoff_ref = d.o_handoff_ref;
END $$;
ALTER FUNCTION public.handoff_open_lock_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_open_lock_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_open_lock_t(text) TO record_emitter;

-- The one way in: the row of the HANDOFF_OPENED event this transaction appended. Who, when and which handoff are the event's, never an argument. Returns when.
CREATE FUNCTION public.handoff_open_apply_t(p_event_id text) RETURNS timestamptz
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); e record; d record;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff opened: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT r.object_ref, r.actor, r.at INTO e FROM public.record_event r WHERE r.tenant_id = v_tenant AND r.event_id = p_event_id AND r.event_type = 'HANDOFF_OPENED';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'handoff opened: there is no such HANDOFF_OPENED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT * INTO d FROM public.handoff_disposition(e.object_ref);
  IF NOT FOUND OR d.o_handoff_ref <> e.object_ref OR NOT public.handoff_mode_live(d.o_mode) THEN
    RAISE EXCEPTION 'handoff opened: the reference names no handoff that can be opened' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.handoff_opened (tenant_id, handoff_ref, opened_by, opened_at, event_id) VALUES (v_tenant, e.object_ref, e.actor, e.at, p_event_id);
  RETURN e.at;
END $$;
ALTER FUNCTION public.handoff_open_apply_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_open_apply_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_open_apply_t(text) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
