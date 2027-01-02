-- 0239_record_verification_result_voided.sql (REC-07; REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-12, INV-21; the Founder's ruling of 28 Dec 2026; Tier 1: migration).
-- The number is a claim, not a reservation (A2304, A2355): main's highest is 0229 and open pull requests claim 0230 to 0238, so this takes the next one above them; the first to merge keeps its number and the later
-- one renumbers. 0199 and 0228 are not edited (a merged migration never is).
--
-- What it changes. One column on the stored verification result: `anchor_voided`, how many findings of the run a verified correction voided. A correction (REC-07, A2241) does not delete the wrong anchor from the
-- write-once store, and the Record does not forget that it was found: the verifier now keeps a voided finding as a marker (record/verify, AnchorReport.Voided) instead of dropping it from the report. This is the
-- place where a run stores that marker, so the status and the console can say "a wrong anchor was found and corrected" and not only "no findings".
--
-- Where it sits in the counts. A voided anchor was read, so it is among `anchors_checked`; it was voided, so it is not among `anchor_findings` and does not halt the tenant. The count is therefore bounded by
-- the anchors read, and 0199 already makes NOT_CHECKED, NO_ANCHORS and ERROR read none, so those void nothing. The default is none, so every row written before this migration reads
-- as it did.
--
-- Nothing is deleted and nothing is unmarked. The table stays append-only for everyone (the triggers of 0199 refuse update, delete and truncate, the administrator included); a voided finding is a row's own
-- count and no login can lower it or remove the row. No role, grant or policy changes: the writer's one privilege is still INSERT on the table (0228), which covers the new column; the verifier and a
-- tenant's trust login still only read.

ALTER TABLE record_verification_result ADD COLUMN anchor_voided integer NOT NULL DEFAULT 0 CHECK (anchor_voided >= 0);
ALTER TABLE record_verification_result ADD CONSTRAINT record_verification_result_voided_part CHECK (anchor_voided <= anchors_checked);
