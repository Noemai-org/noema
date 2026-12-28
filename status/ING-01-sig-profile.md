# Session 2026-12-28 · ING-01 (signature profile) · IO: SR's open condition on noema#1858

## Session summary
- What changed (PR noema#1858): the legacy signature header (`edge/proposalsig/header.go`, `headerRe`) read a nonce of 16 to 64 characters while the RFC 9421 profile (`rfc9421.go`, `nonceRe`) reads 22 to 128 (A2248). SR's alternatives were to align the legacy bound or to delete `header.go` when the follow verb replaces the status read. Aligned: the follow verb is not built, and the status read of #1908 still uses the legacy header, so deleting it now would remove a live path. `header.go` is to be deleted with the follow verb (ING-08); that is a later change, not this one.
- Tests (REQ-TRU-019; A2248, INV-12; SYNTHETIC values): `TestTheLegacyHeaderReadsTheSameNonceBoundAsTheProfile` tries nonces of 1 to 140 characters, accepted only from 22 to 128. Red `2f3f884fd` (nonces of 16 to 21 and 65 to 128 characters gave the wrong answer; first failing assertion: `a legacy-header nonce of 16 characters: err <nil>, want accepted=false`; not observed in CI: queue, A770), green in the next commit. The test fixtures that used a 19-character nonce (`sig_test.go`) now use a 27-character one; no assertion was removed or loosened.
- Effect on the stack: #1902 and #1908 carry this package; a status-read test there that sends a legacy header with a nonce shorter than 22 characters will be refused until its fixture is lengthened. The owner of each reads its own tests after merging this branch.
- Local: `go vet`, `gofmt -l`, `go test ./edge/proposalsig -count=1` pass.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: delete `header.go` with the follow verb (ING-08, owner BO2).
