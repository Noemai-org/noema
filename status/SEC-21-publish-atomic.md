# SEC-21 publish atomically (A2225)

## State
Built, draft, stacked on #1853 (the branch that holds `publishPublicKey`).

## Session 2026-12-25 · IO
- **What changed:** `publishPublicKey` (`services/core/cmd/ops/qualifications.go`) writes the key to a temporary file in the same directory (`.<keyID>.publishing`, a name the core's reader ignores: it ends in neither `.pub` nor `.key`), flushes it, then links it to `<keyID>.pub` (fails if the name is taken), removes the temporary file and flushes the directory. A `.pub` file therefore appears whole or not at all. A key already published must be exactly this key (unchanged rule, A2010); a link, another file or another key stops the start (unchanged).
- **Why:** the gap named in `status/SEC-21-qualsig-publish.md` (the earlier code created the final file with O_EXCL and wrote after, so a crash between the two left an empty or short `.pub` that the next start refused and the core's reader rejects).
- **Red first (own commit):** `TestACrashAtAnyStepOfPublishingLeavesNothingTheNextStartRefuses` stops the publisher at each step it reports and starts again over what is left. The red commit adds only the test and a no-op step seam (`publishStep`) to the old code; it failed ("a crash after \"created\" left a public key file holding \"\"").
- **Green:** the same test over the new steps (temp-created, temp-written, temp-synced, linked, temp-removed, dir-synced): after a crash at each, no partial `.pub`, the next start succeeds with the exact file at mode 0444, no stray `.pub` or `.key`, and `keydir.Load` reads the directory. The existing tests (never overwritten by another key, the same key twice, link refused) pass. `go test -race ./cmd/ops/...` ok.
- **Hand mutants:** (1) write straight to the final name again: the crash test fails at `temp-created`/`created` (that is the red). (2) `os.Rename` instead of `os.Link`: a different key under the same name is overwritten, killed by `TestAPublishedKeyIsNeverOverwrittenByAnotherUnderTheSameName`... only if `checkPublished` is also removed; the early `checkPublished` call refuses first, so this mutant alone is equivalent and not killed (noted, not a gap in behaviour: a concurrent second writer between the check and the link is the only difference, and `Link` fails with EEXIST for it).
- **Try to break:** a crash at each step (tested); a leftover temporary file (replaced by the next start, O_TRUNC; a link or symlink there is refused by O_NOFOLLOW); two starts at once (the link fails for the second, which then checks the file holds exactly its key); a symlink at the final name (refused). The core never reads the temporary file.
- **Not done / not run:** an fsync is not observable by a test; a power-loss crash between the link and the directory flush may leave the link absent, which is the same as a crash before the link. No Docker.
- **Regression cases:** the crash test above.
- **Debt entries:** none. **Conflicts raised:** none.

## Pre-work for the next agent
- Exact next step: SR reads (Tier 1: `cmd/ops`); merge after #1853.
- Do not touch: the key ring loader, `loadQualificationSigner`.
