-- 0070: the outcome login reads the subject reference stored with an admitted intent (ruling A1260 of the Architect, 13 Dec 2026, interim, relayed; A783, A785; REQ-VER-001, REQ-SEC-004;
-- INV-04, INV-12, INV-21). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- Why. The verification request binds the pack's subject variable from the SUBJECT source: the intent's resolved subject reference `<vertical>.<kind>:<id>` (A783, A785), read from the row the
-- decision was made on. 0048 granted `outcome_rw` four columns of `admitted_intent` and left the subject reference out, so the reader could not fill `request.Facts.Subject` and every
-- SUBJECT binding was refused. The column is stored with the intent since A1259 (UND-04) and the table is insert-only, so reading it keeps the request a pure function of rows that are never edited.
--
-- What it does. `outcome_rw` gets SELECT on that one column. It does not get the document or the correlation id, and no write of any kind. The row policy `admitted_intent_read` (widened to the
-- outcome login by 0048) is unchanged: a login sees only its own tenant's rows (INV-12). No new table, role, function or index.

GRANT SELECT (subject_ref) ON admitted_intent TO outcome_rw;
