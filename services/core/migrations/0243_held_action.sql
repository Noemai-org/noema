-- 0243: the stored hold of an action and the once-only decision an operator takes on it (UI-08; O9 of docs#485, Interim; A2381; REQ-TRU-017, REQ-TRU-007, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-11,
-- INV-12, INV-17; AGENT-08, AGENT-16). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- PLACEHOLDER NUMBER above the highest claimed on an open pull request on 30 Dec 2026 (0242, noema#2040); the later pull request to merge renumbers (A2304, A2355) and `Migrate` accepts a gap.
--
-- held_action: one row for a hold Trust made on an action, with what an operator is shown and must be able to rely on: the action in plain words, the hold reason (a reason code and its words), the
-- evidence snapshot (masked facts), the policy version, the release condition (O4), the state of the action when it was held (NOT_COMMITTED, NOT_SENT or SENT_RESULT_UNKNOWN), the reason an override is
-- not offered (NULL when it is), who asked for the action (maker-checker), the hash the fresh decision is bound to (O4) and the expiry. Insert-only: a hold is never edited. What happens to it later is
-- another row (held_decision) or the Record, never a changed row. `version` is made by the database from the row's content (the seal trigger), so no writer chooses it and a version names exactly one
-- content; it uses letters only, so that no run of digits is in it (the Record's guard of digit runs, AGENT-13). `not_after` and `created_at` have NO default: the writer passes its clock and the
-- enterprise's own expiry, and a row with neither is refused (AGENT-16; the value of a hold ceiling is the Founder's and is not in this file).
--
-- held_decision: the once-only decision of an operator on a hold. Bound to the HOLD_DECISION_RECORDED Record event it names, for every writer, the owner and a superuser included: who, when, which hold, which
-- version, which decision, the hash of the operator's words and the hash of what the operator was shown must be the event's own (the Record first). It refuses what O9 forbids at the database too:
-- a hold whose result is unknown takes only a re-check and a recorded outcome, never an override or a refusal (INV-07); every other hold takes only an override or a refusal; a decision after the hold expired
-- (`not_after`), on another version than the stored one, by the person who asked for the action, or with no words (except a re-check) is refused. A hold takes one override, refusal or recorded outcome
-- in all (a unique index); a re-check may be asked again. Insert-only: no row is edited, deleted or truncated by any role.
--
-- Who writes: held_action by Trust's own login (trust_rw, bound to its tenant by row security, as 0215 does); held_decision by the tenant's admin emitter login through the two functions below, in the transaction that
-- appends HOLD_DECISION_RECORDED. Who reads: Trust reads both (it makes a fresh decision after an override and never from nothing); the console reads one hold of its own tenant through console_held_t, and holds no
-- privilege on any table.

GRANT CREATE ON SCHEMA public TO record_append;   -- so that the functions can be owned by it; revoked at the end, as 0205, 0232 and 0235 do

CREATE TABLE public.held_action (
  tenant_id                text        NOT NULL REFERENCES public.tenant (tenant_id),
  hold_ref                 text        NOT NULL CHECK (hold_ref ~ '^hld_[0-9A-Za-z]{2,32}$'),
  investigation_id         text        NOT NULL CHECK (investigation_id ~ '^inv_[0-9A-Za-z]{2,32}$'),
  correlation_id           text        NOT NULL CHECK (correlation_id ~ '^corr_[0-9A-Za-z]{2,32}$'),
  decision_id              text        NOT NULL CHECK (decision_id ~ '^dec_[0-9A-Za-z]{2,32}$'),
  intent_hash              text        NOT NULL CHECK (intent_hash ~ '^sha256:[0-9a-f]{64}$'),
  requested_by             text        NOT NULL CHECK (requested_by ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),   -- the one principal id format: who asked for the action (maker-checker)
  execution_state          text        NOT NULL CHECK (execution_state IN ('NOT_COMMITTED', 'NOT_SENT', 'SENT_RESULT_UNKNOWN')),
  reason_code              text        NOT NULL CHECK (reason_code ~ '^[a-z][a-z0-9_.]*$'),                    -- a core code or a pack code (O7: the list is the pack's; this is its shape)
  hold_reason              text        NOT NULL CHECK (hold_reason <> ''),
  advice                   text        CHECK (advice IS NULL OR advice <> ''),                                    -- DO_NOT_RESEND for an unknown result
  release_condition        text        NOT NULL CHECK (release_condition <> ''),                                 -- O4: each hold records its release condition
  action_text              text        NOT NULL CHECK (action_text <> ''),
  target_masked            text        CHECK (target_masked IS NULL OR target_masked <> ''),
  evidence                 jsonb       NOT NULL CHECK (jsonb_typeof(evidence) = 'array'),                        -- masked facts, [{"label": "...", "value": "..."}], as the operator is shown them
  policy_version           text        NOT NULL CHECK (policy_version ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$'),
  override_disabled_reason text        CHECK (override_disabled_reason IS NULL OR override_disabled_reason <> ''), -- NULL: an override is offered; else the plain reason it is not (a prohibition, contradictory evidence)
  created_at               timestamptz NOT NULL,
  not_after                timestamptz NOT NULL,
  version                  text        NOT NULL DEFAULT 'unsealed' CHECK (version ~ '^h[a-z]{64}$'),             -- made by held_action_seal; the default is replaced before the row exists
  CONSTRAINT held_action_pkey PRIMARY KEY (tenant_id, hold_ref),
  CONSTRAINT held_action_decision_key UNIQUE (tenant_id, decision_id),
  CONSTRAINT held_action_expiry_after_creation CHECK (not_after > created_at),
  CONSTRAINT held_action_unknown_says_do_not_resend CHECK (execution_state <> 'SENT_RESULT_UNKNOWN' OR advice = 'DO_NOT_RESEND')
);
-- the one query path of the console and of the decision: the latest hold of one action
CREATE INDEX held_action_investigation_idx ON public.held_action (tenant_id, investigation_id, created_at DESC);

-- The hash of what the operator is shown: the hold reason and the evidence snapshot, as the database spells them. jsonb has one text form for one value, so the same facts have one hash.
CREATE FUNCTION public.held_evidence_hash(p_reason text, p_evidence jsonb) RETURNS text
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$ SELECT 'sha256:' || encode(sha256(convert_to(p_reason || E'\n' || p_evidence::text, 'UTF8')), 'hex') $$;
REVOKE ALL ON FUNCTION public.held_evidence_hash(text, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.held_evidence_hash(text, jsonb) TO trust_rw, record_append;

-- The version of a hold: the letters-only spelling of the SHA-256 of every member an operator is shown or that binds the hold, so a version names exactly one content.
CREATE FUNCTION public.held_version_of(p_hold public.held_action) RETURNS text
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$
  SELECT 'h' || translate(encode(sha256(convert_to(concat_ws(E'\n', p_hold.hold_ref, p_hold.investigation_id, p_hold.decision_id, p_hold.intent_hash, p_hold.requested_by, p_hold.execution_state, p_hold.reason_code,
                                                     p_hold.hold_reason, COALESCE(p_hold.advice, ''), p_hold.release_condition, p_hold.action_text, COALESCE(p_hold.target_masked, ''), p_hold.evidence::text,
                                                     p_hold.policy_version, COALESCE(p_hold.override_disabled_reason, ''), extract(epoch FROM p_hold.created_at)::text, extract(epoch FROM p_hold.not_after)::text), 'UTF8')), 'hex'), '0123456789', 'ghijklmnop')
$$;
REVOKE ALL ON FUNCTION public.held_version_of(public.held_action) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.held_version_of(public.held_action) TO trust_rw, record_append;

CREATE FUNCTION public.held_action_seal() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  NEW.version := public.held_version_of(NEW);
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.held_action_seal() FROM PUBLIC;

CREATE TRIGGER held_action_seal BEFORE INSERT ON public.held_action FOR EACH ROW EXECUTE FUNCTION public.held_action_seal();
CREATE TRIGGER held_action_immutable BEFORE UPDATE OR DELETE ON public.held_action FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER held_action_no_truncate BEFORE TRUNCATE ON public.held_action FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.held_action ENABLE ALWAYS TRIGGER held_action_seal;
ALTER TABLE public.held_action ENABLE ALWAYS TRIGGER held_action_immutable;
ALTER TABLE public.held_action ENABLE ALWAYS TRIGGER held_action_no_truncate;

REVOKE ALL ON public.held_action FROM PUBLIC;
GRANT SELECT, INSERT ON public.held_action TO trust_rw;
GRANT SELECT ON public.held_action TO record_append;   -- the owner of the functions: they read the login's own tenant's rows by the policies below
ALTER TABLE public.held_action ENABLE ROW LEVEL SECURITY;
CREATE POLICY held_action_trust_read ON public.held_action FOR SELECT TO trust_rw USING (tenant_id = public.decision_login_tenant());
CREATE POLICY held_action_trust_write ON public.held_action FOR INSERT TO trust_rw WITH CHECK (tenant_id = public.decision_login_tenant());
CREATE POLICY held_action_control_plane_read ON public.held_action FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY held_action_console_read ON public.held_action FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
ALTER TABLE public.held_action FORCE ROW LEVEL SECURITY;

CREATE TABLE public.held_decision (
  tenant_id    text        NOT NULL REFERENCES public.tenant (tenant_id),
  event_id     text        NOT NULL,
  hold_ref     text        NOT NULL,
  hold_version text        NOT NULL CHECK (hold_version ~ '^h[a-z]{64}$'),
  decision     text        NOT NULL CHECK (decision IN ('OVERRIDE', 'REFUSE', 'RECHECK', 'RECORD_OUTCOME')),
  reason       text        NOT NULL,                                                                              -- the operator's own words AFTER the standard redactor has masked them (O9): the same text as the Record event's reason_masked, which a trigger holds this row to; the unmasked words are never stored, and the Record event carries their hash. Empty for a re-check only
  observed     text        CHECK (observed IN ('HAPPENED', 'DID_NOT_HAPPEN')),                                    -- for RECORD_OUTCOME only: the operator's attestation, never a verdict (INV-04)
  decided_by   text        NOT NULL CHECK (decided_by ~ '^operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),
  decided_at   timestamptz NOT NULL,
  CONSTRAINT held_decision_pkey PRIMARY KEY (tenant_id, event_id),
  CONSTRAINT held_decision_hold_fkey FOREIGN KEY (tenant_id, hold_ref) REFERENCES public.held_action (tenant_id, hold_ref),
  CONSTRAINT held_decision_words_unless_recheck CHECK ((decision = 'RECHECK') = (reason = '')),
  CONSTRAINT held_decision_observed_only_for_an_outcome CHECK ((decision = 'RECORD_OUTCOME') = (observed IS NOT NULL))
);
-- A hold takes one override, refusal or recorded outcome in all: the unique index is the once-only. A re-check may be asked again.
CREATE UNIQUE INDEX held_decision_once_key ON public.held_decision (tenant_id, hold_ref) WHERE decision <> 'RECHECK';
CREATE INDEX held_decision_hold_idx ON public.held_decision (tenant_id, hold_ref, decided_at);

-- The row says what its event says and what O9 allows. SECURITY DEFINER and owned by record_append, which reads the Record; the policies below admit the row only for the login's own tenant.
CREATE FUNCTION public.held_decision_bound() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE h public.held_action;
BEGIN
  SELECT * INTO h FROM public.held_action a WHERE a.tenant_id = NEW.tenant_id AND a.hold_ref = NEW.hold_ref;
  IF NOT FOUND OR h.version <> NEW.hold_version THEN
    RAISE EXCEPTION 'held decision: the hold is not the one the decision was taken on (a changed hold is void, O4)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.decided_at > h.not_after THEN
    RAISE EXCEPTION 'held decision: the hold has expired (an expiry voids a hold, O4)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF (h.execution_state = 'SENT_RESULT_UNKNOWN') <> (NEW.decision IN ('RECHECK', 'RECORD_OUTCOME')) THEN
    RAISE EXCEPTION 'held decision: a hold whose result is unknown takes only a re-check and a recorded outcome, and no other hold takes them (INV-07, O9)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.decision = 'OVERRIDE' AND h.override_disabled_reason IS NOT NULL THEN
    RAISE EXCEPTION 'held decision: an override is not offered on this hold' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.decided_by = 'operator:' || h.requested_by THEN
    RAISE EXCEPTION 'held decision: the person who asked for the action does not decide on its hold (maker-checker, O9)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = NEW.tenant_id AND e.event_id = NEW.event_id AND e.event_type = 'HOLD_DECISION_RECORDED' AND e.written_by = 'admin'
                   AND e.object_ref = NEW.hold_ref AND e.actor = NEW.decided_by AND e.at = NEW.decided_at
                   AND e.payload ->> 'hold_version' = NEW.hold_version AND e.payload ->> 'decision' = NEW.decision
                   AND e.payload ->> 'reason_masked' = NEW.reason
                   AND e.payload ->> 'evidence_hash' = public.held_evidence_hash(h.hold_reason, h.evidence)
                   AND e.payload ->> 'policy_version' = h.policy_version
                   AND e.payload ->> 'observed' IS NOT DISTINCT FROM NEW.observed) THEN
    RAISE EXCEPTION 'held decision: a decision is stored only with its own HOLD_DECISION_RECORDED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.held_decision_bound() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.held_decision_bound() FROM PUBLIC;

CREATE TRIGGER held_decision_bound BEFORE INSERT ON public.held_decision FOR EACH ROW EXECUTE FUNCTION public.held_decision_bound();
CREATE TRIGGER held_decision_immutable BEFORE UPDATE OR DELETE ON public.held_decision FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER held_decision_no_truncate BEFORE TRUNCATE ON public.held_decision FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.held_decision ENABLE ALWAYS TRIGGER held_decision_bound;
ALTER TABLE public.held_decision ENABLE ALWAYS TRIGGER held_decision_immutable;
ALTER TABLE public.held_decision ENABLE ALWAYS TRIGGER held_decision_no_truncate;

REVOKE ALL ON public.held_decision FROM PUBLIC;
GRANT SELECT ON public.held_decision TO trust_rw;
GRANT SELECT, INSERT ON public.held_decision TO record_append;   -- the owner of the functions; the policies admit it for an admin emitter login's own tenant only
ALTER TABLE public.held_decision ENABLE ROW LEVEL SECURITY;
CREATE POLICY held_decision_trust_read ON public.held_decision FOR SELECT TO trust_rw USING (tenant_id = public.decision_login_tenant());
CREATE POLICY held_decision_control_plane_read ON public.held_decision FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY held_decision_control_plane_write ON public.held_decision FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
CREATE POLICY held_decision_console_read ON public.held_decision FOR SELECT TO record_append USING (tenant_id = public.console_login_tenant());
ALTER TABLE public.held_decision FORCE ROW LEVEL SECURITY;


-- The lock and the read of the hold an operator decides on. It serialises the decisions on one hold and returns the login's tenant, the hold of the action (the latest of the investigation) and what is
-- already decided on it. No row when the action has no hold of the login's tenant (another tenant's reads as none). A login that is not a tenant's admin emitter login is refused (42501). It writes nothing.
CREATE FUNCTION public.held_decide_lock_t(p_investigation_id text)
RETURNS TABLE (o_tenant_id text, o_hold_ref text, o_version text, o_correlation_id text, o_execution_state text, o_requested_by text, o_policy_version text, o_evidence_hash text, o_not_after timestamptz,
               o_override_disabled boolean, o_terminal text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_ref text;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'held decision: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT a.hold_ref INTO v_ref FROM public.held_action a WHERE a.tenant_id = v_tenant AND a.investigation_id = p_investigation_id ORDER BY a.created_at DESC, a.hold_ref DESC LIMIT 1;
  IF v_ref IS NULL THEN
    RETURN;
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('held-decision:' || v_tenant || '/' || v_ref, 0));
  RETURN QUERY SELECT v_tenant, a.hold_ref, a.version, a.correlation_id, a.execution_state, a.requested_by, a.policy_version, public.held_evidence_hash(a.hold_reason, a.evidence), a.not_after,
                      a.override_disabled_reason IS NOT NULL, (SELECT d.decision FROM public.held_decision d WHERE d.tenant_id = v_tenant AND d.hold_ref = a.hold_ref AND d.decision <> 'RECHECK')
    FROM public.held_action a WHERE a.tenant_id = v_tenant AND a.hold_ref = v_ref;
END $$;
ALTER FUNCTION public.held_decide_lock_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.held_decide_lock_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.held_decide_lock_t(text) TO record_emitter;

-- The one way in: the row of the HOLD_DECISION_RECORDED event this transaction appended. Who, when, which hold and which decision are the event's, never an argument; only the operator's own words (which the
-- event holds a hash of) and what the operator says they saw (which the event holds too) come as arguments, and the trigger holds both to the event. Returns when.
CREATE FUNCTION public.held_decide_apply_t(p_event_id text, p_reason text, p_observed text) RETURNS timestamptz
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); e record;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'held decision: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT r.object_ref, r.actor, r.at, r.payload INTO e FROM public.record_event r WHERE r.tenant_id = v_tenant AND r.event_id = p_event_id AND r.event_type = 'HOLD_DECISION_RECORDED';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'held decision: there is no such HOLD_DECISION_RECORDED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.held_decision (tenant_id, event_id, hold_ref, hold_version, decision, reason, observed, decided_by, decided_at)
    VALUES (v_tenant, p_event_id, e.object_ref, e.payload ->> 'hold_version', e.payload ->> 'decision', COALESCE(p_reason, ''), p_observed, e.actor, e.at);
  RETURN e.at;
END $$;
ALTER FUNCTION public.held_decide_apply_t(text, text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.held_decide_apply_t(text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.held_decide_apply_t(text, text, text) TO record_emitter;

-- What the console shows of one action's hold, in the calling console login's own tenant: the latest hold of the action, in words an operator reads, and whether a decision stands on it. It takes no tenant and
-- no hold reference (the action's own reference is the argument; another tenant's reads as none), writes nothing and reads no clock: expiry is the caller's to judge from o_not_after.
CREATE FUNCTION public.console_held_t(p_investigation_id text)
RETURNS TABLE (o_hold_ref text, o_version text, o_execution_state text, o_action_text text, o_target_masked text, o_hold_reason text, o_advice text, o_evidence jsonb, o_override_disabled_reason text,
               o_not_after timestamptz, o_terminal text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.console_tenant_required();
BEGIN
  IF p_investigation_id IS NULL OR p_investigation_id !~ '^inv_[0-9A-Za-z]{2,32}$' THEN
    RAISE EXCEPTION 'console held: an action reference is needed' USING ERRCODE = 'invalid_parameter_value';
  END IF;
  RETURN QUERY SELECT a.hold_ref, a.version, a.execution_state, a.action_text, a.target_masked, a.hold_reason, a.advice, a.evidence, a.override_disabled_reason, a.not_after,
                      (SELECT d.decision FROM public.held_decision d WHERE d.tenant_id = v_tenant AND d.hold_ref = a.hold_ref AND d.decision <> 'RECHECK')
    FROM public.held_action a WHERE a.tenant_id = v_tenant AND a.investigation_id = p_investigation_id ORDER BY a.created_at DESC, a.hold_ref DESC LIMIT 1;
END $$;
ALTER FUNCTION public.console_held_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_held_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_held_t(text) TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
