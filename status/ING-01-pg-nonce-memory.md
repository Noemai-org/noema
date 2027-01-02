# Session 2026-12-28 · ING-01 (release 2, nonce memory) · IO: SR and C1 on noema#1902

## Session summary
- What changed (PR noema#1902): merged `claude/ing-01-sig-profile` (the nonce-bound alignment of #1858); added `platform/db/agent_request_nonce_owner_test.go`. The migration SQL is unchanged (C1's read of `0219_agent_request_nonce.sql`, sha256 `9695090c5be7`, stands).
- SR non-blocking 4, the hand mutant `USING (true)`: `TestTheTableOwnerSeesAndWritesNoNonceRowThroughThePolicies` (REQ-SEC-004, INV-12) runs on a database the non-superuser migration login migrated, claims one pair for each of two tenants, and then reads and writes the table as that login (the owner, under forced row security, not the edge login): it must read 0 rows and a direct INSERT must fail. Hand mutants run here and restored: the SELECT policy as `USING (true)` (the owner read 2 rows: killed) and the INSERT policy as `WITH CHECK (true)` (the direct INSERT succeeded: killed). The test passes on the committed SQL, so it is a pin with no red commit.
- Not fixed here, and why:
  - C1 condition 2 and SR 4 (rows are never released; the retention sweep "recorded in the debt register"): the debt register is `docs/poc/execution/debt.md` in the `docs` repository, outside this pull request; it needs an entry with an owner and a task ID (AGENTS §7). Not written by IO; the owner of ING-01 release 2 (BO2) or the Steward adds it.
  - `key_id` and `nonce` are unbounded `text`: bounding them is a change to the migration's SQL after C1's read, and needs one more independent read (AGENTS §11). Not done; the Verifier bounds both to 22 to 128 (A2248) before any claim.
  - Number 0219 is also claimed by #1881 and #1882: the first to merge keeps it, the others renumber (A113, A2237, A2304); a renumber after C1's read needs no new read.
- Local: `go vet ./platform/db`, `gofmt -l`, the new test and `TestTheEdgeClaimsOnADatabaseTheNonSuperuserMigrationLoginMigrated` pass (with the local pgsodium shim, never committed).
- Debt entries: none written (see above). Conflicts raised: none.
