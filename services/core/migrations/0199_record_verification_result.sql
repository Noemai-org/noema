-- 0199_record_verification_result.sql (REC-07; REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-12, INV-21; Tier 1: migration).
-- PLACEHOLDER NUMBER: A2008 (migrations take the next free number at merge time). The file is renumbered, and nothing else in it changes, when the pull request merges.
--
-- What it keeps. One row per tenant per run of the verifier: when it ran (the verifier's clock), what the chain check found, what the anchor check found, and the newest anchor that matched the live chain.
-- It is the stored verification result the console's `health.record_verification` and `health.anchoring` were waiting for (docs/design/console-metrics.md), and the one source of the anchoring status
-- (record/anchorstatus) that Trust's key-and-anchoring check and the console read. A result says what was seen at a time; it never says "current": that is decided on read, against a tolerance that is a
-- required setting with no default.
--
-- Who writes. The verification login (record_verify, REC-05) alone, INSERT only, for any tenant (it verifies every tenant). It cannot change or remove a row: the triggers of 0001 refuse update, delete and
-- truncate for everyone, and the role holds no such privilege. Who reads. record_verify (every tenant) and a tenant's trust login (its own rows, bound to the login's tenant, INV-12). No other role has any
-- privilege on the table. Row security is forced.
--
-- The table is append-only so that a run that found a problem cannot be overwritten by a later run that did not look: the newest row (by id, the insertion order) is the current result, and the older rows
-- are the history. The ordering is by id, not by the stamp: a verifier whose clock jumped back still has its newest run last.

CREATE TABLE record_verification_result (
  id                bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tenant_id         text        NOT NULL REFERENCES tenant (tenant_id),
  verified_at       timestamptz NOT NULL,
  chain_outcome     text        NOT NULL CHECK (chain_outcome IN ('OK', 'BREAK', 'ERROR')),
  events_checked    bigint      NOT NULL CHECK (events_checked >= 0),
  anchor_outcome    text        NOT NULL CHECK (anchor_outcome IN ('NOT_CHECKED', 'OK', 'NO_ANCHORS', 'FINDINGS', 'ERROR')),
  anchors_checked   integer     NOT NULL CHECK (anchors_checked >= 0),
  anchor_findings   integer     NOT NULL CHECK (anchor_findings >= 0),
  newest_anchor_seq bigint      CHECK (newest_anchor_seq >= 1),
  newest_anchor_at  timestamptz,
  -- the newest anchor is named by both its sequence and its stamp, or by neither
  CONSTRAINT record_verification_result_newest_pair CHECK ((newest_anchor_seq IS NULL) = (newest_anchor_at IS NULL)),
  -- an outcome says what the counts must be: OK read at least one anchor and found no finding; NO_ANCHORS read none; FINDINGS found at least one; NOT_CHECKED and ERROR read and found nothing
  CONSTRAINT record_verification_result_anchor_counts CHECK (
    CASE anchor_outcome
      WHEN 'OK'         THEN anchors_checked >= 1 AND anchor_findings = 0
      WHEN 'FINDINGS'   THEN anchors_checked >= 1 AND anchor_findings >= 1
      ELSE anchors_checked = 0 AND anchor_findings = 0 AND newest_anchor_seq IS NULL
    END)
);
CREATE INDEX record_verification_result_tenant_newest ON record_verification_result (tenant_id, id DESC);

CREATE TRIGGER record_verification_result_no_update BEFORE UPDATE ON record_verification_result FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER record_verification_result_no_delete BEFORE DELETE ON record_verification_result FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER record_verification_result_no_truncate BEFORE TRUNCATE ON record_verification_result FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON record_verification_result FROM PUBLIC;
GRANT SELECT, INSERT ON record_verification_result TO record_verify;
GRANT SELECT ON record_verification_result TO trust_rw;

ALTER TABLE record_verification_result ENABLE ROW LEVEL SECURITY;
CREATE POLICY record_verification_result_verify_read ON record_verification_result FOR SELECT TO record_verify USING (true);
CREATE POLICY record_verification_result_verify_append ON record_verification_result FOR INSERT TO record_verify WITH CHECK (true);
CREATE POLICY record_verification_result_trust_read ON record_verification_result FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
ALTER TABLE record_verification_result FORCE ROW LEVEL SECURITY;
