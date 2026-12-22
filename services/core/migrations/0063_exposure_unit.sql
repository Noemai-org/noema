-- 0063: finality and exposure are a bounded magnitude in a pack-declared unit (PCK-07 neutrality; rulings A1069 (D3) and A1063; PERD REQ-TRU-014, REQ-SEC-004, REQ-AUD-001; SoT INV-14, INV-32,
-- INV-31, INV-12, INV-21; AGENT-15, AGENT-16). Forward-only: 0052 and 0061 are not edited. Tier 1 (migration; an independent role reads it, A685). The number is a claim: the next free number at
-- merge time applies, the Steward renumbers (A34), and `Migrate` accepts a gap.
--
-- A1069 (D3): "Finality and exposure are a bounded magnitude in a pack-declared unit (currency minor units, items, hours, seats). Money is one unit kind. A new forward-only migration adds `unit`
-- to the exposure tables. No threshold, margin or limit value changes; INV-32 is unchanged." This file does that and nothing else: it changes no limit, no window, no margin, no privilege, no
-- policy and no trigger, and it provisions nothing.
--
-- 1. The tables. `exposure_envelope` and `exposure_entry` gain `unit` (NOT NULL), backfilled from the `currency` column of every existing row, so no row is lost and none changes meaning. The
--    backfill is a stored generated column converted to a plain one (ALTER COLUMN ... DROP EXPRESSION, PostgreSQL 13 and later): the table rewrite fires no row trigger and no row-security
--    policy, so the immutability triggers of 0052 stay in force and are not disabled, not even for the length of this file. The key of the envelope, the foreign key of the entry and the
--    index of the meter move from (tenant_id, currency) to (tenant_id, unit): the meter is keyed by (tenant, unit). Same names as in 0052 for the key, the foreign key and the index.
--    The unit has the shape money.v2 gives it and no other: a three-capital currency code, or a pack unit id `<pack>.unit.<name>` (money.v2 CurrencyCode and PackUnit). The database checks the
--    shape and never which units a pack declares: that is the core's check against the pack (INV-14). No pack name is written here.
--    `currency` stays, readable and LEGACY (COMMENT ON COLUMN): it is NULL-able now, equals the unit for a currency unit and is NULL for any other unit (a CHECK keeps it from ever disagreeing
--    with `unit`), and nothing reads it for a decision. `limit_minor` becomes `limit_magnitude` and `amount_minor` becomes `magnitude` (column renames; their range CHECKs follow the column
--    and are renamed). The bounds are unchanged: 1 to 2^53-1.
--
-- 2. The functions. The five that read or write the tables are dropped and created again with neutral names, because a parameter name and an output column cannot be renamed in place:
--    provision_exposure_envelope(tenant, unit, limit_magnitude), exposure_reserve(unit, magnitude, decision) and exposure_read(unit) (the output columns are used_magnitude and
--    limit_magnitude), exposure_release(decision, reason) and exposure_record_late(decision). Every check, every SQLSTATE (23X01 to 23X07, 25000, 23514, 42501), the order of the checks, the
--    READ COMMITTED guard, the ALLOW-decision check, the owner, SECURITY DEFINER, the search_path and each grant are those of 0052 and 0061, line for line; the advisory lock key is
--    'exposure:' || tenant || ':' || unit, so for a currency it is byte-for-byte the key it was. Lock order (0061) holds with "sorted unit order" where it said "sorted currency order".
--    exposure_decision_is_allow (0061) names no column of these tables and is not touched. No Go code calls any of the five (the later slice that does is written against these names).
--
-- 3. The emitter allow-list (A1063's first half). A1063 asks that the `mock-*` emitter allow-list of 0011, 0046 and 0056 be replaced by the neutral emitter set. Finding, from the live schema
--    (every migration applied in order, in test TestNoLiveEmitterAllowListNamesATarget): NO live SQL object holds a `mock-*` name in an allow-list, so there is nothing to replace and this
--    file replaces nothing, registers no emitter and widens no identity.
--      * 0011:46 and 0046:51 held the list inside the body of provision_emitter_login (the seven target names among twelve), and 0013 and 0046 held the signing identities inside
--        noema_sig.signing_identity. Both were replaced by reads of emitter_registry in 0056 (0056:73 and 0056:79), which seeds ten rows and "less the seven mock names (A928)" (0056:5-6):
--        "a target never writes into Noema's Record (A876), so [the seven names] are no emitters and no login can be bound to them" (0056:6).
--      * 0056:31 (emitter_registry_mock_never_signs) is a deny rule, not an allow rule: a row named like a target can never hold a key. It stays; this file does not touch it.
--      * The registry's rows are the power identities and the runtime emitters of PERD 41.1 and A787 (0056:38-47); it is deny-by-default (a name that is not a row is refused by
--        provision_emitter_login), per identity (login_power and one login per tenant and emitter), and this file adds none and removes none. Old set (0011/0046 bodies) = 12 names of which 7
--        were targets; live set (0056 rows, unchanged by this file) = 10 names of which 0 are targets; new set (after this file) = the live set.
--      * The neutral `mock-source` emitter of the v5 record-event contract is a contract value (an actor name in a contract), not a registry row: a target never writes into the Record, so
--        no row, no login and no key is created for it here. The core's own closed writer set (record/chain/actors.json) still lists the seven target names with reason A928; it is a JSON
--        file outside this migration and outside SQL, so it is reported to the Architect, not changed here.
--
-- Rollout. A database that holds 0052 and 0061 with rows is migrated in one transaction (applyOne): the rewrite takes ACCESS EXCLUSIVE on two small tables (one row per tenant and unit, and one
-- per reserved decision) for its length. No role is created (TestNoMigrationAfter0001CreatesARole). Tests: platform/db/exposure_unit_test.go, and the exposure tests of 0052 and 0061 with
-- their identifiers renamed and every assertion kept.

-- 1. exposure_envelope
ALTER TABLE public.exposure_envelope ADD COLUMN unit text GENERATED ALWAYS AS (currency) STORED;
ALTER TABLE public.exposure_envelope ALTER COLUMN unit DROP EXPRESSION;
ALTER TABLE public.exposure_envelope ALTER COLUMN unit SET NOT NULL;

-- 1. exposure_entry
ALTER TABLE public.exposure_entry ADD COLUMN unit text GENERATED ALWAYS AS (currency) STORED;
ALTER TABLE public.exposure_entry ALTER COLUMN unit DROP EXPRESSION;
ALTER TABLE public.exposure_entry ALTER COLUMN unit SET NOT NULL;

-- the meter's key moves from (tenant, currency) to (tenant, unit)
ALTER TABLE public.exposure_entry DROP CONSTRAINT exposure_entry_envelope_fkey;
DROP INDEX public.exposure_entry_meter_idx;
ALTER TABLE public.exposure_envelope DROP CONSTRAINT exposure_envelope_pkey;
ALTER TABLE public.exposure_envelope DROP CONSTRAINT exposure_envelope_currency_check;

ALTER TABLE public.exposure_envelope RENAME COLUMN limit_minor TO limit_magnitude;
ALTER TABLE public.exposure_envelope RENAME CONSTRAINT exposure_envelope_limit_minor_check TO exposure_envelope_limit_magnitude_check;
ALTER TABLE public.exposure_entry RENAME COLUMN amount_minor TO magnitude;
ALTER TABLE public.exposure_entry RENAME CONSTRAINT exposure_entry_amount_minor_check TO exposure_entry_magnitude_check;

ALTER TABLE public.exposure_envelope ALTER COLUMN currency DROP NOT NULL;
ALTER TABLE public.exposure_entry ALTER COLUMN currency DROP NOT NULL;

ALTER TABLE public.exposure_envelope ADD CONSTRAINT exposure_envelope_pkey PRIMARY KEY (tenant_id, unit);
ALTER TABLE public.exposure_envelope ADD CONSTRAINT exposure_envelope_unit_check CHECK (unit ~ '^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$');
ALTER TABLE public.exposure_envelope ADD CONSTRAINT exposure_envelope_legacy_currency_check CHECK (currency IS NULL OR currency = unit);
ALTER TABLE public.exposure_entry ADD CONSTRAINT exposure_entry_unit_check CHECK (unit ~ '^([A-Z]{3}|[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*)$');
ALTER TABLE public.exposure_entry ADD CONSTRAINT exposure_entry_legacy_currency_check CHECK (currency IS NULL OR currency = unit);
ALTER TABLE public.exposure_entry ADD CONSTRAINT exposure_entry_envelope_fkey FOREIGN KEY (tenant_id, unit) REFERENCES public.exposure_envelope (tenant_id, unit);
CREATE INDEX exposure_entry_meter_idx ON public.exposure_entry (tenant_id, unit);

COMMENT ON COLUMN public.exposure_envelope.currency IS 'LEGACY (0063, A1069): the unit of a currency envelope, NULL for any other unit; never read for a decision. The key is (tenant_id, unit).';
COMMENT ON COLUMN public.exposure_entry.currency IS 'LEGACY (0063, A1069): the unit of a currency entry, NULL for any other unit; never read for a decision. The meter is keyed by (tenant_id, unit).';
COMMENT ON COLUMN public.exposure_envelope.unit IS 'The unit of the envelope (0063, A1069): a three-capital currency code or a pack unit id (money.v2). The pack declares which units a deployment uses; the database checks the shape only.';
COMMENT ON COLUMN public.exposure_entry.unit IS 'The unit of the reservation (0063, A1069): equal to the unit of its envelope (foreign key).';

-- 2. the functions, as 0052 and 0061 made them, with neutral names. The grants are those of the originals.
DROP FUNCTION public.provision_exposure_envelope(text, text, bigint);
DROP FUNCTION public.exposure_reserve(text, bigint, text);
DROP FUNCTION public.exposure_read(text);
DROP FUNCTION public.exposure_release(text, text);
DROP FUNCTION public.exposure_record_late(text);

CREATE FUNCTION public.provision_exposure_envelope(p_tenant text, p_unit text, p_limit_magnitude bigint) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  INSERT INTO public.exposure_envelope (tenant_id, unit, currency, limit_magnitude, provisioned_by)
  VALUES (p_tenant, p_unit, CASE WHEN p_unit ~ '^[A-Z]{3}$' THEN p_unit END, p_limit_magnitude, session_user);
END $$;
REVOKE ALL ON FUNCTION public.provision_exposure_envelope(text, text, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.provision_exposure_envelope(text, text, bigint) TO CURRENT_USER;

CREATE FUNCTION public.exposure_reserve(p_unit text, p_magnitude bigint, p_decision_id text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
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
    SELECT coalesce(sum(x.magnitude), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.unit = p_unit
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
    IF v_used + p_magnitude > v_limit THEN
      RAISE EXCEPTION 'exposure_reserve: the reservation would take the meter past its envelope' USING ERRCODE = '23X01';
    END IF;
    INSERT INTO public.exposure_entry (tenant_id, decision_id, unit, currency, magnitude)
    VALUES (v_tenant, p_decision_id, p_unit, CASE WHEN p_unit ~ '^[A-Z]{3}$' THEN p_unit END, p_magnitude);
  END IF;
  SELECT coalesce(sum(x.magnitude), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.unit = p_unit
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
  RETURN QUERY SELECT v_used, v_limit;
END $$;
REVOKE ALL ON FUNCTION public.exposure_reserve(text, bigint, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_reserve(text, bigint, text) TO trust_rw;

-- The read is the caller's tenant's own: SECURITY DEFINER, because the envelope is a registry no power role may select from (A920), and filtered on the tenant of session_user, never an argument.
-- No envelope gives no row, which the caller treats as an unreadable meter; a session with no tenant mapping reads nothing.
CREATE FUNCTION public.exposure_read(p_unit text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT coalesce(sum(x.magnitude), 0)::bigint, v.limit_magnitude
    FROM public.exposure_envelope v LEFT JOIN public.exposure_entry x ON x.tenant_id = v.tenant_id AND x.unit = v.unit
         AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id)
   WHERE v.unit = p_unit AND v.tenant_id = public.decision_login_tenant()
   GROUP BY v.limit_magnitude
$$;
REVOKE ALL ON FUNCTION public.exposure_read(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_read(text) TO trust_rw;

CREATE FUNCTION public.exposure_release(p_decision_id text, p_reason text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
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
  SELECT coalesce(sum(x.magnitude), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.unit = v_entry.unit
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
  RETURN QUERY SELECT v_used, v_limit;
END $$;
REVOKE ALL ON FUNCTION public.exposure_release(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_release(text, text) TO trust_rw;

CREATE FUNCTION public.exposure_record_late(p_decision_id text) RETURNS TABLE (used_magnitude bigint, limit_magnitude bigint)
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
  SELECT coalesce(sum(x.magnitude), 0)::bigint INTO v_used FROM public.exposure_entry x WHERE x.tenant_id = v_tenant AND x.unit = v_entry.unit
      AND NOT EXISTS (SELECT 1 FROM public.exposure_release r WHERE r.tenant_id = x.tenant_id AND r.decision_id = x.decision_id);
  RETURN QUERY SELECT v_used, v_limit;
END $$;
REVOKE ALL ON FUNCTION public.exposure_record_late(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.exposure_record_late(text) TO trust_rw;
