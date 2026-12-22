-- 0049: the effect slot (EXE-14, slice 1; PERD v1.32 REQ-EXE-009; SoT v1.13 INV-31, INV-37, INV-12, AGENT-08; ruling A851 of the Architect, 4 Dec 2026: the key is exactly
-- UNIQUE (tenant_id, slot_key, slot_epoch), and capability_id and logical_key are attributes of the slot, never part of its key; A859, A860). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The number is a claim: if merge order changes, the later pull request renumbers (ruling A34); `Migrate` accepts a gap.
--
-- What it is. One governed write per original (a failed debit, an unmatched charge) is decided before anything is dispatched. A reverse and a refund of the same original meet in the same
-- slot, because the slot key names the original and not the capability. The first holder reserves epoch 1; a retry of the same logical write (same capability and logical key) keeps its slot
-- under a new grant; any other holder is refused. A slot is RESERVED, DISPATCHED, APPLIED, UNKNOWN or RELEASED. APPLIED is final. An unknown outcome keeps the slot held.
--
-- Ruling A888 (the Architect, A908 cycle): absence comes from an Outcome finding, never from Execution. A slot is released only in the spend transaction of a NEW grant, on a new ALLOW decision
-- that is newer than that finding. A reserve of a held slot answers by key: the same key (capability and logical key) on a DISPATCHED or UNKNOWN slot is told VERIFY_BY_KEY (verify by the key,
-- do not send), on an APPLIED slot ALREADY_CORRECTED; any other key REMEDY_SLOT_TAKEN. A slot is releasable from DISPATCHED or UNKNOWN: both are states in which the write may or may not have
-- happened; a slot that was only RESERVED was never sent, and has no finding to rest on (INV-37, AGENT-08).
--
-- Ruling A921 (the Architect, 6 Dec 2026): a release is tied to its slot. The releasing decision's optional `evidence_finding_ref` (decision-record.v3, in the signed document Trust stored) must equal the
-- finding ID stored with the release, and the releasing grant's `slot_key` (decision-grant.v2, A890) must equal the slot's key; the finding is bound to one key and one epoch, and the decision cites it, so a
-- grant, a decision or a finding of another slot or another epoch releases nothing. Only the spend transaction of that grant may release. VERIFY_BY_KEY is an internal typed result of the reservation, not
-- a contract error code. A spend made inside a savepoint is refused (fail closed).
--
-- Ruling A944 (the Architect, 6 Dec 2026, amends A921): (1) a release also compares the releasing grant's `slot_epoch` (decision-grant.v2, read from the stored grant document, like `slot_key`) with the
-- slot's epoch; a grant with no `slot_epoch` releases nothing (fail closed). (2) A reservation needs the grant's `slot_key` to equal the slot key; a grant with no slot key reserves nothing (Codex on
-- noema#1181). (3) `effect_slot_advance` allows only RESERVED to DISPATCHED, and DISPATCHED to APPLIED or UNKNOWN, and only for the holding grant (the slot's last grant); any other arrow, and any other
-- grant, is refused. RELEASED stays the release function's alone.
--
-- How it is written. The table has no direct write path. `effect_slot_reserve`, `effect_slot_advance` and `effect_slot_release` are the writers (SECURITY DEFINER, EXECUTE for `execution_rw`
-- alone; the tenant comes from the calling login with power `execution`, never from an argument, INV-12); `effect_slot_record_finding` is the Outcome login's alone (power `outcome`). The reservation is `INSERT ... ON CONFLICT ON CONSTRAINT DO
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
  released_by_grant_id    text,
  release_finding_id      text,
  absent_as_of            timestamptz,
  CONSTRAINT effect_slot_key UNIQUE (tenant_id, slot_key, slot_epoch),
  -- a release carries its evidence (the decision, the grant spent with it, the Outcome finding, and the finding's instant), and only a release does (Codex P1 on noema#1181)
  CONSTRAINT effect_slot_release_evidence CHECK ((state = 'RELEASED') = (released_by_decision_id IS NOT NULL AND released_by_grant_id IS NOT NULL AND release_finding_id IS NOT NULL AND absent_as_of IS NOT NULL)),
  CONSTRAINT effect_slot_release_not_holder CHECK (released_by_decision_id IS NULL OR released_by_decision_id <> holder_decision_id),
  CONSTRAINT effect_slot_release_not_last_grant CHECK (released_by_grant_id IS NULL OR released_by_grant_id <> last_grant_id)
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
  IF OLD.state = 'RELEASED' AND (NEW.state, NEW.released_by_decision_id, NEW.released_by_grant_id, NEW.release_finding_id, NEW.absent_as_of)
     IS DISTINCT FROM (OLD.state, OLD.released_by_decision_id, OLD.released_by_grant_id, OLD.release_finding_id, OLD.absent_as_of) THEN
    RAISE EXCEPTION 'effect_slot: the evidence of a released slot never changes' USING ERRCODE = 'integrity_constraint_violation';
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

-- The findings that justify a release (A888, INV-37, REQ-CAP-007). Absence is an Outcome finding: the connector's find_effect answer ABSENT_AUTHORITATIVE for a slot, with its `as_of` and read
-- reference, written by the tenant's Outcome login and no other (`effect_slot_record_finding`). Execution has no way to write one and a release has no timestamp argument for a caller to choose; the
-- instant of the absence is the finding's. The rows are insert-only evidence. A finding from the future, or from before the slot's last transition, proves nothing and is refused; so is one for a
-- slot that was never dispatched, or is APPLIED or already RELEASED.
CREATE TABLE effect_slot_finding (
  tenant_id   text        NOT NULL REFERENCES tenant (tenant_id),
  finding_id  text        NOT NULL CHECK (char_length(finding_id) BETWEEN 1 AND 200),
  slot_key    text        NOT NULL,
  slot_epoch  integer     NOT NULL,
  as_of       timestamptz NOT NULL,
  read_ref    text        NOT NULL CHECK (char_length(read_ref) BETWEEN 1 AND 200),
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT effect_slot_finding_key UNIQUE (tenant_id, finding_id)
);
-- No foreign key to effect_slot: a foreign key would turn the refusal of TRUNCATE effect_slot into a different error than the immutability trigger's. effect_slot_record_finding is the only writer
-- and checks that the slot exists, in the caller's tenant, in the same statement.
CREATE TRIGGER effect_slot_finding_no_update BEFORE UPDATE ON effect_slot_finding FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER effect_slot_finding_no_delete BEFORE DELETE ON effect_slot_finding FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER effect_slot_finding_no_truncate BEFORE TRUNCATE ON effect_slot_finding FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
REVOKE ALL ON effect_slot_finding FROM PUBLIC;
GRANT SELECT ON effect_slot_finding TO execution_rw, outcome_rw;
ALTER TABLE effect_slot_finding ENABLE ROW LEVEL SECURITY;
CREATE POLICY effect_slot_finding_read ON effect_slot_finding FOR SELECT TO execution_rw, outcome_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_finding_read_definer ON effect_slot_finding FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY effect_slot_finding_insert_definer ON effect_slot_finding FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE effect_slot_finding FORCE ROW LEVEL SECURITY;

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

-- The tenant of the calling Outcome login, the writer of a finding.
CREATE FUNCTION effect_slot_outcome_login_tenant() RETURNS text LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE t text;
BEGIN
  SELECT l.tenant_id INTO t FROM public.tenant_login l WHERE l.login_role = session_user::text AND l.power = 'outcome';
  IF t IS NULL THEN
    RAISE EXCEPTION 'effect_slot: this login is not mapped to a tenant as an Outcome login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN t;
END $$;
REVOKE ALL ON FUNCTION effect_slot_outcome_login_tenant() FROM PUBLIC;

-- Reserve. Returns the epoch and state of the slot that now exists for the key, `result` (A888) and whether another holder has it (taken, true exactly for REMEDY_SLOT_TAKEN). Holder identity is
-- (capability_id, logical_key). A new slot, or a retry of the same holder while the slot is still RESERVED, answers RESERVED (the retry records the new grant and decision). The same holder on a
-- slot that has left RESERVED answers VERIFY_BY_KEY (DISPATCHED, UNKNOWN: verify by the key, do not send) or ALREADY_CORRECTED (APPLIED); the grant and decision stay. Any other holder answers
-- REMEDY_SLOT_TAKEN. Only a RESERVED answer permits a dispatch (INV-37). The grant and decision are validated first (see the function), as in a release.
CREATE FUNCTION effect_slot_reserve(p_slot_key text, p_capability_id text, p_logical_key text, p_grant_id text, p_decision_id text)
RETURNS TABLE (slot_epoch integer, state text, taken boolean, result text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE
  v_tenant text := public.effect_slot_login_tenant();
  v_latest public.effect_slot%ROWTYPE;
  v_row public.effect_slot%ROWTYPE;
  v_epoch integer;
  v_inserted bigint;
  v_try integer := 0;
  v_grant_slot text;
BEGIN
  -- A slot is reserved only in the spend transaction of a grant (A888, INV-03, INV-37): the decision is a recorded ALLOW decision of this tenant, the grant is that decision's, and the grant_spend row
  -- is this transaction's own (its xmin; a spend inside a savepoint is refused: fail closed). Made-up ids write nothing, so they cannot take a slot from its legitimate holder.
  IF NOT EXISTS (SELECT 1 FROM public.decision_record d WHERE d.tenant_id = v_tenant AND d.decision_id = p_decision_id AND d.outcome = 'ALLOW') THEN
    RAISE EXCEPTION 'effect_slot: a reservation needs a recorded ALLOW decision of this tenant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT g.json ->> 'slot_key' INTO v_grant_slot FROM public.decision_grant g WHERE g.tenant_id = v_tenant AND g.grant_id = p_grant_id AND g.decision_id = p_decision_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: a reservation needs a grant of that decision' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_grant_slot IS DISTINCT FROM p_slot_key THEN
    RAISE EXCEPTION 'effect_slot: a reservation needs a grant whose slot key is this slot''s' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.grant_spend gs WHERE gs.tenant_id = v_tenant AND gs.grant_id = p_grant_id AND gs.xmin = pg_catalog.pg_current_xact_id()::text::xid) THEN
    RAISE EXCEPTION 'effect_slot: a reservation happens only in the transaction that spends the grant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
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
    slot_epoch := v_row.slot_epoch; state := v_row.state; taken := false;
    IF v_inserted = 1 THEN
      result := 'RESERVED';
    ELSIF v_row.capability_id = p_capability_id AND v_row.logical_key = p_logical_key AND v_row.state <> 'RELEASED' THEN
      IF v_row.state = 'RESERVED' THEN
        UPDATE public.effect_slot s SET last_grant_id = p_grant_id, holder_decision_id = p_decision_id, updated_at = now()
        WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = v_epoch;
        result := 'RESERVED';
      ELSIF v_row.state = 'APPLIED' THEN
        result := 'ALREADY_CORRECTED';
      ELSE
        result := 'VERIFY_BY_KEY';
      END IF;
    ELSE
      taken := true; result := 'REMEDY_SLOT_TAKEN';
    END IF;
    RETURN NEXT; RETURN;
  END LOOP;
END $$;

-- Advance along an arrow (A944): RESERVED to DISPATCHED, and DISPATCHED to APPLIED or UNKNOWN, by the holding grant only (the slot's last grant). RELEASED is reached only through effect_slot_release,
-- and a slot in UNKNOWN leaves it only by a release on an Outcome finding (the table's own arrows are wider, for a later verdict path that has no writer yet).
CREATE FUNCTION effect_slot_advance(p_slot_key text, p_slot_epoch integer, p_to text, p_grant_id text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_login_tenant();
  v_row public.effect_slot%ROWTYPE;
BEGIN
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'no_data_found';
  END IF;
  IF p_grant_id IS DISTINCT FROM v_row.last_grant_id THEN
    RAISE EXCEPTION 'effect_slot: only the grant that holds the slot advances it' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NOT ((v_row.state, p_to) IN (('RESERVED', 'DISPATCHED'), ('DISPATCHED', 'APPLIED'), ('DISPATCHED', 'UNKNOWN'))) THEN
    RAISE EXCEPTION 'effect_slot: % to % is not an advance a holder may make', v_row.state, p_to USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  UPDATE public.effect_slot s SET state = p_to, updated_at = now() WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
END $$;

-- Record an Outcome finding: the connector's find_effect answer ABSENT_AUTHORITATIVE for a slot, its `as_of` and the connector's read reference. Called by the tenant's Outcome login only. Refused for a
-- slot that is not DISPATCHED or UNKNOWN, for an answer from the future or from before the slot's last transition (it cannot speak of a dispatch that came after it), and with no read reference.
CREATE FUNCTION effect_slot_record_finding(p_finding_id text, p_slot_key text, p_slot_epoch integer, p_as_of timestamptz, p_read_ref text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.effect_slot_outcome_login_tenant();
  v_row public.effect_slot%ROWTYPE;
BEGIN
  SELECT * INTO v_row FROM public.effect_slot s WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch FOR SHARE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'effect_slot: no such slot' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_row.state NOT IN ('DISPATCHED', 'UNKNOWN') THEN
    RAISE EXCEPTION 'effect_slot: a finding is recorded only for a slot that was dispatched and is neither APPLIED nor RELEASED' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF p_as_of IS NULL OR p_as_of > now() OR p_as_of < v_row.updated_at THEN
    RAISE EXCEPTION 'effect_slot: a finding must be from after the slot''s last transition and not from the future' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.effect_slot_finding (tenant_id, finding_id, slot_key, slot_epoch, as_of, read_ref) VALUES (v_tenant, p_finding_id, p_slot_key, p_slot_epoch, p_as_of, p_read_ref);
END $$;

-- Release (A888): only inside the spend transaction of a NEW grant. The caller has just spent `p_grant_id` in this very transaction (the grant_spend row is this transaction's own, which the
-- function checks by the row's xmin, so a spend inside a savepoint is refused: fail closed), and passes the decision that grant was issued on and the Outcome finding of the absence. A release needs:
-- the slot DISPATCHED or UNKNOWN (never RESERVED, APPLIED or RELEASED, so a repeat release is refused and the first one's evidence stays); a recorded ALLOW decision of this tenant that is not the
-- holder's own and that cites the finding (`evidence_finding_ref`, A921); a grant of that decision, with this slot's `slot_key` and `slot_epoch` (A944), that is not the slot's last grant; a finding of this slot, from after its last transition; and a decision recorded after that finding was. The instant of
-- the absence is the finding's, never an argument. The next reserve then takes epoch + 1.
CREATE FUNCTION effect_slot_release(p_slot_key text, p_slot_epoch integer, p_grant_id text, p_decision_id text, p_finding_id text) RETURNS void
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
  IF NOT FOUND OR (v_find.slot_key, v_find.slot_epoch) IS DISTINCT FROM (p_slot_key, p_slot_epoch) OR v_find.as_of < v_row.updated_at THEN
    RAISE EXCEPTION 'effect_slot: a release needs an Outcome finding of this slot from after its last transition' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF v_decided <= v_find.recorded_at THEN
    RAISE EXCEPTION 'effect_slot: the deciding decision must be newer than the finding' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  UPDATE public.effect_slot s SET state = 'RELEASED', released_by_decision_id = p_decision_id, released_by_grant_id = p_grant_id, release_finding_id = p_finding_id, absent_as_of = v_find.as_of, updated_at = now()
  WHERE s.tenant_id = v_tenant AND s.slot_key = p_slot_key AND s.slot_epoch = p_slot_epoch;
END $$;

REVOKE ALL ON FUNCTION effect_slot_reserve(text, text, text, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_advance(text, integer, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_record_finding(text, text, integer, timestamptz, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION effect_slot_release(text, integer, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION effect_slot_reserve(text, text, text, text, text) TO execution_rw;
GRANT EXECUTE ON FUNCTION effect_slot_advance(text, integer, text, text) TO execution_rw;
GRANT EXECUTE ON FUNCTION effect_slot_record_finding(text, text, integer, timestamptz, text) TO outcome_rw;
GRANT EXECUTE ON FUNCTION effect_slot_release(text, integer, text, text, text) TO execution_rw;
