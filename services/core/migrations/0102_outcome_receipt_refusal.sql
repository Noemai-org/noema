-- 0102_outcome_receipt_refusal.sql (OBS-06; Architect ruling A1790(a), interim, relayed; REQ-SEC-005, REQ-AUD-006, REQ-OBS-001, REQ-DATA-001; INV-04, INV-11, INV-12; AGENT-21; Tier 1: migration).
--
-- The memory of a refused stored receipt: one row per (tenant, receipt) for which Outcome has already raised SECURITY_EVENT SIGNATURE_INVALID because the stored receipt failed re-verification.
--
-- Why. The request source (outcome/request) refuses a receipt whose signature check says INVALID, with ErrReceiptNotVerified, before the verifier sees it, so the verifier never writes the event for it
-- (A1790(a)). Outcome therefore writes the event itself, and it must write it ONCE PER RECEIPT: the refusal is repeated on every redelivery of outcome.verify and on every recovery read, and one
-- event per attempt would flood the Record and inflate the count of noema_signature_invalid_total. The Record is append-only and Outcome's login cannot read it, so the memory is its own table: the
-- primary key makes the second insert of a receipt a conflict, which Outcome reads as "already raised", and the row is inserted in the same transaction as the event, so a failed append leaves no row.
--
-- What it does. One table, insert-only (the triggers of 0001 refuse update, delete and truncate), row security forced with the policy of effect_slot_finding (0049): a login sees and writes only its own
-- tenant's rows, through decision_login_tenant() (0012). `outcome_rw` alone holds SELECT and INSERT; no other power role holds any privilege on it. There is no foreign key to execution_receipt: the row
-- records that an alarm was raised for a receipt id, and a forged id must not be able to turn the refusal into a different error.
-- Not here: the event itself (outcome/store, one append in the same transaction), and the contract (SECURITY_EVENT and its kind SIGNATURE_INVALID are unchanged; the cause is a payload field).

CREATE TABLE outcome_receipt_refusal (
  tenant_id   text        NOT NULL REFERENCES tenant (tenant_id),
  receipt_id  text        NOT NULL CHECK (char_length(receipt_id) BETWEEN 1 AND 200),
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT outcome_receipt_refusal_key PRIMARY KEY (tenant_id, receipt_id)
);
CREATE TRIGGER outcome_receipt_refusal_no_update BEFORE UPDATE ON outcome_receipt_refusal FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER outcome_receipt_refusal_no_delete BEFORE DELETE ON outcome_receipt_refusal FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER outcome_receipt_refusal_no_truncate BEFORE TRUNCATE ON outcome_receipt_refusal FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON outcome_receipt_refusal FROM PUBLIC;
GRANT SELECT, INSERT ON outcome_receipt_refusal TO outcome_rw;

ALTER TABLE outcome_receipt_refusal ENABLE ROW LEVEL SECURITY;
CREATE POLICY outcome_receipt_refusal_own ON outcome_receipt_refusal FOR ALL TO outcome_rw
  USING (tenant_id = decision_login_tenant()) WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE outcome_receipt_refusal FORCE ROW LEVEL SECURITY;
