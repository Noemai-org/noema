-- 0050: the connector qualification store (A865 migration ledger; REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-33, INV-34; A864, A884).
-- Forward-only: this file is never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- What it holds: the signed connector qualification records (connector-qualification-record.v1) of a tenant's connectors, one row for each (tenant, connector, command, qualified_at). The tier gate
-- (services/core/execution/connector) reads the latest row for a command; the caller verifies the signature before it reads the tier (A953). A new qualification is a new row: nothing here is
-- edited or deleted. No power login writes it: the records are loaded by the migrating role, so a power cannot raise its own connector's tier (INV-33).

CREATE TABLE connector_qualification (
  tenant_id    text NOT NULL REFERENCES tenant (tenant_id),
  connector_id text NOT NULL CHECK (connector_id ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$'),
  command      text NOT NULL CHECK (command ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$'),
  tier         text NOT NULL CHECK (tier IN ('A', 'B', 'C')),
  qualified_at timestamptz NOT NULL,
  valid_until  timestamptz NOT NULL,
  json         jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, connector_id, command, qualified_at),
  CONSTRAINT connector_qualification_window CHECK (valid_until > qualified_at)
);
CREATE INDEX connector_qualification_latest_idx ON connector_qualification (tenant_id, connector_id, command, qualified_at DESC);

CREATE TRIGGER connector_qualification_immutable BEFORE UPDATE OR DELETE ON connector_qualification FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER connector_qualification_no_truncate BEFORE TRUNCATE ON connector_qualification FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON connector_qualification FROM PUBLIC;
GRANT SELECT ON connector_qualification TO execution_rw, trust_rw;   -- the tier gate and Trust read it; no power writes it

ALTER TABLE connector_qualification ENABLE ROW LEVEL SECURITY;
CREATE POLICY connector_qualification_read ON connector_qualification FOR SELECT TO execution_rw, trust_rw USING (tenant_id = decision_login_tenant());
ALTER TABLE connector_qualification FORCE ROW LEVEL SECURITY;
