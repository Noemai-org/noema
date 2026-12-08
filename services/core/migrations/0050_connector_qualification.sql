-- 0050: the connector qualification store (A865 migration ledger; REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-33, INV-34; A864, A884, A1024).
-- Forward-only: this file is never edited after merge (it is unmerged, so it is edited in place until then). No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- What it holds: the signed connector qualification records (connector-qualification-record.v1) of a tenant's connectors, one row for each (tenant, connector, command, qualified_at). The tier gate
-- (services/core/execution/connector) reads the latest row for a command and verifies the signature before it reads the tier (connector.FromSigned, A953, A1024). A new qualification is a new row:
-- nothing here is edited or deleted.
--
-- A1024 (SR's hold on noema#1166): the table stores the signed record BYTES (`record`, the RFC 8785 form the ops/admin signer seals) and their hash (`record_sha256`, 'sha256:' and the hex SHA-256 of
-- the bytes). The columns connector_id, command, tier, qualified_at and valid_until are DERIVED from those bytes, and a trigger checks each against its member on every insert, so a row cannot claim
-- tier A over a record that says C, nor another connector, command or window; the hash must be the SHA-256 of the bytes. The trigger binds every inserter, the table's owner and a superuser included.
-- The database holds no key: the signature is verified by the caller before it reads the tier.
--
-- Who writes it: connector_qualification_provision(record), a SECURITY DEFINER function owned by record_append, callable by record_emitter and refused inside for any login that is not a tenant's
-- admin emitter login (migration 0042, the ops process's own database identity, A699). The tenant is the login's (admin_login_tenant()), never an argument. No login holds INSERT on the table;
-- the INSERT policy admits record_append for the admin login's own tenant only, so no other path inserts, and the migrating role (not a superuser, A920) does not need to.

CREATE TABLE connector_qualification (
  tenant_id     text NOT NULL REFERENCES tenant (tenant_id),
  connector_id  text NOT NULL CHECK (connector_id ~ '^[a-z][a-z0-9_-]{1,63}$'),
  command       text NOT NULL CHECK (command ~ '^[a-z][a-z0-9_.]{1,63}$'),
  tier          text NOT NULL CHECK (tier IN ('A', 'B', 'C')),
  qualified_at  timestamptz NOT NULL,
  valid_until   timestamptz NOT NULL,
  record        bytea NOT NULL CHECK (octet_length(record) BETWEEN 2 AND 65536),
  record_sha256 text NOT NULL CHECK (record_sha256 ~ '^sha256:[0-9a-f]{64}$'),
  created_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, connector_id, command, qualified_at),
  CONSTRAINT connector_qualification_window CHECK (valid_until > qualified_at)
);
CREATE INDEX connector_qualification_latest_idx ON connector_qualification (tenant_id, connector_id, command, qualified_at DESC);

-- Each column equals its member of the stored bytes, and the hash is the hash of the bytes. SECURITY INVOKER and reads NEW only. A timestamp member must be the contract's RFC 3339 UTC form.
CREATE FUNCTION public.connector_qualification_bound() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE v jsonb;
BEGIN
  IF NEW.record_sha256 IS DISTINCT FROM 'sha256:' || encode(sha256(NEW.record), 'hex') THEN
    RAISE EXCEPTION 'connector qualification: record_sha256 is not the SHA-256 of the stored record' USING ERRCODE = 'check_violation';
  END IF;
  BEGIN
    v := convert_from(NEW.record, 'UTF8')::jsonb;
  EXCEPTION WHEN character_not_in_repertoire OR invalid_text_representation OR untranslatable_character THEN
    RAISE EXCEPTION 'connector qualification: the stored record is not a JSON document' USING ERRCODE = 'check_violation';
  END;
  IF jsonb_typeof(v) IS DISTINCT FROM 'object' THEN
    RAISE EXCEPTION 'connector qualification: the stored record is not a JSON object' USING ERRCODE = 'check_violation';
  END IF;
  IF v->>'connector_id' IS DISTINCT FROM NEW.connector_id THEN
    RAISE EXCEPTION 'connector qualification: connector_id is not the record''s' USING ERRCODE = 'check_violation';
  END IF;
  IF v->>'command' IS DISTINCT FROM NEW.command THEN
    RAISE EXCEPTION 'connector qualification: command is not the record''s' USING ERRCODE = 'check_violation';
  END IF;
  IF v->>'tier' IS DISTINCT FROM NEW.tier THEN
    RAISE EXCEPTION 'connector qualification: tier is not the record''s' USING ERRCODE = 'check_violation';
  END IF;
  IF v->>'qualified_at' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$'
     OR (v->>'qualified_at')::timestamptz IS DISTINCT FROM NEW.qualified_at THEN
    RAISE EXCEPTION 'connector qualification: qualified_at is not the record''s' USING ERRCODE = 'check_violation';
  END IF;
  IF v->>'valid_until' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$'
     OR (v->>'valid_until')::timestamptz IS DISTINCT FROM NEW.valid_until THEN
    RAISE EXCEPTION 'connector qualification: valid_until is not the record''s' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.connector_qualification_bound() FROM PUBLIC;

CREATE TRIGGER connector_qualification_bound BEFORE INSERT ON connector_qualification FOR EACH ROW EXECUTE FUNCTION public.connector_qualification_bound();
CREATE TRIGGER connector_qualification_immutable BEFORE UPDATE OR DELETE ON connector_qualification FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER connector_qualification_no_truncate BEFORE TRUNCATE ON connector_qualification FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON connector_qualification FROM PUBLIC;
GRANT SELECT ON connector_qualification TO execution_rw, trust_rw;   -- the tier gate and Trust read it
GRANT INSERT ON connector_qualification TO record_append;            -- the owner of the one writer below; the policy admits it for an admin emitter login's own tenant only

ALTER TABLE connector_qualification ENABLE ROW LEVEL SECURITY;
CREATE POLICY connector_qualification_read ON connector_qualification FOR SELECT TO execution_rw, trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY connector_qualification_provision ON connector_qualification FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
ALTER TABLE connector_qualification FORCE ROW LEVEL SECURITY;

-- record_append becomes the owner of the one writer, which needs CREATE on the schema while the owner is changed (the pattern of 0042, 0047 and 0061: granted here, revoked at the end).
GRANT CREATE ON SCHEMA public TO record_append;

-- The one way in. The columns are taken from the bytes; the trigger above checks them again, so the function cannot disagree with the table. A login that is not a tenant's admin emitter login is
-- refused (42501), as in kill_switch_apply_t (0042).
CREATE FUNCTION public.connector_qualification_provision(p_record bytea) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v jsonb;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'connector qualification: this login is not a tenant''s admin emitter login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_record IS NULL THEN
    RAISE EXCEPTION 'connector qualification: the record is needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  v := convert_from(p_record, 'UTF8')::jsonb;
  INSERT INTO public.connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256)
  VALUES (v_tenant, v->>'connector_id', v->>'command', v->>'tier', (v->>'qualified_at')::timestamptz, (v->>'valid_until')::timestamptz, p_record, 'sha256:' || encode(sha256(p_record), 'hex'));
END $$;
ALTER FUNCTION public.connector_qualification_provision(bytea) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.connector_qualification_provision(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.connector_qualification_provision(bytea) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
