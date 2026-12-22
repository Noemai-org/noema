-- 0081: the mode setting a grant is bound to (TRU-21, P1; REQ-TRU-017, REQ-EXE-008; INV-03, INV-12, INV-17; SoT v1.18 §39 "Mode config is versioned data. Its version is bound into authorisation and revalidated at
-- dispatch"). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0081 is in the modes block (0080 to 0089).
--
-- grant_mode_binding: one row for each grant issued under a mode setting, written by Trust in the same transaction as the grant (and so with its GRANT_ISSUED event): the capability, the config_version
-- of capability_mode_config the grant was issued under, and the effective mode then. The foreign key to capability_mode_config makes a forged version impossible: a binding names a version that exists,
-- of the same tenant, capability and segment. Execution reads it at dispatch and compares it with the setting now (execution/modegate); a grant with no binding is refused there, so a grant issued
-- before this table existed does not dispatch and goes back to Trust.
--
-- The row is never updated, deleted or truncated. Only Trust inserts (trust_rw, its own tenant); Trust and Execution read their own tenant's rows.

CREATE TABLE grant_mode_binding (
  tenant_id       text NOT NULL REFERENCES tenant (tenant_id),
  grant_id        text NOT NULL REFERENCES decision_grant (grant_id),
  capability_id   text NOT NULL,
  segment         text NOT NULL,
  config_version  bigint NOT NULL,
  effective_mode  text NOT NULL CHECK (effective_mode IN ('ASSISTED', 'GOVERNED')),
  bound_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT grant_mode_binding_pkey PRIMARY KEY (tenant_id, grant_id),
  CONSTRAINT grant_mode_binding_config_fkey FOREIGN KEY (tenant_id, capability_id, segment, config_version)
    REFERENCES capability_mode_config (tenant_id, capability_id, segment, config_version)
);
-- the query path of a revalidation after a downgrade: the grants bound to one version of one capability
CREATE INDEX grant_mode_binding_config_idx ON grant_mode_binding (tenant_id, capability_id, segment, config_version);

CREATE TRIGGER grant_mode_binding_immutable BEFORE UPDATE OR DELETE ON grant_mode_binding FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER grant_mode_binding_no_truncate BEFORE TRUNCATE ON grant_mode_binding FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON grant_mode_binding FROM PUBLIC;
GRANT SELECT, INSERT ON grant_mode_binding TO trust_rw;
GRANT SELECT ON grant_mode_binding TO execution_rw;

ALTER TABLE grant_mode_binding ENABLE ROW LEVEL SECURITY;
CREATE POLICY grant_mode_binding_read ON grant_mode_binding FOR SELECT TO trust_rw, execution_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY grant_mode_binding_write ON grant_mode_binding FOR INSERT TO trust_rw WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE grant_mode_binding FORCE ROW LEVEL SECURITY;
