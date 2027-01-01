-- 0246: the UTC days on which a key-rotation alert reached the Record, kept in the database so that a restart does not repeat the day's alert (SEC-24; the Architect's rulings of 31 Dec 2026 item 26 and of 1 Jan 2027; REQ-AUD-001, REQ-SEC-004; INV-11, INV-21). Forward-only: never edited after merge.
-- Number: the next above the highest claimed (0245 is the receipt digest form, 0244 the held release); the first to merge keeps it, the later renumbers (A2237).
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- One row for each tenant, capability and UTC day on which a rotation that was due was alerted. The alert is written in the same transaction as this row, and the primary key refuses a second row for the
-- same day, so a process that starts afresh, or two processes at once, write one alert for the day and the later one writes nothing. The row names no key and no value: it is a day, a tenant and a capability.
-- Rows are never changed or deleted. Only Trust's login reaches the table, for its own tenant.

CREATE TABLE rotation_alert_day (
  tenant_id     text NOT NULL REFERENCES tenant (tenant_id),
  capability_id text NOT NULL CHECK (capability_id <> '' AND length(capability_id) <= 200),
  alert_day     date NOT NULL,
  CONSTRAINT rotation_alert_day_pkey PRIMARY KEY (tenant_id, capability_id, alert_day)
);

CREATE TRIGGER rotation_alert_day_no_update BEFORE UPDATE ON rotation_alert_day FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER rotation_alert_day_no_delete BEFORE DELETE ON rotation_alert_day FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER rotation_alert_day_no_truncate BEFORE TRUNCATE ON rotation_alert_day FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON rotation_alert_day FROM PUBLIC;
GRANT SELECT, INSERT ON rotation_alert_day TO trust_rw;

-- A write is bound to the tenant of the login that makes it (REQ-SEC-004, INV-11), as for the Decision Record: session_user is looked up in public.tenant_login, and a login of another power, or with no
-- mapping, or a row naming another tenant, is refused. A superuser is not bound (no runtime login is one).
CREATE FUNCTION rotation_alert_day_tenant_guard() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF (SELECT r.rolsuper FROM pg_catalog.pg_roles r WHERE r.rolname = session_user::text) THEN
    RETURN NEW;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.tenant_login l
                 WHERE l.login_role = session_user::text AND l.power = 'trust' AND l.tenant_id = NEW.tenant_id) THEN
    RAISE EXCEPTION 'rotation_alert_day: this login may not write for tenant %', NEW.tenant_id USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION rotation_alert_day_tenant_guard() FROM PUBLIC;
CREATE TRIGGER rotation_alert_day_tenant_guard BEFORE INSERT ON rotation_alert_day FOR EACH ROW EXECUTE FUNCTION rotation_alert_day_tenant_guard();

ALTER TABLE rotation_alert_day ENABLE ROW LEVEL SECURITY;
CREATE POLICY rotation_alert_day_read ON rotation_alert_day FOR SELECT TO trust_rw USING (tenant_id = public.decision_login_tenant());
CREATE POLICY rotation_alert_day_write ON rotation_alert_day FOR INSERT TO trust_rw WITH CHECK (tenant_id = public.decision_login_tenant());
ALTER TABLE rotation_alert_day FORCE ROW LEVEL SECURITY;
