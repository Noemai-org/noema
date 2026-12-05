-- 0052: the per-tenant exposure meter (TRU-17 slice 2; PERD REQ-TRU-014, REQ-SEC-004, REQ-AUD-001; SoT INV-31, INV-32, INV-12; AGENT-16). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). Number 0052 is the one TRU-17 holds (0053 CON-12, 0054 TRU-19); the later PR to merge renumbers (A34); `Migrate` accepts a gap.
--
-- The meter is a Postgres row read and updated in the spend transaction, never cached, never held by a workflow (INV-30). exposure_envelope: the limit of one tenant and currency (the pack-declared
-- residual-risk envelope, provisioned by the migrating role through provision_exposure_envelope(); the number is Founder data and is never in code, AGENT-16). exposure_entry: one row per reserved
-- decision, insert-only; the meter's `used` is the sum of its entries, so the meter cannot disagree with its history. exposure_reserve() is the only writer of an entry: under an advisory lock
-- on the tenant and currency it refuses a reservation that would take the meter past its limit (23X01, inclusive: exactly the limit is allowed), refuses a missing envelope (23X02: an unreadable
-- meter is not eligible), and counts a replay of the same decision once (a replay with another amount or currency is refused). The tenant is the login's (decision_login_tenant()), never an argument.
-- Trust alone calls it. Neither table is ever updated, deleted or truncated by any role.
-- A893 (committed in DEC-2026-12-05-architect-rulings-a882-a907): every remedy reserves room, whatever its finality. Room comes back in two ways only. exposure_release(decision, reason) gives it back for
-- WATCH_CLOSED (the late-arrival watch on the original closed with no late success, which exposure_record_late() would have recorded) or REMEDY_UNDONE (CORRECTION_CONFIRMED); a release is a row beside the
-- insert-only reservation, never an edit of it, and `used` is the sum of the reservations that have none. exposure_record_late(decision) records a late success: the room stays taken (the meter does not move),
-- WATCH_CLOSED can no longer release it, and only REMEDY_UNDONE can; a late success on a reservation already released is refused (23X05: the watch had closed, the case is escalated, not absorbed).
-- Both are counted once (INV-21), take the tenant from the login, and are for Trust alone. The Record events EXPOSURE_RELEASED and EXPOSURE_RECORDED are appended in the same transaction by Trust's
-- recorder over record-event.v4; their payloads are not decided by A879, so no event is written here.

CREATE TABLE exposure_envelope (
  tenant_id      text NOT NULL REFERENCES tenant (tenant_id),
  currency       text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  limit_minor    bigint NOT NULL CHECK (limit_minor >= 1 AND limit_minor <= 9007199254740991),
  provisioned_by text NOT NULL CHECK (provisioned_by <> ''),
  provisioned_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exposure_envelope_pkey PRIMARY KEY (tenant_id, currency)
);

CREATE TABLE exposure_entry (
  tenant_id    text NOT NULL,
  decision_id  text NOT NULL CHECK (decision_id ~ '^[A-Za-z0-9_.:@-]+$'),
  currency     text NOT NULL,
  amount_minor bigint NOT NULL CHECK (amount_minor >= 1 AND amount_minor <= 9007199254740991),
  recorded_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exposure_entry_pkey PRIMARY KEY (tenant_id, decision_id),
  CONSTRAINT exposure_entry_envelope_fkey FOREIGN KEY (tenant_id, currency) REFERENCES exposure_envelope (tenant_id, currency)
);
CREATE INDEX exposure_entry_meter_idx ON exposure_entry (tenant_id, currency);

CREATE TABLE exposure_release (
  tenant_id   text NOT NULL,
  decision_id text NOT NULL,
  reason      text NOT NULL CHECK (reason IN ('WATCH_CLOSED', 'REMEDY_UNDONE')),
  released_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exposure_release_pkey PRIMARY KEY (tenant_id, decision_id),
  CONSTRAINT exposure_release_entry_fkey FOREIGN KEY (tenant_id, decision_id) REFERENCES exposure_entry (tenant_id, decision_id)
);

CREATE TABLE exposure_late_success (
  tenant_id   text NOT NULL,
  decision_id text NOT NULL,
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exposure_late_success_pkey PRIMARY KEY (tenant_id, decision_id),
  CONSTRAINT exposure_late_success_entry_fkey FOREIGN KEY (tenant_id, decision_id) REFERENCES exposure_entry (tenant_id, decision_id)
);

CREATE TRIGGER exposure_envelope_immutable BEFORE UPDATE OR DELETE ON exposure_envelope FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_envelope_no_truncate BEFORE TRUNCATE ON exposure_envelope FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_entry_immutable BEFORE UPDATE OR DELETE ON exposure_entry FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_entry_no_truncate BEFORE TRUNCATE ON exposure_entry FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_release_immutable BEFORE UPDATE OR DELETE ON exposure_release FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_release_no_truncate BEFORE TRUNCATE ON exposure_release FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_late_success_immutable BEFORE UPDATE OR DELETE ON exposure_late_success FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER exposure_late_success_no_truncate BEFORE TRUNCATE ON exposure_late_success FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON exposure_envelope FROM PUBLIC;
REVOKE ALL ON exposure_entry FROM PUBLIC;
REVOKE ALL ON exposure_release FROM PUBLIC;
REVOKE ALL ON exposure_late_success FROM PUBLIC;
GRANT SELECT ON exposure_envelope TO trust_rw;   -- nobody holds INSERT: the two functions below write
GRANT SELECT ON exposure_entry TO trust_rw;
GRANT SELECT ON exposure_release TO trust_rw;
GRANT SELECT ON exposure_late_success TO trust_rw;

-- Row security, FORCE as in 0018: the owner (the migrating role, which runs the SECURITY DEFINER functions) is subject too, so it gets its own scoped policies.
ALTER TABLE exposure_envelope ENABLE ROW LEVEL SECURITY;
CREATE POLICY exposure_envelope_read ON exposure_envelope FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_envelope_read_definer ON exposure_envelope FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
-- No policy admits provision_exposure_envelope()'s insert: a provisioning write names any tenant, so it cannot be bound to a login's tenant (the tenant-isolation guard refuses an unbound policy). The migrating
-- role is a superuser, as the migrations README states, and is not subject to row security; one that is not is refused (fails closed).
ALTER TABLE exposure_envelope FORCE ROW LEVEL SECURITY;
ALTER TABLE exposure_release ENABLE ROW LEVEL SECURITY;
CREATE POLICY exposure_release_read ON exposure_release FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_release_read_definer ON exposure_release FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_release_write ON exposure_release FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE exposure_release FORCE ROW LEVEL SECURITY;
ALTER TABLE exposure_late_success ENABLE ROW LEVEL SECURITY;
CREATE POLICY exposure_late_success_read ON exposure_late_success FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_late_success_read_definer ON exposure_late_success FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_late_success_write ON exposure_late_success FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE exposure_late_success FORCE ROW LEVEL SECURITY;
ALTER TABLE exposure_entry ENABLE ROW LEVEL SECURITY;
CREATE POLICY exposure_entry_read ON exposure_entry FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_entry_read_definer ON exposure_entry FOR SELECT TO CURRENT_USER USING (tenant_id = decision_login_tenant());
CREATE POLICY exposure_entry_reserve ON exposure_entry FOR INSERT TO CURRENT_USER WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE exposure_entry FORCE ROW LEVEL SECURITY;

CREATE FUNCTION provision_exposure_envelope(p_tenant text, p_currency text, p_limit_minor bigint) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  INSERT INTO public.exposure_envelope (tenant_id, currency, limit_minor, provisioned_by) VALUES (p_tenant, p_currency, p_limit_minor, session_user);
END $$;
REVOKE ALL ON FUNCTION provision_exposure_envelope(text, text, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION provision_exposure_envelope(text, text, bigint) TO CURRENT_USER;

CREATE FUNCTION exposure_reserve(p_currency text, p_amount_minor bigint, p_decision_id text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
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
  IF p_currency IS NULL OR p_currency !~ '^[A-Z]{3}$' OR p_amount_minor IS NULL OR p_amount_minor < 1 OR p_amount_minor > 9007199254740991
     OR p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]+$' THEN
    RAISE EXCEPTION 'exposure_reserve: the currency, the amount or the decision is malformed' USING ERRCODE = 'check_violation';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || p_currency, 0));
  SELECT e.limit_minor INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.currency = p_currency;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_reserve: the tenant has no envelope in this currency' USING ERRCODE = '23X02';
  END IF;
  SELECT * INTO v_prior FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF FOUND THEN
    IF v_prior.currency <> p_currency OR v_prior.amount_minor <> p_amount_minor THEN
      RAISE EXCEPTION 'exposure_reserve: the decision was reserved with another amount or currency' USING ERRCODE = 'unique_violation';
    END IF;
  ELSE
    SELECT coalesce(sum(x.amount_minor), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.currency = p_currency
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
    IF v_used + p_amount_minor > v_limit THEN
      RAISE EXCEPTION 'exposure_reserve: the reservation would take the meter past its envelope' USING ERRCODE = '23X01';
    END IF;
    INSERT INTO public.exposure_entry (tenant_id, decision_id, currency, amount_minor) VALUES (v_tenant, p_decision_id, p_currency, p_amount_minor);
  END IF;
  SELECT coalesce(sum(x.amount_minor), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.currency = p_currency
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
  RETURN QUERY SELECT v_used, v_limit;
END $$;
REVOKE ALL ON FUNCTION exposure_reserve(text, bigint, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION exposure_reserve(text, bigint, text) TO trust_rw;

-- The read is the caller's own (SECURITY INVOKER): Trust sees its tenant's rows under row security. No envelope gives no row, which the caller treats as an unreadable meter.
CREATE FUNCTION exposure_read(p_currency text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $$
  SELECT coalesce(sum(x.amount_minor), 0)::bigint, v.limit_minor
    FROM public.exposure_envelope v LEFT JOIN public.exposure_entry x ON x.tenant_id = v.tenant_id AND x.currency = v.currency
         AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id)
   WHERE v.currency = p_currency
   GROUP BY v.limit_minor
$$;
REVOKE ALL ON FUNCTION exposure_read(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION exposure_read(text) TO trust_rw;

-- exposure_release and exposure_record_late: each takes the same advisory lock as exposure_reserve for the entry's currency and answers the meter as it stands after the call.
CREATE FUNCTION exposure_release(p_decision_id text, p_reason text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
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
  IF p_reason IS NULL OR p_reason NOT IN ('WATCH_CLOSED', 'REMEDY_UNDONE') OR p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]+$' THEN
    RAISE EXCEPTION 'exposure_release: the decision or the reason is malformed' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO v_entry FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_release: no such reservation for this tenant' USING ERRCODE = '23X03';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || v_entry.currency, 0));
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
  SELECT e.limit_minor INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.currency = v_entry.currency;
  SELECT coalesce(sum(x.amount_minor), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.currency = v_entry.currency
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
  RETURN QUERY SELECT v_used, v_limit;
END $$;
REVOKE ALL ON FUNCTION exposure_release(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION exposure_release(text, text) TO trust_rw;

CREATE FUNCTION exposure_record_late(p_decision_id text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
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
  IF p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]+$' THEN
    RAISE EXCEPTION 'exposure_record_late: the decision is malformed' USING ERRCODE = 'check_violation';
  END IF;
  SELECT * INTO v_entry FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.decision_id = p_decision_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'exposure_record_late: no such reservation for this tenant' USING ERRCODE = '23X03';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('exposure:' || v_tenant || ':' || v_entry.currency, 0));
  IF EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = p_decision_id) THEN
    RAISE EXCEPTION 'exposure_record_late: the reservation was already released' USING ERRCODE = '23X05';
  END IF;
  INSERT INTO public.exposure_late_success (tenant_id, decision_id) VALUES (v_tenant, p_decision_id) ON CONFLICT DO NOTHING;
  SELECT e.limit_minor INTO v_limit FROM public.exposure_envelope e WHERE e.tenant_id = v_tenant AND e.currency = v_entry.currency;
  SELECT coalesce(sum(x.amount_minor), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.currency = v_entry.currency
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
  RETURN QUERY SELECT v_used, v_limit;
END $$;
REVOKE ALL ON FUNCTION exposure_record_late(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION exposure_record_late(text) TO trust_rw;
