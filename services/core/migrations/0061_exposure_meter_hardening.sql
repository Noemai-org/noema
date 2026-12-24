-- 0061: the exposure meter's hardening (TRU-17 follow-up to 0052; ruling A1010, interim, 7 Dec 2026; C2's read of 0052, P2 1, 2 and 8, and the nits; PERD REQ-TRU-014, REQ-SEC-004, REQ-AUD-001;
-- SoT INV-31, INV-32, INV-21, INV-12; AGENT-16). Forward-only: 0052 is not edited; the three writing functions are replaced (CREATE OR REPLACE keeps their owner and their grants). Tier 1 (migration).
-- The number is a claim (ruling A1011: A1023: the next free number is 0061; 0059 is #1380 and 0060 is #1398); `Migrate` accepts a gap.
--
-- 1. A replay of the reservation of a RELEASED decision is refused (23X06). The decision is out of the sum, so a success would tell the caller that room is held when it is not: other remedies could
--    fill the envelope and the replayed remedy would then go past it (P2 1). A replay of a reservation that is not released still answers the meter, counted once (INV-21).
-- 2. The three writing functions (exposure_reserve, exposure_release, exposure_record_late) refuse any transaction that is not READ COMMITTED (25000), before they read or write anything. The
--    no-overrun guarantee rests on the advisory lock being taken before the sum is read; in a REPEATABLE READ or SERIALIZABLE caller the snapshot may predate the lock, so two reservations of
--    different decisions could both pass and both commit past the limit (P2 2).
-- 3. A NEW reservation rests on the tenant's own ALLOW decision (23X07): none, a REJECT, an ESCALATE and another tenant's decision reserve nothing (P2 8). The decision is read by
--    exposure_decision_is_allow(), SECURITY DEFINER, owned by record_append (the owner of decision_record, as freeze_clearing_decision_t of 0047 is), filtered on decision_login_tenant() and
--    returning one boolean; its SELECT policy matches the login's own tenant only. The check cannot be a trigger on exposure_entry: the entry is inserted by a definer function, so a trigger
--    would run as the migrating role, which has no read of decision_record. The Record row of the decision is written in the same transaction by Trust's recorder; the database can only check that
--    the decision exists as an ALLOW of this tenant.
-- 4. A decision id is 1 to 128 characters in the three writing functions (nit: a very long id failed at the index-row limit, 54000, by accident).
--
-- Lock order (P2 7). A transaction that takes more than one of the locks below takes them in this order, and no function takes one earlier than its place:
--   (a) the effect slot (0049, effect_slot)   (b) the scope row (0055)   (c) the exposure meter's advisory lock (this file and 0052): taken LAST, once per call, for one tenant and one currency.
-- A caller that reserves in two currencies in one transaction takes them in sorted currency order; the database cannot enforce that, and an out-of-order caller is aborted by PostgreSQL (40P01),
-- which is fail-safe. exposure_record_late after REMEDY_UNDONE raises 23X05 inside Trust's transaction, which rolls back that transaction's Record append: the caller catches it and escalates in a
-- separate transaction ("escalated, not absorbed", A893).
--
-- Not here: P2 6 (a new limit is an insert-only new version). A provisioned limit still cannot be changed; the debt entry with its owner and removal condition is in the `docs` register.

GRANT CREATE ON SCHEMA public TO record_append;
GRANT EXECUTE ON FUNCTION public.decision_login_tenant() TO record_append;

-- record_append, the owner of decision_record, reads it for the calling login's own tenant: the same columns 0047 granted, a second policy that matches decision_login_tenant() (the login's own
-- mapping; a session with no mapping, including record_append's own, matches nothing).
CREATE POLICY decision_record_exposure_read ON public.decision_record FOR SELECT TO record_append USING (tenant_id = public.decision_login_tenant());

CREATE FUNCTION public.exposure_decision_is_allow(p_decision_id text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT EXISTS (SELECT 1 FROM public.decision_record d
                  WHERE d.tenant_id = public.decision_login_tenant() AND d.decision_id = p_decision_id AND d.outcome = 'ALLOW')
$$;
ALTER FUNCTION public.exposure_decision_is_allow(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.exposure_decision_is_allow(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_decision_is_allow(text) TO CURRENT_USER;

REVOKE CREATE ON SCHEMA public FROM record_append;

CREATE OR REPLACE FUNCTION exposure_reserve(p_currency text, p_amount_minor bigint, p_decision_id text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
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
  IF p_currency IS NULL OR p_currency !~ '^[A-Z]{3}$' OR p_amount_minor IS NULL OR p_amount_minor < 1 OR p_amount_minor > 9007199254740991
     OR p_decision_id IS NULL OR p_decision_id !~ '^[A-Za-z0-9_.:@-]{1,128}$' THEN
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
    IF EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = v_tenant AND r.decision_id = p_decision_id) THEN
      RAISE EXCEPTION 'exposure_reserve: the reservation of this decision was released, so no room is held for it' USING ERRCODE = '23X06';
    END IF;
  ELSE
    IF NOT public.exposure_decision_is_allow(p_decision_id) THEN
      RAISE EXCEPTION 'exposure_reserve: the decision is not an ALLOW decision of this tenant' USING ERRCODE = '23X07';
    END IF;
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

CREATE OR REPLACE FUNCTION exposure_release(p_decision_id text, p_reason text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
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

CREATE OR REPLACE FUNCTION exposure_record_late(p_decision_id text) RETURNS TABLE (used_minor bigint, limit_minor bigint)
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
