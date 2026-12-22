-- 0059: UNKNOWN slots are moved by findings only (EXE-14, slice 3; PERD v1.32 REQ-EXE-009; SoT v1.13 INV-31, INV-37, AGENT-08; rulings A985, A945, A921, A944, A983 of the Architect). Forward-only:
-- 0049 is never edited. No CREATE ROLE here. The number is a claim (ruling A34); 0059 is the next free number on the ledger (A902, A917).
--
-- A985: an UNKNOWN slot is never moved by its holder. Only an Outcome finding of the slot, typed by the effect state it reads, moves it: EFFECT_CONFIRMED takes it to APPLIED (`effect_slot_settle`, the
-- Outcome login's alone); EFFECT_ABSENT_CONFIRMED is the finding a release rests on (`effect_slot_release`, A888 and A921: a new grant, a new decision that cites the finding in `evidence_finding_ref`).
-- The holder is already kept out of UNKNOWN by `effect_slot_advance` (A944). This migration makes the table trigger match: an update from UNKNOWN to APPLIED needs the settling finding, so not even
-- a statement of the table's owner leaves UNKNOWN without one (the existing CHECK already makes a RELEASED row carry its finding).
--
-- A945, strict: an absence finding is read strictly after the slot's last transition (equal timestamps are refused), and a release is refused when a contrary finding (EFFECT_CONFIRMED) of the slot
-- was read at or before the absence, that is between the dispatch and the absence, inclusive. The in-flight horizon (`absence_conditions.in_flight_horizon_seconds`, the connector's qualification record)
-- is not a column of the database: Outcome checks it before it records an absence, and this migration does not pretend to.
--
-- Not here (A983): the Record events of these moves. The chain writer moves to record-event.v4 after G1 (owner V).

ALTER TABLE effect_slot_finding ADD COLUMN effect_state text NOT NULL DEFAULT 'EFFECT_ABSENT_CONFIRMED';
ALTER TABLE effect_slot_finding ALTER COLUMN effect_state DROP DEFAULT;
ALTER TABLE effect_slot_finding ADD CONSTRAINT effect_slot_finding_effect_state CHECK (effect_state IN ('EFFECT_CONFIRMED', 'EFFECT_ABSENT_CONFIRMED'));

ALTER TABLE effect_slot ADD COLUMN settle_finding_id text;
ALTER TABLE effect_slot ADD CONSTRAINT effect_slot_settle_evidence CHECK (settle_finding_id IS NULL OR state = 'APPLIED');

CREATE OR REPLACE FUNCTION effect_slot_guard() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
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
  IF OLD.state = 'RELEASED' AND (NEW.state, NEW.released_by_decision_id, NEW.released_by_grant_id, NEW.release_finding_id, NEW.absent_as_of)
     IS DISTINCT FROM (OLD.state, OLD.released_by_decision_id, OLD.released_by_grant_id, OLD.release_finding_id, OLD.absent_as_of) THEN
    RAISE EXCEPTION 'effect_slot: the evidence of a released slot never changes' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.settle_finding_id IS DISTINCT FROM OLD.settle_finding_id AND NOT (OLD.state = 'UNKNOWN' AND NEW.state = 'APPLIED' AND NEW.settle_finding_id IS NOT NULL) THEN
    RAISE EXCEPTION 'effect_slot: only the move of an UNKNOWN slot to APPLIED carries a settling finding, and it never changes' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF OLD.state = 'UNKNOWN' AND NEW.state = 'APPLIED' AND NEW.settle_finding_id IS NULL THEN
    RAISE EXCEPTION 'effect_slot: an UNKNOWN slot is applied only by the finding that says so (A985)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.state = OLD.state THEN
    IF OLD.state <> 'RESERVED' AND (NEW.last_grant_id, NEW.holder_decision_id) IS DISTINCT FROM (OLD.last_grant_id, OLD.holder_decision_id) THEN
      RAISE EXCEPTION 'effect_slot: a slot that has left RESERVED keeps its grant and its decision' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF NOT ((OLD.state, NEW.state) IN (('RESERVED', 'DISPATCHED'), ('DISPATCHED', 'APPLIED'), ('DISPATCHED', 'UNKNOWN'), ('DISPATCHED', 'RELEASED'), ('UNKNOWN', 'APPLIED'), ('UNKNOWN', 'RELEASED'))) THEN
    RAISE EXCEPTION 'effect_slot: % to % is not an arrow of the slot', OLD.state, NEW.state USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF (NEW.last_grant_id, NEW.holder_decision_id) IS DISTINCT FROM (OLD.last_grant_id, OLD.holder_decision_id) THEN
    RAISE EXCEPTION 'effect_slot: a change of state does not change the grant or the decision' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION effect_slot_release(p_slot_key text, p_slot_epoch integer, p_grant_id text, p_decision_id text, p_finding_id text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_login_tenant();
  v_row public.effect_slot%ROWTYPE;
  v_outcome text;
  v_decided timestamptz;
  v_find public.effect_slot_finding%ROWTYPE;
  v_grant_decision text;
  v_grant_slot text;
  v_grant_epoch text;
  v_decision_finding text;
BEGIN
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_row.state NOT IN ('DISPATCHED', 'UNKNOWN') THEN
    RAISE EXCEPTION 'effect_slot: only a dispatched slot whose outcome is not known is released (a released slot keeps the evidence of its first release)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT d.outcome, d.created_at, d.json ->> 'evidence_finding_ref' INTO v_outcome, v_decided, v_decision_finding FROM public.decision_record d WHERE d.tenant_id = v_tenant AND d.decision_id = p_decision_id;
  IF v_outcome IS DISTINCT FROM 'ALLOW' THEN
    RAISE EXCEPTION 'effect_slot: a release needs a recorded ALLOW decision of this tenant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF p_decision_id = v_row.holder_decision_id THEN
    RAISE EXCEPTION 'effect_slot: a release needs a new Trust decision, not the holder''s own' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT g.decision_id, g.json ->> 'slot_key', g.json ->> 'slot_epoch' INTO v_grant_decision, v_grant_slot, v_grant_epoch FROM public.decision_grant g WHERE g.tenant_id = v_tenant AND g.grant_id = p_grant_id;
  IF v_grant_decision IS DISTINCT FROM p_decision_id OR p_grant_id = v_row.last_grant_id THEN
    RAISE EXCEPTION 'effect_slot: a release needs a new grant of the new decision' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_grant_slot IS DISTINCT FROM p_slot_key THEN
    RAISE EXCEPTION 'effect_slot: a release needs a grant whose slot key is this slot''s' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_grant_epoch IS DISTINCT FROM p_slot_epoch::text THEN
    RAISE EXCEPTION 'effect_slot: a release needs a grant whose slot epoch is this slot''s' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_decision_finding IS DISTINCT FROM p_finding_id THEN
    RAISE EXCEPTION 'effect_slot: a release needs a decision that cites the finding stored with the release' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.grant_spend gs WHERE gs.tenant_id = v_tenant AND gs.grant_id = p_grant_id AND gs.xmin = pg_catalog.pg_current_xact_id()::text::xid) THEN
    RAISE EXCEPTION 'effect_slot: a release happens only in the transaction that spends the new grant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT * INTO v_find FROM public.effect_slot_finding f WHERE f.tenant_id = v_tenant AND f.finding_id = p_finding_id;
  IF NOT FOUND OR (v_find.slot_key, v_find.slot_epoch) IS DISTINCT FROM (p_slot_key, p_slot_epoch) OR v_find.as_of <= v_row.updated_at THEN
    RAISE EXCEPTION 'effect_slot: a release needs an Outcome finding of this slot from strictly after its last transition' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_find.effect_state IS DISTINCT FROM 'EFFECT_ABSENT_CONFIRMED' THEN
    RAISE EXCEPTION 'effect_slot: a release rests on an EFFECT_ABSENT_CONFIRMED finding (A985)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF EXISTS (SELECT 1 FROM public.effect_slot_finding c WHERE c.tenant_id = v_tenant AND c.slot_key = p_slot_key AND c.slot_epoch = p_slot_epoch AND c.effect_state = 'EFFECT_CONFIRMED' AND c.as_of <= v_find.as_of) THEN
    RAISE EXCEPTION 'effect_slot: a contrary finding was read between the dispatch and the absence (A945)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_decided <= v_find.recorded_at THEN
    RAISE EXCEPTION 'effect_slot: the deciding decision must be newer than the finding' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  UPDATE public.effect_slot s SET state = 'RELEASED', released_by_decision_id = p_decision_id, released_by_grant_id = p_grant_id, release_finding_id = p_finding_id, absent_as_of = v_find.as_of, updated_at = now()
  WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
END $$;


-- The finding of an effect state for a slot (EFFECT_CONFIRMED or EFFECT_ABSENT_CONFIRMED), written by the tenant's Outcome login only. The rules of `effect_slot_record_finding` (0049) hold: the slot is
-- DISPATCHED or UNKNOWN, the finding is not from the future, and an absence is read strictly after the slot's last transition (A945); a confirmation is read at or after it.
CREATE FUNCTION effect_slot_record_effect_finding(p_finding_id text, p_slot_key text, p_slot_epoch integer, p_effect_state text, p_as_of timestamptz, p_read_ref text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_row public.effect_slot%ROWTYPE;
BEGIN
  IF p_effect_state IS NULL OR p_effect_state NOT IN ('EFFECT_CONFIRMED', 'EFFECT_ABSENT_CONFIRMED') THEN
    RAISE EXCEPTION 'effect_slot: a slot reads only EFFECT_CONFIRMED and EFFECT_ABSENT_CONFIRMED findings' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR SHARE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_row.state NOT IN ('DISPATCHED', 'UNKNOWN') THEN
    RAISE EXCEPTION 'effect_slot: a finding is recorded only for a slot that was dispatched and is neither APPLIED nor RELEASED' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF p_as_of IS NULL OR p_as_of > now() OR p_as_of < v_row.updated_at OR (p_effect_state = 'EFFECT_ABSENT_CONFIRMED' AND p_as_of = v_row.updated_at) THEN
    RAISE EXCEPTION 'effect_slot: a finding must be from after the slot''s last transition (an absence strictly after it) and not from the future' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.effect_slot_finding (tenant_id, finding_id, slot_key, slot_epoch, as_of, read_ref, effect_state) VALUES (v_tenant, p_finding_id, p_slot_key, p_slot_epoch, p_as_of, p_read_ref, p_effect_state);
END $$;

-- The absence finding of 0049 is an EFFECT_ABSENT_CONFIRMED finding: same arguments, same caller, now through the typed function.
CREATE OR REPLACE FUNCTION effect_slot_record_finding(p_finding_id text, p_slot_key text, p_slot_epoch integer, p_as_of timestamptz, p_read_ref text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  PERFORM public.effect_slot_record_effect_finding(p_finding_id, p_slot_key, p_slot_epoch, 'EFFECT_ABSENT_CONFIRMED', p_as_of, p_read_ref);
END $$;

-- Settle (A985): an Outcome finding that reads EFFECT_CONFIRMED takes an UNKNOWN slot to APPLIED. Called by the tenant's Outcome login only, never by the holder. The finding must be of this slot and
-- epoch, from after the slot's last transition, and the slot must be UNKNOWN (a slot that has moved is never settled again, and the first finding stays).
CREATE FUNCTION effect_slot_settle(p_slot_key text, p_slot_epoch integer, p_finding_id text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_row public.effect_slot%ROWTYPE;
  v_find public.effect_slot_finding%ROWTYPE;
BEGIN
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_row.state <> 'UNKNOWN' THEN
    RAISE EXCEPTION 'effect_slot: only a slot whose outcome is unknown is settled by a finding' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT * INTO v_find FROM public.effect_slot_finding f WHERE f.tenant_id = v_tenant AND f.finding_id = p_finding_id;
  IF NOT FOUND OR (v_find.slot_key, v_find.slot_epoch) IS DISTINCT FROM (p_slot_key, p_slot_epoch) OR v_find.as_of < v_row.updated_at THEN
    RAISE EXCEPTION 'effect_slot: a settle needs an Outcome finding of this slot from after its last transition' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_find.effect_state IS DISTINCT FROM 'EFFECT_CONFIRMED' THEN
    RAISE EXCEPTION 'effect_slot: a settle rests on an EFFECT_CONFIRMED finding (A985)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  UPDATE public.effect_slot s SET state = 'APPLIED', settle_finding_id = p_finding_id, updated_at = now() WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
END $$;

REVOKE ALL ON FUNCTION effect_slot_record_effect_finding(text, text, integer, text, timestamptz, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_settle(text, integer, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION effect_slot_record_effect_finding(text, text, integer, text, timestamptz, text) TO outcome_rw;
GRANT EXECUTE ON FUNCTION effect_slot_settle(text, integer, text) TO outcome_rw;
