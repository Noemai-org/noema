-- 0049: the effect slot (EXE-14, slice 1; PERD v1.32 REQ-EXE-009; SoT v1.13 INV-31, INV-37, INV-12, AGENT-08; ruling A851 of the Architect, 4 Dec 2026: the key is exactly
-- UNIQUE (tenant_id, slot_key, slot_epoch), and capability_id and logical_key are attributes of the slot, never part of its key; A859, A860). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The number is a claim: if merge order changes, the later pull request renumbers (ruling A34); `Migrate` accepts a gap.
--
-- What it is. One governed write per original (a failed debit, an unmatched charge) is decided before anything is dispatched. A reverse and a refund of the same original meet in the same
-- slot, because the slot key names the original and not the capability. The first holder reserves epoch 1; a retry of the same logical write (same capability and logical key) keeps its slot
-- under a new grant; any other holder is refused (the caller maps `taken` to REMEDY_SLOT_TAKEN). A slot is RESERVED, DISPATCHED, APPLIED, UNKNOWN or RELEASED. APPLIED is final. An unknown
-- outcome keeps the slot held. A slot is released, and the next epoch can be reserved, only on authoritative absence (the instant is recorded) and a new Trust decision: a recorded ALLOW
-- decision of the same tenant that is not the decision the holder acted on (INV-37, AGENT-08).
--
-- How it is written. The table has no direct write path. `effect_slot_reserve`, `effect_slot_advance`, `effect_slot_record_absence` and `effect_slot_release` are the writers: SECURITY DEFINER, EXECUTE for `execution_rw`
-- alone, and each takes the tenant from the calling login (`tenant_login`, power `execution`), never from an argument (INV-12). The reservation is `INSERT ... ON CONFLICT ON CONSTRAINT DO
-- NOTHING` and then a read of the holder, so two concurrent holders cannot both win; the function is meant to run inside the spend transaction (E8), where the reservation and the Record
-- append commit together (slice 2). Under REPEATABLE READ or SERIALIZABLE, a conflict whose winner the snapshot cannot see is a serialization failure (40001), and the caller retries.
-- A row is never deleted or truncated, and its key and attributes never change; only the state, the last grant and the holder's decision move, by the arrows below.
--
-- Not here (slice 2): the spend transaction calling the reservation, the Record events EFFECT_SLOT_RESERVED and EFFECT_SLOT_RELEASED (record-event.v4, CON-10), the crash-point matrix P3.
-- No foreign key from last_grant_id or the decision columns: the spend transaction has just checked the grant, and a foreign key would make the insert-only history depend on the
-- tables' other retention rules (the reason 0028 gives for confirmation_spend).

CREATE TABLE effect_slot (
  tenant_id               text        NOT NULL REFERENCES tenant (tenant_id),
  slot_key                text        NOT NULL CHECK (slot_key ~ '^[A-Za-z0-9_.:|-]{1,200}$'),
  slot_epoch              integer     NOT NULL CHECK (slot_epoch >= 1),
  capability_id           text        NOT NULL CHECK (char_length(capability_id) BETWEEN 1 AND 200),
  logical_key             text        NOT NULL CHECK (char_length(logical_key) BETWEEN 1 AND 200),
  state                   text        NOT NULL CHECK (state IN ('RESERVED', 'DISPATCHED', 'APPLIED', 'UNKNOWN', 'RELEASED')),
  last_grant_id           text        NOT NULL CHECK (char_length(last_grant_id) BETWEEN 1 AND 200),
  holder_decision_id      text        NOT NULL CHECK (char_length(holder_decision_id) BETWEEN 1 AND 200),
  reserved_at             timestamptz NOT NULL DEFAULT now(),
  updated_at              timestamptz NOT NULL DEFAULT now(),
  released_by_decision_id text,
  absent_as_of            timestamptz,
  CONSTRAINT effect_slot_key UNIQUE (tenant_id, slot_key, slot_epoch),
  -- a release carries its evidence, and only a release does
  CONSTRAINT effect_slot_release_evidence CHECK ((state = 'RELEASED') = (released_by_decision_id IS NOT NULL AND absent_as_of IS NOT NULL)),
  CONSTRAINT effect_slot_release_not_holder CHECK (released_by_decision_id IS NULL OR released_by_decision_id <> holder_decision_id)
);
CREATE INDEX effect_slot_tenant_state_idx ON effect_slot (tenant_id, state) WHERE state IN ('RESERVED', 'DISPATCHED', 'UNKNOWN');

-- Insert: always epoch 1 or the epoch after a released one, always RESERVED. Update: the arrows only, and only the state, the last grant, the holder's decision and the release evidence move.
CREATE FUNCTION effect_slot_guard() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.state <> 'RESERVED' THEN
      RAISE EXCEPTION 'effect_slot: a slot is created RESERVED' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF NEW.slot_epoch > 1 AND NOT EXISTS (SELECT 1 FROM public.effect_slot p WHERE p.tenant_id = NEW.tenant_id AND p.slot_key = NEW.slot_key AND p.slot_epoch = NEW.slot_epoch - 1 AND p.state = 'RELEASED') THEN
      RAISE EXCEPTION 'effect_slot: epoch % follows only a released epoch', NEW.slot_epoch USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF (NEW.tenant_id, NEW.slot_key, NEW.slot_epoch, NEW.capability_id, NEW.logical_key, NEW.reserved_at)
     IS DISTINCT FROM (OLD.tenant_id, OLD.slot_key, OLD.slot_epoch, OLD.capability_id, OLD.logical_key, OLD.reserved_at) THEN
    RAISE EXCEPTION 'effect_slot: the key and the attributes of a slot never change' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF OLD.state = 'RELEASED' AND (NEW.state, NEW.released_by_decision_id, NEW.absent_as_of) IS DISTINCT FROM (OLD.state, OLD.released_by_decision_id, OLD.absent_as_of) THEN
    RAISE EXCEPTION 'effect_slot: the evidence of a released slot never changes' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.state = OLD.state THEN
    IF OLD.state <> 'RESERVED' AND (NEW.last_grant_id, NEW.holder_decision_id) IS DISTINCT FROM (OLD.last_grant_id, OLD.holder_decision_id) THEN
      RAISE EXCEPTION 'effect_slot: a slot that has left RESERVED keeps its grant and its decision' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF NOT ((OLD.state, NEW.state) IN (('RESERVED', 'DISPATCHED'), ('RESERVED', 'RELEASED'), ('DISPATCHED', 'APPLIED'), ('DISPATCHED', 'UNKNOWN'), ('UNKNOWN', 'APPLIED'), ('UNKNOWN', 'RELEASED'))) THEN
    RAISE EXCEPTION 'effect_slot: % to % is not an arrow of the slot', OLD.state, NEW.state USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF (NEW.last_grant_id, NEW.holder_decision_id) IS DISTINCT FROM (OLD.last_grant_id, OLD.holder_decision_id) THEN
    RAISE EXCEPTION 'effect_slot: a change of state does not change the grant or the decision' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION effect_slot_guard() FROM PUBLIC;
CREATE TRIGGER effect_slot_guard_insert BEFORE INSERT ON effect_slot FOR EACH ROW EXECUTE FUNCTION effect_slot_guard();
CREATE TRIGGER effect_slot_guard_update BEFORE UPDATE ON effect_slot FOR EACH ROW EXECUTE FUNCTION effect_slot_guard();
CREATE TRIGGER effect_slot_no_delete BEFORE DELETE ON effect_slot FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER effect_slot_no_truncate BEFORE TRUNCATE ON effect_slot FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON effect_slot FROM PUBLIC;
GRANT SELECT ON effect_slot TO execution_rw;   -- Execution reads its own tenant's slots; the functions below are the only writers

-- Row security on the same mapping as decision_record (decision_login_tenant(), 0012): a login sees only its own tenant's slots. The owner is subject to the policies too (FORCE), so the
-- SECURITY DEFINER writers below act only inside a call made by a mapped login; a superuser bypasses them, and no runtime login is one.
ALTER TABLE effect_slot ENABLE ROW LEVEL SECURITY;
CREATE POLICY effect_slot_read ON effect_slot FOR SELECT TO execution_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_read_definer ON effect_slot FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_insert_definer ON effect_slot FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_update_definer ON effect_slot FOR UPDATE TO CURRENT_USER USING (tenant_id = decision_login_tenant()) WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE effect_slot FORCE ROW LEVEL SECURITY;

-- The find_effect answers that justify a release (INV-37, REQ-CAP-007). A slot is released only on an ABSENT_AUTHORITATIVE answer of the connector, and the instant of the absence is that answer's own
-- `as_of`, recorded here first and read by the release; the release function has no timestamp argument for a caller to choose. The database cannot call a connector: the value is the one the
-- Execution caller passes through unchanged from the find_effect response (slice 2 wires it), and the rows are insert-only evidence with the connector's read reference. An answer from the future,
-- or from before the slot's last transition, proves nothing and is refused; so is one for a slot that is APPLIED or already RELEASED.
CREATE TABLE effect_slot_absence (
  tenant_id   text        NOT NULL REFERENCES tenant (tenant_id),
  slot_key    text        NOT NULL,
  slot_epoch  integer     NOT NULL,
  as_of       timestamptz NOT NULL,
  read_ref    text        NOT NULL CHECK (char_length(read_ref) BETWEEN 1 AND 200),
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT effect_slot_absence_key UNIQUE (tenant_id, slot_key, slot_epoch, read_ref)
);
-- No foreign key to effect_slot: a foreign key would turn the refusal of TRUNCATE effect_slot into a different error than the immutability trigger's. effect_slot_record_absence is the only writer
-- and checks that the slot exists, in the caller's tenant, in the same statement.
CREATE TRIGGER effect_slot_absence_no_update BEFORE UPDATE ON effect_slot_absence FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER effect_slot_absence_no_delete BEFORE DELETE ON effect_slot_absence FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER effect_slot_absence_no_truncate BEFORE TRUNCATE ON effect_slot_absence FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
REVOKE ALL ON effect_slot_absence FROM PUBLIC;
GRANT SELECT ON effect_slot_absence TO execution_rw;
ALTER TABLE effect_slot_absence ENABLE ROW LEVEL SECURITY;
CREATE POLICY effect_slot_absence_read ON effect_slot_absence FOR SELECT TO execution_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_absence_read_definer ON effect_slot_absence FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_absence_insert_definer ON effect_slot_absence FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE effect_slot_absence FORCE ROW LEVEL SECURITY;

-- The tenant of the calling Execution login. A login that is not an Execution login of some tenant is refused (the message says it is not mapped to a tenant, the refusal TestASessionWithNoTenantMapping... accepts).
CREATE FUNCTION effect_slot_login_tenant() RETURNS text LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE t text;
BEGIN
  SELECT l.tenant_id INTO t FROM public.tenant_login l WHERE l.login_role = session_user::text AND l.power = 'execution';
  IF t IS NULL THEN
    RAISE EXCEPTION 'effect_slot: this login is not mapped to a tenant as an Execution login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN t;
END $$;
REVOKE ALL ON FUNCTION effect_slot_login_tenant() FROM PUBLIC;

-- Reserve. Returns the epoch and state of the slot that now exists for the key, and whether another holder has it (taken). Holder identity is (capability_id, logical_key). A retry of the same
-- holder under a new grant keeps the slot and records the new grant and decision while the slot is still RESERVED; once it has left RESERVED the grant and decision stay, and the caller reads the
-- state (only a RESERVED slot permits a dispatch; DISPATCHED, UNKNOWN and APPLIED do not, INV-37).
CREATE FUNCTION effect_slot_reserve(p_slot_key text, p_capability_id text, p_logical_key text, p_grant_id text, p_decision_id text)
RETURNS TABLE (slot_epoch integer, state text, taken boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE
  v_tenant text := public.effect_slot_login_tenant();
  v_latest public.effect_slot%ROWTYPE;
  v_row public.effect_slot%ROWTYPE;
  v_epoch integer;
  v_inserted bigint;
  v_try integer := 0;
BEGIN
  LOOP
    v_try := v_try + 1;
    SELECT * INTO v_latest FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key ORDER BY s.slot_epoch DESC LIMIT 1;
    IF NOT FOUND THEN
      v_epoch := 1;
    ELSIF v_latest.state = 'RELEASED' THEN
      v_epoch := v_latest.slot_epoch + 1;
    ELSE
      v_epoch := v_latest.slot_epoch;
    END IF;
    INSERT INTO public.effect_slot (tenant_id, slot_key, slot_epoch, capability_id, logical_key, state, last_grant_id, holder_decision_id)
    VALUES (v_tenant, p_slot_key, v_epoch, p_capability_id, p_logical_key, 'RESERVED', p_grant_id, p_decision_id)
    ON CONFLICT ON CONSTRAINT effect_slot_key DO NOTHING;
    GET DIAGNOSTICS v_inserted = ROW_COUNT;
    SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = v_epoch;
    IF NOT FOUND THEN
      RAISE EXCEPTION 'effect_slot: the holder of the slot is not visible to this snapshot' USING ERRCODE = 'serialization_failure';
    END IF;
    IF v_row.state = 'RELEASED' AND v_inserted = 0 AND v_try < 4 THEN
      CONTINUE;   -- released between the read and the insert: reserve the next epoch
    END IF;
    IF v_inserted = 1 THEN
      slot_epoch := v_row.slot_epoch; state := v_row.state; taken := false;
      RETURN NEXT; RETURN;
    END IF;
    IF v_row.capability_id = p_capability_id AND v_row.logical_key = p_logical_key AND v_row.state <> 'RELEASED' THEN
      IF v_row.state = 'RESERVED' THEN
        UPDATE public.effect_slot s SET last_grant_id = p_grant_id, holder_decision_id = p_decision_id, updated_at = now()
        WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = v_epoch;
      END IF;
      slot_epoch := v_row.slot_epoch; state := v_row.state; taken := false;
      RETURN NEXT; RETURN;
    END IF;
    slot_epoch := v_row.slot_epoch; state := v_row.state; taken := true;
    RETURN NEXT; RETURN;
  END LOOP;
END $$;

-- Advance along an arrow. RELEASED is reached only through effect_slot_release (the trigger and the release-evidence CHECK refuse it here).
CREATE FUNCTION effect_slot_advance(p_slot_key text, p_slot_epoch integer, p_to text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.effect_slot_login_tenant();
BEGIN
  UPDATE public.effect_slot s SET state = p_to, updated_at = now() WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'no_data_found';
  END IF;
END $$;

-- Record the connector's find_effect answer ABSENT_AUTHORITATIVE for a slot: its `as_of` and the connector's read reference. Refused for an answer from the future or from before the slot's last
-- transition (it cannot speak of a dispatch that came after it), for a slot that is APPLIED or already RELEASED, and with no read reference.
CREATE FUNCTION effect_slot_record_absence(p_slot_key text, p_slot_epoch integer, p_as_of timestamptz, p_read_ref text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_login_tenant();
  v_row public.effect_slot%ROWTYPE;
BEGIN
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'no_data_found';
  END IF;
  IF v_row.state NOT IN ('RESERVED', 'DISPATCHED', 'UNKNOWN') THEN
    RAISE EXCEPTION 'effect_slot: an absence is recorded only for a slot that is neither APPLIED nor RELEASED' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF p_as_of IS NULL OR p_as_of > now() OR p_as_of < v_row.updated_at THEN
    RAISE EXCEPTION 'effect_slot: an absence answer must be from after the slot''s last transition and not from the future' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.effect_slot_absence (tenant_id, slot_key, slot_epoch, as_of, read_ref) VALUES (v_tenant, p_slot_key, p_slot_epoch, p_as_of, p_read_ref);
END $$;

-- Release on authoritative absence and a new Trust decision: a recorded ALLOW decision of the same tenant that is not the decision the holder acted on. The instant of the absence is the
-- recorded find_effect answer's, never an argument. A slot that is already released is never released again: the evidence of the first release stays. The next reserve then takes epoch + 1.
CREATE FUNCTION effect_slot_release(p_slot_key text, p_slot_epoch integer, p_decision_id text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_login_tenant();
  v_row public.effect_slot%ROWTYPE;
  v_outcome text;
  v_as_of timestamptz;
BEGIN
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'no_data_found';
  END IF;
  IF v_row.state = 'RELEASED' THEN
    RAISE EXCEPTION 'effect_slot: the slot is already released and its evidence stays' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT d.outcome INTO v_outcome FROM public.decision_record d WHERE d.tenant_id = v_tenant AND d.decision_id = p_decision_id;
  IF v_outcome IS DISTINCT FROM 'ALLOW' THEN
    RAISE EXCEPTION 'effect_slot: a release needs a recorded ALLOW decision of this tenant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF p_decision_id = v_row.holder_decision_id THEN
    RAISE EXCEPTION 'effect_slot: a release needs a new Trust decision, not the holder''s own' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT max(a.as_of) INTO v_as_of FROM public.effect_slot_absence a
  WHERE a.tenant_id = v_tenant AND a.slot_key = p_slot_key AND a.slot_epoch = p_slot_epoch AND a.as_of >= v_row.updated_at;
  IF v_as_of IS NULL THEN
    RAISE EXCEPTION 'effect_slot: a release needs a recorded ABSENT_AUTHORITATIVE find_effect answer from after the last transition' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  UPDATE public.effect_slot s SET state = 'RELEASED', released_by_decision_id = p_decision_id, absent_as_of = v_as_of, updated_at = now()
  WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
END $$;

REVOKE ALL ON FUNCTION effect_slot_reserve(text, text, text, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_advance(text, integer, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_record_absence(text, integer, timestamptz, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_release(text, integer, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION effect_slot_reserve(text, text, text, text, text) TO execution_rw;
GRANT EXECUTE ON FUNCTION effect_slot_advance(text, integer, text) TO execution_rw;
GRANT EXECUTE ON FUNCTION effect_slot_record_absence(text, integer, timestamptz, text) TO execution_rw;
GRANT EXECUTE ON FUNCTION effect_slot_release(text, integer, text) TO execution_rw;
