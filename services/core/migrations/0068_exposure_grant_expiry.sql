-- 0068: the reservation moves to grant issue, so a grant that expires unspent gives its room back; a real effect above its reservation is recorded as excess even past the cap (TRU-17 round 3;
-- rulings A1130, A1134 and A1131 of DEC-2026-12-10-rulings-a1123-a1147 (interim until its pull request merges); PERD REQ-TRU-014, REQ-SEC-004, REQ-AUD-001, REQ-EXE-001; SoT INV-32, INV-03,
-- INV-17, INV-12, INV-21; AGENT-15, AGENT-16). Forward-only: 0052, 0061 and 0063 are not edited; the functions below are replaced with CREATE OR REPLACE, which keeps owner and grants. Tier 1 (a
-- migration; an independent role reads it, A685). The number is a claim: the next free number at merge applies, the Steward renumbers (A34), and `Migrate` accepts a gap.
--
-- 1. A third and a fourth release reason, GRANT_EXPIRED (record-event.v4 minor 4.4 carries it) and GRANT_VOIDED (minor 4.5, A1182: the room of a grant that Execution voided is released with its own reason, never GRANT_EXPIRED). The CHECK of exposure_release admits both. `exposure_release()` still refuses them (23514): the only writer of a
--    release row with this reason is exposure_release_expired_grant() below, in the same call that moves the grant to EXPIRED. No other role can write the row (no privilege; the insert policy is the
--    definer's).
-- 2. exposure_release_expired_grant(grant, now) (A1158: any grant that ended unspent, whoever set EXPIRED or VOID; A1169: never spent is read from grant_spend under the grant row lock; EXPIRED and VOID are final, so a released grant never returns to ISSUED), SECURITY DEFINER, executable by trust_rw only, READ COMMITTED only (25000), the tenant of the login (42501). In ONE call it (a) takes
--    SELECT ... FOR UPDATE on the grant row, (b) refuses unless the grant is ISSUED, was never spent (no grant_spend row) and its expiry is at or before `now` (23X09; 23X08 when the tenant has no such
--    grant), (c) moves it to EXPIRED, and (d) releases the decision's reservation with the reason GRANT_EXPIRED (GRANT_VOIDED when the grant is VOID, A1182). The grant's UPDATE needs a row policy for the definer (FORCE row security, 0012): one
--    policy, tenant-scoped, TO CURRENT_USER, whose WITH CHECK admits only the status EXPIRED; no policy for a power role is widened and no table privilege is granted. A replay on an EXPIRED grant
--    moves nothing and answers the meter.
--    Single reservation per decision: the reservation is made once, at the first reserving step of the decision (exposure_reserve counts a decision once), so the room is released only when NO grant
--    of the decision is SPENT or still ISSUED (a sibling with a grant_spend row blocks whatever its status); the last sibling to expire releases it. A spent grant keeps the room until the late-arrival
--    watch closes (WATCH_CLOSED, A1129). A reservation held late (exposure_late_success) is never released here.
--    Race with Execution's spend: Execution spends under SERIALIZABLE, reads the status without a lock, inserts grant_spend and moves the status to SPENT. The foreign key of grant_spend takes a
--    key-share lock on the grant row, which conflicts with our FOR UPDATE; a spend that began first and an expiry that began first have exactly one winner (the other gets 40001 or an EXPIRED grant,
--    which Execution reads as a replay and never dispatches). Lock order: the Record chain head (taken by the caller), the grant row, then the meter's advisory lock, last (0061).
-- 3. The excess (A1134). INCIDENT_OPENED carries the FULL realised magnitude; EXPOSURE_RECORDED.magnitude is the EXCESS, max(0, realised - reserved) when the reservation is held and not released, or the
--    whole realised amount when it is released or there is none. `exposure_excess` holds the excess rows, insert-only, keyed by the incident (one row per incident, so a replay counts once, INV-21).
--    Meter arithmetic: used = unreleased reservations + every excess row (exposure_used_total). The meter may stand over its cap; a NEW reservation is then refused with the existing 23X01, and
--    nothing refuses a real effect. exposure_reserve, exposure_read, exposure_release and exposure_record_late are replaced to count the excess; their signatures, SQLSTATEs, checks and lock order are
--    unchanged. exposure_record_realised(decision, incident, unit, realised) writes the excess and marks the reservation held late (a nullable incident_id on exposure_late_success is the replay marker
--    when the excess is 0); it needs the envelope (23X02) and has no cap check. The incident id is a Record id, never read from Outcome's tables. exposure_record_late stays and is not called by Trust.
--
-- Rollout. Two small tables get a constraint or a column (ACCESS EXCLUSIVE for their length: one row per reserved decision); no role is created (TestNoMigrationAfter0001CreatesARole). Tests:
-- platform/db/exposure_grant_expiry_test.go and trust/exposure/{expiry,realised,incident_guard}_test.go.

-- 1. the third and the fourth reason
ALTER TABLE public.exposure_release DROP CONSTRAINT exposure_release_reason_check;
ALTER TABLE public.exposure_release ADD CONSTRAINT exposure_release_reason_check CHECK (reason IN ('WATCH_CLOSED', 'REMEDY_UNDONE', 'GRANT_EXPIRED', 'GRANT_VOIDED'));

-- 3. the late-held marker of an incident whose excess is 0
ALTER TABLE public.exposure_late_success ADD COLUMN incident_id text CHECK (incident_id IS NULL OR incident_id ~ '^[A-Za-z0-9_.:@-]{1,128}$');
CREATE UNIQUE INDEX exposure_late_success_incident_idx ON public.exposure_late_success (tenant_id, incident_id) WHERE incident_id IS NOT NULL;

-- 3. the excess table: Trust's own, insert-only, tenant-scoped, no cascade
CREATE TABLE public.exposure_excess (
  tenant_id   text NOT NULL,
  incident_id text NOT NULL CHECK (incident_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  decision_id text NOT NULL CHECK (decision_id ~ '^[A-Za-z0-9_.:@-]{1,128}$'),
  unit        text NOT NULL CHECK (unit ~ '^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$'),
  magnitude   bigint NOT NULL CHECK (magnitude >= 1 AND magnitude <= 9007199254740991),
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exposure_excess_pkey PRIMARY KEY (tenant_id, incident_id),
  CONSTRAINT exposure_excess_envelope_fkey FOREIGN KEY (tenant_id, unit) REFERENCES public.exposure_envelope (tenant_id, unit)
);
CREATE INDEX exposure_excess_meter_idx ON public.exposure_excess (tenant_id, unit);
CREATE INDEX exposure_excess_decision_idx ON public.exposure_excess (tenant_id, decision_id);
CREATE TRIGGER exposure_excess_immutable BEFORE UPDATE OR DELETE ON public.exposure_excess FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER exposure_excess_no_truncate BEFORE TRUNCATE ON public.exposure_excess FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
REVOKE ALL ON public.exposure_excess FROM PUBLIC;
GRANT SELECT ON public.exposure_excess TO trust_rw;
ALTER TABLE public.exposure_excess ENABLE ROW LEVEL SECURITY;
CREATE POLICY exposure_excess_read ON public.exposure_excess FOR SELECT TO trust_rw USING (tenant_id = public.decision_login_tenant());
CREATE POLICY exposure_excess_read_definer ON public.exposure_excess FOR SELECT TO CURRENT_USER USING (tenant_id = public.decision_login_tenant());
CREATE POLICY exposure_excess_write ON public.exposure_excess FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = public.decision_login_tenant());
ALTER TABLE public.exposure_excess FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE public.exposure_excess IS 'The realised magnitude above the reserved one (0068, A1134): one row per incident, insert-only. The meter counts it in used; a real effect is never refused.';

-- 2. the definer's own UPDATE of a grant's status: tenant-scoped, and only ever to EXPIRED (the one status this file's function writes)
CREATE POLICY decision_grant_expire ON public.decision_grant FOR UPDATE TO CURRENT_USER
  USING (tenant_id = public.decision_login_tenant()) WITH CHECK (tenant_id = public.decision_login_tenant() AND status = 'EXPIRED');

-- 3. used = the unreleased reservations plus every excess row of the tenant and unit
CREATE FUNCTION public.exposure_used_total(p_tenant text, p_unit text) RETURNS bigint
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
  SELECT (coalesce((SELECT sum(x.magnitude) FROM public.exposure_entry x WHERE x.tenant_id = p_tenant AND x.unit = p_unit
                      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id)), 0)
        + coalesce((SELECT sum(e.magnitude) FROM public.exposure_excess e WHERE e.tenant_id = p_tenant AND e.unit = p_unit), 0))::bigint
$$;
REVOKE ALL ON FUNCTION public.exposure_used_total(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_used_total(text, text) TO CURRENT_USER;

CREATE OR REPLACE FUNCTION public.exposure_reserve(p_unit text, p_magnitude bigint, p_decision_id text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.decision_login_tenant();
  v_limit  bigint;
  v_used   bigint;
  v_prior  public.exposure_entry%ROWTYPE;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'exposure_reserve: the login is bound to no tenant' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF current_setting('transaction_isolation') IS DISTINCT FROM 'read committed' THEN
    RAISE EXCEPTION 'exposure_reserve: the meter is only safe in a READ COMMITTED transaction' USING ERRCODE = 'invalid_transaction_state';
  END IF;
  IF p_unit IS NULL OR p_unit !~ '^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$' OR p_magnitude IS NULL OR p_magnitude < 1 OR p_magnitude > 9007199254740991
     OR p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]{1,128}$' THEN
    RAISE EXCEPTION 'exposure_reserve: the unit, the magnitude or the decision is malformed' USING ERRCODE = 'check_violation';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || p_unit, 0));
  SELECT e.limit_magnitude INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.unit = p_unit;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_reserve: the tenant has no envelope in this unit' USING ERRCODE = '23X02';
  END IF;
  SELECT * INTO v_prior FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF FOUND THEN
    IF v_prior.unit <> p_unit OR v_prior.magnitude <> p_magnitude THEN
      RAISE EXCEPTION 'exposure_reserve: the decision was reserved with another magnitude or unit' USING ERRCODE = 'unique_violation';
    END IF;
    IF EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = p_decision_id) THEN
      RAISE EXCEPTION 'exposure_reserve: the reservation of this decision was released, so no room is held for it' USING ERRCODE = '23X06';
    END IF;
  ELSE
    IF NOT public.exposure_decision_is_allow(p_decision_id) THEN
      RAISE EXCEPTION 'exposure_reserve: the decision is not an ALLOW decision of this tenant' USING ERRCODE = '23X07';
    END IF;
    v_used := public.exposure_used_total(v_tenant, p_unit);
    IF v_used + p_magnitude > v_limit THEN
      RAISE EXCEPTION 'exposure_reserve: the reservation would take the meter past its envelope' USING ERRCODE = '23X01';
    END IF;
    INSERT INTO public.exposure_entry (tenant_id, decision_id, unit, currency, magnitude)
    VALUES (v_tenant, p_decision_id, p_unit, CASE WHEN p_unit ~ '^[A-Z]{3}$' THEN p_unit END, p_magnitude);
  END IF;
  v_used := public.exposure_used_total(v_tenant, p_unit);
  RETURN QUERY SELECT v_used, v_limit;
END $$;

CREATE OR REPLACE FUNCTION public.exposure_read(p_unit text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT public.exposure_used_total(v.tenant_id, v.unit), v.limit_magnitude
    FROM public.exposure_envelope v
   WHERE v.unit = p_unit AND v.tenant_id = public.decision_login_tenant()
$$;

CREATE OR REPLACE FUNCTION public.exposure_release(p_decision_id text, p_reason text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.decision_login_tenant();
  v_entry  public.exposure_entry%ROWTYPE;
  v_prior  public.exposure_release%ROWTYPE;
  v_limit  bigint;
  v_used   bigint;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'exposure_release: the login is bound to no tenant' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF current_setting('transaction_isolation') IS DISTINCT FROM 'read committed' THEN
    RAISE EXCEPTION 'exposure_release: the meter is only safe in a READ COMMITTED transaction' USING ERRCODE = 'invalid_transaction_state';
  END IF;
  IF p_reason IS NULL OR p_reason NOT IN ('WATCH_CLOSED', 'REMEDY_UNDONE') OR p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]{1,128}$' THEN
    RAISE EXCEPTION 'exposure_release: the decision or the reason is malformed' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO v_entry FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_release: no such reservation for this tenant' USING ERRCODE = '23X03';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || v_entry.unit, 0));
  SELECT * INTO v_prior FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = p_decision_id;
  IF FOUND THEN
    IF v_prior.reason <> p_reason THEN
      RAISE EXCEPTION 'exposure_release: the reservation was released for another reason' USING ERRCODE = 'unique_violation';
    END IF;
  ELSE
    IF p_reason = 'WATCH_CLOSED' AND EXISTS (SELECT 1 FROM public.exposure_late_success l WHERE l.tenant_id = v_tenant AND l.decision_id = p_decision_id) THEN
      RAISE EXCEPTION 'exposure_release: a late success is recorded, so the watch did not close with none' USING ERRCODE = '23X04';
    END IF;
    INSERT INTO public.exposure_release (tenant_id, decision_id, reason) VALUES (v_tenant, p_decision_id, p_reason);
  END IF;
  SELECT e.limit_magnitude INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.unit = v_entry.unit;
  v_used := public.exposure_used_total(v_tenant, v_entry.unit);
  RETURN QUERY SELECT v_used, v_limit;
END $$;

CREATE OR REPLACE FUNCTION public.exposure_record_late(p_decision_id text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.decision_login_tenant();
  v_entry  public.exposure_entry%ROWTYPE;
  v_limit  bigint;
  v_used   bigint;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'exposure_record_late: the login is bound to no tenant' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF current_setting('transaction_isolation') IS DISTINCT FROM 'read committed' THEN
    RAISE EXCEPTION 'exposure_record_late: the meter is only safe in a READ COMMITTED transaction' USING ERRCODE = 'invalid_transaction_state';
  END IF;
  IF p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]{1,128}$' THEN
    RAISE EXCEPTION 'exposure_record_late: the decision is malformed' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO v_entry FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_record_late: no such reservation for this tenant' USING ERRCODE = '23X03';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || v_entry.unit, 0));
  IF EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = p_decision_id) THEN
    RAISE EXCEPTION 'exposure_record_late: the reservation was already released' USING ERRCODE = '23X05';
  END IF;
  INSERT INTO public.exposure_late_success (tenant_id, decision_id) VALUES (v_tenant, p_decision_id) ON CONFLICT DO NOTHING;
  SELECT e.limit_magnitude INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.unit = v_entry.unit;
  v_used := public.exposure_used_total(v_tenant, v_entry.unit);
  RETURN QUERY SELECT v_used, v_limit;
END $$;

-- 3. the realised magnitude of an incident: the excess over the reservation it was covered by, recorded whatever the meter stands at
CREATE FUNCTION public.exposure_record_realised(p_decision_id text, p_incident_id text, p_unit text, p_realised bigint)
RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint, excess_magnitude bigint, written boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.decision_login_tenant();
  v_limit  bigint;
  v_used   bigint;
  v_entry  public.exposure_entry%ROWTYPE;
  v_ex     public.exposure_excess%ROWTYPE;
  v_late   public.exposure_late_success%ROWTYPE;
  v_cover  bigint := 0;
  v_excess bigint;
  v_held   boolean := false;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'exposure_record_realised: the login is bound to no tenant' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF current_setting('transaction_isolation') IS DISTINCT FROM 'read committed' THEN
    RAISE EXCEPTION 'exposure_record_realised: the meter is only safe in a READ COMMITTED transaction' USING ERRCODE = 'invalid_transaction_state';
  END IF;
  IF p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]{1,128}$' OR p_incident_id IS NULL OR p_incident_id !~ '^[A-Za-z0-9_.:@-]{1,128}$'
     OR p_unit IS NULL OR p_unit !~ '^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$' OR p_realised IS NULL OR p_realised < 1 OR p_realised > 9007199254740991 THEN
    RAISE EXCEPTION 'exposure_record_realised: the decision, the incident, the unit or the magnitude is malformed' USING ERRCODE = 'check_violation';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || p_unit, 0));
  SELECT e.limit_magnitude INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.unit = p_unit;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_record_realised: the tenant has no envelope in this unit' USING ERRCODE = '23X02';
  END IF;
  -- a replay of the incident counts once (INV-21): the excess row, or the late-held marker when the excess was 0
  SELECT * INTO v_ex FROM public.exposure_excess x WHERE x.tenant_id = v_tenant AND x.incident_id = p_incident_id;
  IF FOUND THEN
    IF v_ex.decision_id <> p_decision_id OR v_ex.unit <> p_unit THEN
      RAISE EXCEPTION 'exposure_record_realised: the incident was recorded for another decision or unit' USING ERRCODE = 'unique_violation';
    END IF;
    v_used := public.exposure_used_total(v_tenant, p_unit);
    RETURN QUERY SELECT v_used, v_limit, v_ex.magnitude, false;
    RETURN;
  END IF;
  SELECT * INTO v_late FROM public.exposure_late_success l WHERE l.tenant_id = v_tenant AND l.incident_id = p_incident_id;
  IF FOUND THEN
    IF v_late.decision_id <> p_decision_id THEN
      RAISE EXCEPTION 'exposure_record_realised: the incident was recorded for another decision' USING ERRCODE = 'unique_violation';
    END IF;
    v_used := public.exposure_used_total(v_tenant, p_unit);
    RETURN QUERY SELECT v_used, v_limit, 0::bigint, false;
    RETURN;
  END IF;
  SELECT * INTO v_entry FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF FOUND THEN
    IF v_entry.unit <> p_unit THEN
      RAISE EXCEPTION 'exposure_record_realised: the decision was reserved in another unit' USING ERRCODE = 'unique_violation';
    END IF;
    -- the reservation covers the first realised effect only: not when it is released, and not when an earlier incident already held it late
    IF NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = p_decision_id)
       AND NOT EXISTS (SELECT 1 FROM public.exposure_late_success l WHERE l.tenant_id = v_tenant AND l.decision_id = p_decision_id) THEN
      v_cover := v_entry.magnitude;
      v_held := true;
    END IF;
  END IF;
  v_excess := greatest(p_realised - v_cover, 0);
  IF v_held THEN
    INSERT INTO public.exposure_late_success (tenant_id, decision_id, incident_id) VALUES (v_tenant, p_decision_id, p_incident_id);
  END IF;
  IF v_excess > 0 THEN
    INSERT INTO public.exposure_excess (tenant_id, incident_id, decision_id, unit, magnitude) VALUES (v_tenant, p_incident_id, p_decision_id, p_unit, v_excess);
  END IF;
  v_used := public.exposure_used_total(v_tenant, p_unit);
  RETURN QUERY SELECT v_used, v_limit, v_excess, (v_held OR v_excess > 0);
END $$;
REVOKE ALL ON FUNCTION public.exposure_record_realised(text, text, text, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_record_realised(text, text, text, bigint) TO trust_rw;

-- 2. the grant's expiry and the room it held, in one call
CREATE FUNCTION public.exposure_release_expired_grant(p_grant_id text, p_now timestamptz)
RETURNS TABLE (decision_id text, unit text, magnitude bigint, used_magnitude bigint, limit_magnitude bigint, grant_expired boolean, room_released boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
#variable_conflict use_column
DECLARE
  v_tenant  text := public.decision_login_tenant();
  v_grant   public.decision_grant%ROWTYPE;
  v_entry   public.exposure_entry%ROWTYPE;
  v_limit   bigint;
  v_used    bigint;
  v_expired boolean := false;
  v_freed   boolean := false;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'exposure_release_expired_grant: the login is bound to no tenant' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF current_setting('transaction_isolation') IS DISTINCT FROM 'read committed' THEN
    RAISE EXCEPTION 'exposure_release_expired_grant: the meter is only safe in a READ COMMITTED transaction' USING ERRCODE = 'invalid_transaction_state';
  END IF;
  IF p_grant_id IS NULL OR p_grant_id !~ '^[A-Za-z0-9_.:@-]{1,128}$' OR p_now IS NULL THEN
    RAISE EXCEPTION 'exposure_release_expired_grant: the grant or the time is malformed' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO v_grant FROM public.decision_grant g WHERE g.grant_id = p_grant_id AND g.tenant_id = v_tenant FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_release_expired_grant: the tenant has no such grant' USING ERRCODE = '23X08';
  END IF;
  IF v_grant.status = 'ISSUED' THEN
    IF v_grant.expires_at > p_now OR EXISTS (SELECT 1 FROM public.grant_spend s WHERE s.tenant_id = v_tenant AND s.grant_id = p_grant_id) THEN
      RAISE EXCEPTION 'exposure_release_expired_grant: the grant has not expired, or was spent' USING ERRCODE = '23X09';
    END IF;
    UPDATE public.decision_grant g SET status = 'EXPIRED' WHERE g.grant_id = p_grant_id AND g.tenant_id = v_tenant;
    v_expired := true;
  ELSIF v_grant.status IN ('EXPIRED', 'VOID') THEN
    -- A1158, A1169: a grant that Execution ended (0012 lets execution_rw set either status) is read from the spend record, after the grant row lock above, so a spend that began first is seen: the grant's
    -- foreign key from grant_spend takes a key-share lock on the row we hold. A spend row means spent whatever the status says. The status is left as it is (EXPIRED and VOID are final, 0014).
    IF EXISTS (SELECT 1 FROM public.grant_spend s WHERE s.tenant_id = v_tenant AND s.grant_id = p_grant_id) THEN
      RAISE EXCEPTION 'exposure_release_expired_grant: the grant was spent' USING ERRCODE = '23X09';
    END IF;
  ELSE
    RAISE EXCEPTION 'exposure_release_expired_grant: the grant is %, not an unspent grant', v_grant.status USING ERRCODE = '23X09';
  END IF;
  SELECT * INTO v_entry FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = v_grant.decision_id;
  IF NOT FOUND THEN
    RETURN QUERY SELECT v_grant.decision_id, NULL::text, NULL::bigint, NULL::bigint, NULL::bigint, v_expired, false;
    RETURN;
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || v_entry.unit, 0));
  IF NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = v_entry.decision_id)
     AND NOT EXISTS (SELECT 1 FROM public.exposure_late_success l WHERE l.tenant_id = v_tenant AND l.decision_id = v_entry.decision_id)
     AND NOT EXISTS (SELECT 1 FROM public.decision_grant o WHERE o.tenant_id = v_tenant AND o.decision_id = v_entry.decision_id AND o.grant_id <> p_grant_id
                       AND (o.status IN ('SPENT', 'ISSUED') OR EXISTS (SELECT 1 FROM public.grant_spend s WHERE s.tenant_id = o.tenant_id AND s.grant_id = o.grant_id))) THEN
    INSERT INTO public.exposure_release (tenant_id, decision_id, reason) VALUES (v_tenant, v_entry.decision_id, CASE WHEN v_grant.status = 'VOID' THEN 'GRANT_VOIDED' ELSE 'GRANT_EXPIRED' END);
    v_freed := true;
  END IF;
  SELECT e.limit_magnitude INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.unit = v_entry.unit;
  v_used := public.exposure_used_total(v_tenant, v_entry.unit);
  RETURN QUERY SELECT v_entry.decision_id, v_entry.unit, v_entry.magnitude, v_used, v_limit, v_expired, v_freed;
END $$;
REVOKE ALL ON FUNCTION public.exposure_release_expired_grant(text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_release_expired_grant(text, timestamptz) TO trust_rw;
