# Session 2026-12-28 · ING-01 (attestation stand-in) · IO: SR's conditions on noema#1864

## Session summary
- What changed (PR noema#1864): `readKey` (`services/core/cmd/synthetic-attestation/main.go`) refuses a key file that group or others can read (mode must be 0600 or 0400), SR's non-blocking condition 3; the key is read from the opened file after its mode is checked. The tool is SYNTHETIC test equipment and stays out of the core image.
- Tests: `TestAKeyFileOthersCanReadIsRefused` and `TestAKeyFileOnlyItsOwnerCanReadStillSigns` (`key_mode_test.go`; A2105, INV-29): red `9cd6acbd9` (6 modes signed a pass; first failing assertion: `a key file of mode -rw-r--r-- signed a pass`; not observed in CI: queue, A770), green in the next commit. Local: `go vet`, `gofmt -l`, `go test ./cmd/synthetic-attestation` pass.
- SR's open-question note (the code header says OD-P-329, #1924's status file says OD-P-336): OD-P-329 on docs `main` is "two US-11 cases pass or fail by the hour they run (BEN-12)", an unrelated entry; no entry that records the attestation signing question resolves on docs `main`. The header and README no longer cite a number. The entry itself is the Architect's to open or confirm; this PR does not open it (AGENT-02 step 5 is owed by whoever owns that decision).
- Merged `claude/ing-01-contracts` (its base moved: nonce test and main merge); no conflicts.
- Debt entries: none. Conflicts raised: none.
