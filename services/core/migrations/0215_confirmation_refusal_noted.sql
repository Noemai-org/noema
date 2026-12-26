-- 0215 (renumbered from the placeholder 0101, A2237): the once-only mark of a refused confirmation answer (TRU-24, A1789; REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12, INV-25). Forward-only: never edited after merge. Number 0101 is in the "everything else"
-- block (0100 and up); the later pull request to merge renumbers (A34), and `Migrate` accepts a gap.
--
-- confirmation_refusal_noted: one row for each (request, principal) whose refused answer the route has recorded as a SECURITY_EVENT CONFIRMATION_REFUSED. A refusal that is attributable to a verified
-- principal (a self-approval, an ineligible approver, an approver not in force) is recorded at most once for each principal and request, not once for each attempt: the route inserts the row and appends the
-- event in one transaction, and a second attempt finds the row and appends nothing. Insert-only, like the Record. Written and read by Trust's own login, bound to its tenant (the guard trigger and the
-- policies of 0032), as confirmation_expiry is.

CREATE TABLE confirmation_refusal_noted (
  tenant_id               text NOT NULL REFERENCES tenant (tenant_id),
  confirmation_request_id text NOT NULL CHECK (confirmation_request_id ~ '^cfr_[0-9A-Za-z]{2,32}$'),
  principal_id            text NOT NULL CHECK (principal_id ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),   -- the one principal id format (platform/principalid, migrations 0100 and 0102): the Record's actor id grammar
  noted_at                timestamptz NOT NULL DEFAULT now(),
  -- the primary key is the one index of the one query path and enforces the once
  CONSTRAINT confirmation_refusal_noted_pkey PRIMARY KEY (tenant_id, confirmation_request_id, principal_id)
);

CREATE TRIGGER confirmation_refusal_noted_immutable BEFORE UPDATE OR DELETE ON confirmation_refusal_noted FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER confirmation_refusal_noted_no_truncate BEFORE TRUNCATE ON confirmation_refusal_noted FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER confirmation_refusal_noted_tenant_guard BEFORE INSERT ON confirmation_refusal_noted FOR EACH ROW EXECUTE FUNCTION confirmation_tenant_guard();

REVOKE ALL ON confirmation_refusal_noted FROM PUBLIC;
GRANT SELECT, INSERT ON confirmation_refusal_noted TO trust_rw;

ALTER TABLE confirmation_refusal_noted ENABLE ROW LEVEL SECURITY;
CREATE POLICY confirmation_refusal_noted_read ON confirmation_refusal_noted FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY confirmation_refusal_noted_write ON confirmation_refusal_noted FOR INSERT TO trust_rw WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE confirmation_refusal_noted FORCE ROW LEVEL SECURITY;
