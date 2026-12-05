# Session 2026-12-05 · ENV-22 · Vellum Bank on Apache Fineract: the pin (IL)

## Session summary
- What changed (PR links): `deploy/vellum/fineract/pin.json`, `verify_pin.py`, `test_pin.py`, `deploy/vellum/README.md`, the workflow `vellum-pin.yml`. Red first: commit `69d98b8b` holds the tests and no pin.
- Why: A861, A862, OD-P-161. Item 1 of the order: build from an official Apache release source, read its LICENSE, record version, digest and licence in a small file, never a third-party image, never `latest`.
- What the pin is: Apache Fineract 1.16.1 source release (`apache-fineract-src-1.16.1.tar.gz`, Apache's `downloads.apache.org`). Its SHA-512 (`5ddc34d5…c6d7a`) equals the `.sha512` Apache publishes; the `.asc` is a good GnuPG signature by the release key (primary `63DB20DD…57DA182`, subkey `250775BD…7A090CFC`, in the project's KEYS file); both fingerprints are pinned. Checked here against the real files: pass; a changed byte fails (digest and signature). Licence read in the pinned source: Apache License 2.0 (`LICENSE` sha256 `7e3b13f4…`, `NOTICE` sha256 `3e9b097d…`); Fineract is unmodified and Noema distributes none of it.
- Why a source build and not an image: the Docker Hub tags of `apache/fineract` are commit hashes only (3,251 tags; no release tag `1.16.1`), so "the official image by digest plus its source commit" would pin a development build. The build is the release source: a Gradle `bootJar` on the pinned JDK image, then the pinned JRE image. Base images are pinned by digest: `postgres:17.11-alpine` (already used by this repository), `eclipse-temurin:25-jdk` and `:25-jre` (the build's toolchain asks for Java 25).
- Tests added (AGENT-14; INV-14): 9 in `deploy/vellum/fineract/test_pin.py`; 6 hand mutants of `pin.json` killed (a `latest` image, a short digest, a third-party Fineract image, another licence, a patch, an image with no digest).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Dockerfile that verifies the tarball with `verify_pin.py` and builds the boot jar; the `vellum` Compose profile; the seed; the endpoint probe (separate PRs, in `status/ENV-22.md` as they land).
- Do not touch: `pin.json` without re-running `verify_pin.py --fetch`.

# Session 2026-12-05 WAT (second) · ENV-22 · IL
- Codex P2 x2 on noema#1197: the probe reported replay, expiry and the version check as `proven` from requests that failed or never carried a stale version. Now: replay is proven only when the same transaction comes back; expiry is always `unobserved` (this probe does not wait); the version check is proven only when a stale version is refused and the current one accepted; a failed read or write is a gap. Red commit first.
- `vellum-stack`'s concurrency group is per run (`checks` was red). noema#1194 merged, so #1197 is retargeted to `main`.
- `vellum-stack` is a new `workflow_dispatch` workflow: GitHub dispatches it only once the file is on `main`, so the first real run comes after #1197 merges.
- The workflow also runs on pull requests that touch deploy/vellum/** (Architect's order of 5 Dec), with the standard pull-request concurrency block.

# Session 2026-12-05 WAT (third) · ENV-22 · IL · the stack runs
- Four first-round faults, each fixed test-first: the tarball's `gradlew` is not executable; Fineract's user could not read the keystore; the savings product request had fields the release does not take; a deposit needs `paymentTypeId` and a hold needs `reasonForBlock` (the same two in the adapter, noema#1209).
- Run 47544148817 (head `b08a2afd`), every endpoint answered: reverse, hold, release (admin only, A878), refund credit carrying the original in `note`, client update, lookup by external ID on an account, idempotency replay: 200. Gaps: no version field, so a stale client edit is accepted. Expiry not observed.
- Idempotency probes: 10 rounds of 8 concurrent deposits on one key made one transaction each (FINERACT-2096 not reproduced; that does not show it cannot happen). One key sent to a second account answered 200 and wrote nothing there. A 71-character key answered 403. A second undo of one transaction answered 200.
- BEN-38, run 47544949839: connector and kit at pinned commits (noema#1209 `c7aedccf`, noema#1207 `265966b9`). Deposit and hold: tier C. The record is unsigned and is not for use.
- The role probe's hold 400 in that run was the probe's own back-dated hold, not a permission: fixed.
- Debt entries: none recorded; the unpinned Gradle download (no `distributionSha256Sum` in the release) is a gap for SR.

## Session 2026-12-05 · ENV-22 · IL · A878, A884 to A886, A885 corrections
- Correction of my earlier text: NO_PER_ORIGINAL_RULE and UNFENCED_OTHER_WRITERS on their own still allow tier B (A884). Fineract is tier C because no dedup window is declared, finality is unknown, and atomic apply, authoritative absence and independent verification were not tested (A885, A910).
- The four-permission write role exists only in the qualification-kit profile (the vellum-stack run). No Noema runtime profile mounts a Fineract write credential while it is tier C.
- Release is no adapter endpoint; the bench administrator's releaseAmount and undo-of-a-hold answers are recorded apart. Replay is byte-identical; the conflict probe is separate. The role is read back and must hold exactly the four. Gradle is seeded from a pinned SHA-256 and the release source is compared with the tarball after the build.

# Session 2026-12-05 · ENV-22 · IL · source proof
- Run 47577258621 failed in `tar -d --strip-components=1` (the archive top directory strips to an empty name), not on a changed file. Replaced by a hash list of the extracted files checked after the build.
- tls.sh: synthetic bench CA signs the Fineract certificate; the CA key is removed. The kit bridge and the proxy trust ca.crt. The probe scripts still run with --insecure-local-tls.
