-- 0202 (renumbered from the placeholder 0081, A2237): the mode setting a grant is bound to (TRU-21, P1; REQ-TRU-017, REQ-EXE-008; INV-03, INV-12, INV-17; SoT v1.18 §39 "Mode config is versioned data. Its version is bound into authorisation and revalidated at
-- dispatch"). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0081 is in the modes block (0080 to 0089).
--
-- grant_mode_binding: one row for each grant issued under a mode setting, written by Trust in the same transaction as the grant (and so with its GRANT_ISSUED event): the capability, the config_version
-- of capability_mode_config the grant was issued under, and the effective mode then. The foreign key to capability_mode_config makes a forged version impossible: a binding names a version that exists,
-- of the same tenant, capability and segment. Execution reads it at dispatch and compares it with the setting now (execution/modegate); a grant with no binding is refused there, so a grant issued
-- before this table existed does not dispatch and goes back to Trust.
--
-- TRU-25 (A1836, 23 Dec): the key and every reference are on the pair (tenant_id, grant_id), never on grant_id alone. decision_grant gains the unique key the pair needs (grant_id stays its primary key; the
-- constraint adds no write path and changes no row), and the binding's foreign key to it is the pair. With grant_id alone a tenant's login could store a binding row of its own tenant that names another
-- tenant's grant, because a foreign-key check reads the referenced table outside row security.
--
-- The row is never updated, deleted or truncated. Only Trust inserts (trust_rw, its own tenant); Trust and Execution read their own tenant's rows.

ALTER TABLE decision_grant ADD CONSTRAINT decision_grant_tenant_grant_key UNIQUE (tenant_id, grant_id);

CREATE TABLE grant_mode_binding (
  tenant_id       text NOT NULL,
  grant_id        text NOT NULL,
  capability_id   text NOT NULL,
  segment         text NOT NULL,
  config_version  bigint NOT NULL,
  effective_mode  text NOT NULL CHECK (effective_mode IN ('ASSISTED', 'GOVERNED')),
  bound_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT grant_mode_binding_pkey PRIMARY KEY (tenant_id, grant_id),
  CONSTRAINT grant_mode_binding_grant_fkey FOREIGN KEY (tenant_id, grant_id) REFERENCES decision_grant (tenant_id, grant_id),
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
