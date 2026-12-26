-- 0200 (renumbered from the placeholder 0077, A2237): the approval token's once-only id on the confirmation answer (TRU-15; ruling A1774, A832; PERD REQ-TRU-009, REQ-SEC-004; SoT INV-25, INV-11, INV-12). Forward-only: never edited after
-- merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The number is a claim (0074 to 0076 are claimed elsewhere); the later PR to merge renumbers (A34).
--
-- confirmation_answer.approval_jti: the `jti` of the approval token that earned an ACCEPT (trust/approval). NULL for a DECLINE and for an ACCEPT answered where no approval gate is composed. The
-- unique key (tenant_id, approval_jti) is what makes a token single-use: the same token on another request is refused here, not only in code. Postgres treats NULLs as distinct, so answers with no
-- token never collide. The column is written by the same INSERT as the answer (trust_rw already holds INSERT on the table); the table's immutability triggers (0032) keep it from being changed
-- afterwards. The character set is the one of a token id the verifier accepts.

ALTER TABLE confirmation_answer ADD COLUMN approval_jti text CHECK (approval_jti IS NULL OR approval_jti ~ '^[A-Za-z0-9_.:@-]{1,128}$');

ALTER TABLE confirmation_answer ADD CONSTRAINT confirmation_answer_approval_jti_key UNIQUE (tenant_id, approval_jti);
