-- 0229 (SEC-21-1b; renumbered at merge from 0218 and then 0220 (A2304): main holds 0217 and 0218 and noema#1881 holds 0219; the later pull request to merge renumbers, A2237): the signature Trust puts on a confirmation request (A2276; SoT §47.4, F-5;
-- REQ-SEC-005, REQ-TRU-008, REQ-TRU-009; INV-03, INV-12; Tier 1: migration). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- confirmation_request gains two columns: signature (Ed25519, 128 lower-case hex characters) and sig_key_id (the key that made it). Trust writes them with the row, in the one INSERT of the CONFIRM
-- (the row is immutable, 0032: nothing can add a signature afterwards), over the request's body: tenant, request id, binding hash, approval packet hash, capability, approver requirement and the
-- expiry (trust/grants.ConfirmationRequestBody). The key ID is stored so that a signature is verified by the key that made it, and still verifies after a rotation while that key is active.
--
-- Both columns are nullable, and the two are both set or both null. A row that is written before this migration, or by anything that is not Trust's writer, has neither; the answer and the grant path
-- treat that as no signature and refuse it (A2276). The database cannot check an Ed25519 signature for this table, so it checks the form; the verification is Trust's code and the Record holds the refusal.
-- trust_rw already holds INSERT on the table; no grant changes. The form of the key ID is the loosest one the key directory accepts, so no key naming rule is held here.

ALTER TABLE confirmation_request ADD COLUMN signature text, ADD COLUMN sig_key_id text;

ALTER TABLE confirmation_request ADD CONSTRAINT confirmation_request_signature_whole CHECK ((signature IS NULL) = (sig_key_id IS NULL));
ALTER TABLE confirmation_request ADD CONSTRAINT confirmation_request_signature_form CHECK (signature IS NULL OR (signature ~ '^[0-9a-f]{128}$' AND sig_key_id ~ '^[A-Za-z0-9_.:-]{1,128}$'));
