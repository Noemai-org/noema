-- 0091: where a tenant's handoffs go (TRU-25; REQ-TRU-017, REQ-TRU-010, REQ-SEC-004, REQ-AUD-001; INV-12, INV-30; A1855, A1867, A1900, DEC-2026-12-24-rulings-a1850-a1876). Forward-only: never edited after
-- merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0091 follows 0090 in this task's block; the later to merge renumbers (A34).
--
-- handoff_setting: one row for each version of the choice of a (tenant, capability); the empty capability is the tenant's default. Insert-only: a change is the next version. A row is made from the CONFIG_CHANGED
-- Record event that names it and says nothing the event does not say (handoff-setting-changed-payload.v1): a trigger compares every column with the event for every writer, so no choice exists without its Record.
-- It holds no address and no credential, and it names no channel product: the connector id and the channel reference are the tenant's own data (A1900).
--
-- Who writes it: the tenant's admin emitter login (0042) through the two functions below, in the transaction that appends the event. The tenant is the login's, never an argument (INV-12). Trust and Execution read
-- their own tenant's rows; no other power holds a privilege.

CREATE TABLE public.handoff_setting (
  tenant_id      text        NOT NULL REFERENCES public.tenant (tenant_id),
  capability_id  text        NOT NULL CHECK (capability_id ~ '^([a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+)?$' AND length(capability_id) <= 128),
  config_version bigint      NOT NULL CHECK (config_version >= 1),
  destination    text        NOT NULL CHECK (destination IN ('CONSOLE_ONLY', 'CONNECTOR')),
  connector_id   text        CHECK (connector_id ~ '^[a-z][a-z0-9_-]{1,63}$'),
  channel_ref    text        CHECK (channel_ref ~ '^[a-z][a-z0-9_-]{0,63}$'),
  label          text        NOT NULL CHECK (label ~ '^[A-Za-z0-9][A-Za-z0-9 .,()_-]{0,63}$'),
  changed_by     text        NOT NULL CHECK (changed_by ~ '^operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),
  changed_at     timestamptz NOT NULL,
  event_id       text        NOT NULL,
  -- the primary key is the one index of the one query path (the newest version of a capability)
  CONSTRAINT handoff_setting_pkey PRIMARY KEY (tenant_id, capability_id, config_version),
  CONSTRAINT handoff_setting_event_key UNIQUE (tenant_id, event_id),
  CONSTRAINT handoff_setting_connector_named CHECK ((destination = 'CONNECTOR') = (connector_id IS NOT NULL) AND (destination = 'CONNECTOR') = (channel_ref IS NOT NULL))
);

GRANT CREATE ON SCHEMA public TO record_append;

-- The row says what its event says, and is the next version. SECURITY DEFINER and owned by record_append, which reads the Record and the earlier versions of the login's tenant.
CREATE FUNCTION public.handoff_setting_bound() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_top bigint;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = NEW.tenant_id AND e.event_id = NEW.event_id AND e.event_type = 'CONFIG_CHANGED' AND e.written_by = 'admin'
                   AND e.actor = NEW.changed_by AND e.at = NEW.changed_at AND e.payload ->> 'config' = 'HANDOFF_SETTING' AND e.payload ->> 'capability_id' = NEW.capability_id
                   AND e.payload -> 'after' = jsonb_strip_nulls(jsonb_build_object('config_version', NEW.config_version, 'destination', NEW.destination, 'connector_id', NEW.connector_id,
                                                                                    'channel_ref', NEW.channel_ref, 'label', NEW.label))) THEN
    RAISE EXCEPTION 'handoff setting: a setting is stored only with its own CONFIG_CHANGED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT COALESCE(max(s.config_version), 0) INTO v_top FROM public.handoff_setting s WHERE s.tenant_id = NEW.tenant_id AND s.capability_id = NEW.capability_id;
  IF NEW.config_version <> v_top + 1 THEN
    RAISE EXCEPTION 'handoff setting: the version is not the next one' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.handoff_setting_bound() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_setting_bound() FROM PUBLIC;

CREATE TRIGGER handoff_setting_bound BEFORE INSERT ON public.handoff_setting FOR EACH ROW EXECUTE FUNCTION public.handoff_setting_bound();
CREATE TRIGGER handoff_setting_immutable BEFORE UPDATE OR DELETE ON public.handoff_setting FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER handoff_setting_no_truncate BEFORE TRUNCATE ON public.handoff_setting FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.handoff_setting ENABLE ALWAYS TRIGGER handoff_setting_bound;
ALTER TABLE public.handoff_setting ENABLE ALWAYS TRIGGER handoff_setting_immutable;
ALTER TABLE public.handoff_setting ENABLE ALWAYS TRIGGER handoff_setting_no_truncate;

REVOKE ALL ON public.handoff_setting FROM PUBLIC;
GRANT SELECT ON public.handoff_setting TO execution_rw, trust_rw;
GRANT SELECT, INSERT ON public.handoff_setting TO record_append;   -- the owner of the functions; the policies admit it for an admin emitter login's own tenant only
ALTER TABLE public.handoff_setting ENABLE ROW LEVEL SECURITY;
CREATE POLICY handoff_setting_read ON public.handoff_setting FOR SELECT TO execution_rw, trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY handoff_setting_control_plane_read ON public.handoff_setting FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY handoff_setting_control_plane_write ON public.handoff_setting FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
ALTER TABLE public.handoff_setting FORCE ROW LEVEL SECURITY;

-- The lock and the read: serialises the changes of one (tenant, capability) and returns the login's tenant and the current version, whose members are NULL when there is none. A login that is not a tenant's admin
-- emitter login is refused (42501). It writes nothing.
CREATE FUNCTION public.handoff_setting_lock_t(p_capability text)
RETURNS TABLE (o_tenant_id text, o_version bigint, o_destination text, o_connector_id text, o_channel_ref text, o_label text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff setting: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('handoff-setting:' || v_tenant || '/' || COALESCE(p_capability, ''), 0));
  RETURN QUERY SELECT v_tenant, s.config_version, s.destination, s.connector_id, s.channel_ref, s.label
    FROM (SELECT 1) one LEFT JOIN LATERAL (SELECT * FROM public.handoff_setting h WHERE h.tenant_id = v_tenant AND h.capability_id = p_capability ORDER BY h.config_version DESC LIMIT 1) s ON true;
END $$;
ALTER FUNCTION public.handoff_setting_lock_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_setting_lock_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_setting_lock_t(text) TO record_emitter;

-- The one way in: the row of the CONFIG_CHANGED event this transaction appended. Every column is the event's, never an argument. Returns when.
CREATE FUNCTION public.handoff_setting_apply_t(p_event_id text) RETURNS timestamptz
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); e record;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'handoff setting: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT r.actor, r.at, r.payload INTO e FROM public.record_event r WHERE r.tenant_id = v_tenant AND r.event_id = p_event_id AND r.event_type = 'CONFIG_CHANGED';
  IF NOT FOUND THEN
    RAISE EXCEPTION 'handoff setting: there is no such CONFIG_CHANGED Record event' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  INSERT INTO public.handoff_setting (tenant_id, capability_id, config_version, destination, connector_id, channel_ref, label, changed_by, changed_at, event_id)
  VALUES (v_tenant, e.payload ->> 'capability_id', (e.payload -> 'after' ->> 'config_version')::bigint, e.payload -> 'after' ->> 'destination', e.payload -> 'after' ->> 'connector_id',
          e.payload -> 'after' ->> 'channel_ref', e.payload -> 'after' ->> 'label', e.actor, e.at, p_event_id);
  RETURN e.at;
END $$;
ALTER FUNCTION public.handoff_setting_apply_t(text) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.handoff_setting_apply_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.handoff_setting_apply_t(text) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
