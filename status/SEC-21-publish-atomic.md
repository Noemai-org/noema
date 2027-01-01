# SEC-21 publish atomically (A2225)

## State
Built, draft, stacked on #1853 (the branch that holds `publishPublicKey`).

## Session 2026-12-25 · IO
- **What changed:** `publishPublicKey` (`services/core/cmd/ops/qualifications.go`) writes the key to a temporary file in the same directory (`.<keyID>.publishing`, a name the core's reader ignores: it ends in neither `.pub` nor `.key`), flushes it, then links it to `<keyID>.pub` (fails if the name is taken), removes the temporary file and flushes the directory. A `.pub` file therefore appears whole or not at all. A key already published must be exactly this key (unchanged rule, A2010); a link, another file or another key stops the start (unchanged).
- **Why:** the gap named in `status/SEC-21-qualsig-publish.md` (the earlier code created the final file with O_EXCL and wrote after, so a crash between the two left an empty or short `.pub` that the next start refused and the core's reader rejects).
- **Red first (own commit):** `TestACrashAtAnyStepOfPublishingLeavesNothingTheNextStartRefuses` stops the publisher at each step it reports and starts again over what is left. The red commit adds only the test and a no-op step seam (`publishStep`) to the old code; it failed ("a crash after \"created\" left a public key file holding \"\"").
- **Green:** the same test over the new steps (temp-created, temp-written, temp-synced, linked, temp-removed, dir-synced): after a crash at each, no partial `.pub`, the next start succeeds with the exact file at mode 0444, no stray `.pub` or `.key`, and `keydir.Load` reads the directory. The existing tests (never overwritten by another key, the same key twice, link refused) pass. `go test -race ./cmd/ops/...` ok.
- **Hand mutants:** (1) write straight to the final name again: the crash test fails at `temp-created`/`created` (that is the red). (2) `os.Rename` in place of `os.Link`: equivalent for a sequential start, because the first `checkPublished` call already refuses another key under the name; it differs only for a second writer racing between the check and the link, which `Link` refuses (EEXIST) and `Rename` would overwrite. Not killed by a test (a race needs a second process); kept as `Link` for that reason.
- **Try to break:** a crash at each step (tested); a leftover temporary file (replaced by the next start, O_TRUNC; a link or symlink there is refused by O_NOFOLLOW); two starts at once (the link fails for the second, which then checks the file holds exactly its key); a symlink at the final name (refused). The core never reads the temporary file.
- **Not done / not run:** an fsync is not observable by a test; a power-loss crash between the link and the directory flush may leave the link absent, which is the same as a crash before the link. No Docker.
- **Regression cases:** the crash test above.
- **Debt entries:** none. **Conflicts raised:** none.

## Pre-work for the next agent
- Exact next step: SR reads (Tier 1: `cmd/ops`); merge after #1853.
- Do not touch: the key ring loader, `loadQualificationSigner`.

## 2026-12-25 · CI red at `fd539e1f` (tests (2)), fixed
- **What CI found:** the crash test failed in CI at the temp-created, temp-written and temp-synced steps ("the next start after a crash ... is refused"). The temporary file a crash leaves is mode 0444; the next start opened it with `O_TRUNC|O_WRONLY`, which a non-root owner cannot do. My local run passed because this sandbox runs as root, which ignores the mode. That is a gap in my own pre-push check, not in the test.
- **Reproduced before fixing:** the old and new test binaries were compiled and run as uid 65534 (`setpriv`, TMPDIR on `/dev/shm`): the old code fails the three steps exactly as CI did, the fix passes.
- **Fix:** the next start removes a stale temporary file (a link there is removed, never followed) and creates it afresh with `O_EXCL|O_NOFOLLOW`. The red is the CI run of `fd539e1f` ("red observed in CI"); the green is a separate commit.
- **Try-to-break added:** a stale 0444 temporary file; a symlink at the temporary name (removed, not followed).
- **Lesson for the next agent:** run permission-sensitive tests as a non-root user; root hides mode errors.

# Session 2026-12-28 · SEC-21 · IO: the two-writer race (Codex and SR2 on noema#1863)

## Session summary
- What changed (PR noema#1863): `publishPublicKey` reads the published file back after the link and fails when it is not this publisher's key. Two publishers of one key ID with different keys share one temporary name, so the second can replace the first's temporary file between its sync and its link; the first then linked the second's key and reported success. Now exactly one reports success (the winner whose key stands), the loser fails, and the file is the winner's key whole. SR2 had called this "fails closed"; it did not for the first publisher, as the red shows.
- Tests (REQ-SEC-005, REQ-OPS-006, INV-29; SYNTHETIC keys): `TestTwoPublishersOfOneKeyIDWithDifferentKeysExactlyOneWins`, interleaved by the publisher's own step hook, no timing. Red `a03c8f700` (not observed in CI: queue, A770): `qualpublish_race_test.go:65: publisher A reported success but the file holds the other key`. Green: the next commit. `TestASymbolicLinkAtTheTemporaryNameIsReplacedNeverFollowed` pins that a link at the temporary name is removed and never written through (it passes on the unchanged code: an existing guard, no red).
- Not done: a failure of the directory flush stays best effort by design (the link is already whole; a crash before the flush is the same as a crash before the link), so no test forces it.
- Local: `go vet`, `gofmt -l`, `go test ./cmd/ops -count=1` pass.
- Debt entries: none. Conflicts raised: none.

## 2026-12-29 · base merged (IO)

- Merged `feat/SEC-21-qualsig-ed25519` ([#1853](https://github.com/Noemai-org/noema/pull/1853), `8266fd19b`) into this branch, no rebase; the merge was clean. `go vet ./...` clean; `cmd/ops` tests pass (pgsodium shim, not committed). The Ring signer bound to the qualification tag (A2390b) is the base's; `cmd/ops/qualifications.go` takes it from the base.
