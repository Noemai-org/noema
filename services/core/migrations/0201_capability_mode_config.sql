-- 0201 (renumbered from the placeholder 0080, A2237): the mode config of a capability (TRU-21, P1; REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12, INV-17; SoT v1.18 §39, PLAT-FR-18, BD-17). Forward-only: never edited after merge. No CREATE ROLE here
-- (TestNoMigrationAfter0001CreatesARole). Number 0080 is the block the Integration Owner gave the modes slice (0080 to 0089); the later pull request to merge renumbers (A34), and `Migrate` accepts a gap.
--
-- capability_mode_config: one row for each version of the setting of one capability of one tenant: `read_enabled` and `write_mode`, the segment and an optional time window. Versioned data, never
-- code: a change is a new row with the next config_version, and no row is edited, deleted or truncated by any role (the trigger below, as for policy_publication in 0015). A capability with no row is
-- inactive: nothing in this migration, and nothing that loads a pack, creates a row.
--
-- Who writes it: capability_mode_apply_t(), a SECURITY DEFINER function owned by record_append, callable by record_emitter and refused inside for any login that is not a tenant's admin emitter login
-- (migration 0042, the ops process's own database identity, A699). The tenant is the login's (admin_login_tenant()), never an argument. It runs in the same transaction as the Record event that says
-- who changed what (EC-E16), so a setting never exists without its event. No login holds INSERT; the INSERT policy admits record_append for the admin login's own tenant only.
-- capability_mode_lock_t() takes the per-capability lock and returns the current version, so two operators cannot both pass the version check.
-- Who reads it: Trust (trust_rw) at grant issuance and Execution (execution_rw) at dispatch, each only the tenant of its own login (decision_login_tenant(), as connector_qualification in 0050).
--
-- The database holds the shape and the version chain. It cannot hold the rule that GOVERNED on a real tenant needs the committed capability evidence record (the only route): that evidence is committed data
-- outside this database, so the rule is made in trust/modes.Decide, in the one transaction that writes the row.

CREATE TABLE capability_mode_config (
  tenant_id      text NOT NULL REFERENCES tenant (tenant_id),
  capability_id  text NOT NULL CHECK (capability_id ~ '^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$'),
  segment        text NOT NULL CHECK (segment ~ '^([a-z][a-z0-9_]{0,31})?$'),
  config_version bigint NOT NULL CHECK (config_version >= 1),
  read_enabled   boolean NOT NULL,
  write_mode     text NOT NULL CHECK (write_mode IN ('OFF', 'SHADOW', 'ASSISTED', 'GOVERNED')),
  not_before     timestamptz,
  not_after      timestamptz,
  changed_by     text NOT NULL CHECK (changed_by ~ '^operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),
  changed_at     timestamptz NOT NULL,
  -- the primary key is the one index of the one query path (the latest version of a capability: ORDER BY config_version DESC LIMIT 1)
  CONSTRAINT capability_mode_config_pkey PRIMARY KEY (tenant_id, capability_id, segment, config_version),
  CONSTRAINT capability_mode_config_write_needs_read CHECK (write_mode = 'OFF' OR read_enabled),
  CONSTRAINT capability_mode_config_window CHECK (not_before IS NULL OR not_after IS NULL OR not_after > not_before),
  -- no setting is kept for a segment until the segment of an action can be told (status/TRU-21.md, OPEN); a later migration drops this check with the code that honours a segment
  CONSTRAINT capability_mode_config_default_segment_only CHECK (segment = '')
);

-- A version is exactly one more than the highest of its (tenant, capability, segment), or 1. SECURITY INVOKER: it reads the table as the inserting role, which the policy below lets read its own tenant.
CREATE FUNCTION public.capability_mode_config_chain() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE top bigint;
BEGIN
  SELECT max(c.config_version) INTO top FROM public.capability_mode_config c WHERE c.tenant_id = NEW.tenant_id AND c.capability_id = NEW.capability_id AND c.segment = NEW.segment;
  IF NEW.config_version IS DISTINCT FROM COALESCE(top, 0) + 1 THEN
    RAISE EXCEPTION 'mode config: the version is not the next one' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.capability_mode_config_chain() FROM PUBLIC;
CREATE TRIGGER capability_mode_config_chain BEFORE INSERT ON capability_mode_config FOR EACH ROW EXECUTE FUNCTION public.capability_mode_config_chain();

-- Insert-only, like the Record: a version is never edited, deleted or truncated, by any role.
CREATE TRIGGER capability_mode_config_immutable BEFORE UPDATE OR DELETE ON capability_mode_config FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER capability_mode_config_no_truncate BEFORE TRUNCATE ON capability_mode_config FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON capability_mode_config FROM PUBLIC;
GRANT SELECT ON capability_mode_config TO execution_rw, trust_rw;   -- the dispatch and grant issuance read it
GRANT SELECT, INSERT ON capability_mode_config TO record_append;    -- the owner of the two functions below; the policies admit it for an admin emitter login's own tenant only

ALTER TABLE capability_mode_config ENABLE ROW LEVEL SECURITY;
CREATE POLICY capability_mode_config_read ON capability_mode_config FOR SELECT TO execution_rw, trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY capability_mode_config_control_plane_read ON capability_mode_config FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY capability_mode_config_control_plane_write ON capability_mode_config FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
ALTER TABLE capability_mode_config FORCE ROW LEVEL SECURITY;

-- record_append becomes the owner of the two functions, which needs CREATE on the schema while the owner is changed (the pattern of 0042 and 0050: granted here, revoked at the end).
GRANT CREATE ON SCHEMA public TO record_append;

-- The lock and the read: serialises the changes of one (tenant, capability, segment) and returns its current version, or no row. The tenant is the login's. A login that is not a tenant's admin emitter
-- login is refused (42501).
CREATE FUNCTION public.capability_mode_lock_t(p_capability text, p_segment text)
RETURNS TABLE (o_version bigint, o_read_enabled boolean, o_write_mode text, o_not_before timestamptz, o_not_after timestamptz, o_changed_by text, o_changed_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('mode-config:' || v_tenant || '/' || p_capability || '/' || p_segment, 0));
  RETURN QUERY SELECT c.config_version, c.read_enabled, c.write_mode, c.not_before, c.not_after, c.changed_by, c.changed_at
    FROM public.capability_mode_config c WHERE c.tenant_id = v_tenant AND c.capability_id = p_capability AND c.segment = p_segment ORDER BY c.config_version DESC LIMIT 1;
END $$;
ALTER FUNCTION public.capability_mode_lock_t(text, text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_lock_t(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_lock_t(text, text) TO record_emitter;

-- The one way in. p_prior is the version the caller read under the lock (0 for none); a different current version means the caller did not hold the lock, and the call is refused (40001) rather than written.
CREATE FUNCTION public.capability_mode_apply_t(p_capability text, p_segment text, p_prior bigint, p_read_enabled boolean, p_write_mode text, p_not_before timestamptz, p_not_after timestamptz,
                                              p_changed_by text, p_changed_at timestamptz) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_top bigint;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_prior IS NULL OR p_read_enabled IS NULL OR p_changed_at IS NULL THEN
    RAISE EXCEPTION 'mode config: the prior version, the read flag and the time are needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  SELECT COALESCE(max(c.config_version), 0) INTO v_top FROM public.capability_mode_config c WHERE c.tenant_id = v_tenant AND c.capability_id = p_capability AND c.segment = p_segment;
  IF v_top <> p_prior THEN
    RAISE EXCEPTION 'mode config: the setting changed since it was read' USING ERRCODE = 'serialization_failure';
  END IF;
  INSERT INTO public.capability_mode_config (tenant_id, capability_id, segment, config_version, read_enabled, write_mode, not_before, not_after, changed_by, changed_at)
  VALUES (v_tenant, p_capability, p_segment, p_prior + 1, p_read_enabled, p_write_mode, p_not_before, p_not_after, p_changed_by, p_changed_at);
  RETURN p_prior + 1;
END $$;
ALTER FUNCTION public.capability_mode_apply_t(text, text, bigint, boolean, text, timestamptz, timestamptz, text, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_apply_t(text, text, bigint, boolean, text, timestamptz, timestamptz, text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_apply_t(text, text, bigint, boolean, text, timestamptz, timestamptz, text, timestamptz) TO record_emitter;

-- The tenant's kill switch, as the control plane reads it (the admin login holds no privilege on the tenant table; the policy tenant_control_plane_read of 0042 admits record_append for this login's tenant).
-- A raise is refused while it is on (docs/design/operator-role.md, section 5). Read in the transaction that writes the change.
CREATE FUNCTION public.capability_mode_kill_switch_t() RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_on boolean;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'mode config: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT t.kill_switch INTO v_on FROM public.tenant t WHERE t.tenant_id = v_tenant;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'mode config: the tenant has no row' USING ERRCODE = 'no_data_found';
  END IF;
  RETURN v_on;
END $$;
ALTER FUNCTION public.capability_mode_kill_switch_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.capability_mode_kill_switch_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_kill_switch_t() TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
