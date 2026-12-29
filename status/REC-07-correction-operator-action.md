# Session 2026-12-28 UTC · REC-07 (correction operator action)

STACKED ON #1882. Do not merge until #1882 has merged.

## Audit (AGENTS §3a)
| done_when item | main / #1882 already | missing, built here |
|---|---|---|
| a person corrects a wrong anchor from the ops process | `anchorcorrect.Correct` (#1882/REC-07-correction-anchor), no caller | route `POST /v1/ops/tenants/{tenant}/anchor-corrections`, adapter `cmd/ops/anchorcorrections.go` |
| token proves exactly this correction | `operator.Verifier` (main) | `VerifyCorrect`, `CorrectActionHash` (`trust/operator/correct.go`) |
| Record first, token spent with the event | `RecordWriter` (admin emitter) | `PersonRecorder.RecordCorrectionSpending`: spend + append in one transaction |
| the verifier accepts the event | `verify.RecordEvidence.Holds` (written_by admin, actor `admin:`) | asserted in the adapter test |

Overlap check: paths are new files except `opslistener/listener.go` (optional field, one mount); no open branch touches them.

## Not done (decisions for the Architect/Founder)
- `cmd/ops/main.go` is NOT composed: the ops process holds only the admin signing ring; a correction needs the `core-record` key ring and anchor-store identities. Proposed: optional all-or-none settings; until decided the route is not mounted.
- An "applied corrections" count is not built (it needs a result column). There is no second approver: the Founder ruled on 28 Dec 2026 that a correction is one person's action and the correcting key is pinned outside the database.
- No migration.

## Adversarial QA
- Tests (real PostgreSQL, real verifier, `-race`): success with Record-first asserted at the moment of the put; replay; 13 who-may-not cases (no permission, other permission, weak factor, old sign-in, another reason/version/key/tenant/action token, approver audience, expired, none, malformed) each leave 0 events, 0 spent, 0 stored; no policy; anchor missing / other tenant's / traversal; refused Record append leaves token reusable; store failure after the Record keeps the event and says so; kill switch untouched and no KILL_SWITCH_CLEARED; same token twice at once corrects once; unconfigured refuses.
- Hand mutants, each caught by a test: reason dropped from the verified hash; replay mapping inverted; permissions forced; assurance forced to STEP_UP; token id fixed; spend removed from PersonRecorder.
- Try-to-break: a stolen token for another correction, tenant or action is refused by the action hash; the tenant is the route's; a retry after a store failure needs a new token (a new correction under the same key is safe).
- Red not observed in CI: queue. Red commit `7e116bf23` (`go vet ./cmd/ops`: undefined `anchorCorrector`); the opslistener and PersonRecorder reds are their own earlier commits.

## Pre-work for the next agent
- Compose in `cmd/ops/main.go` once the credential placement is decided; wire the verifier's operator key.
- Files to read first: `cmd/ops/anchorcorrections.go`, `record/anchorcorrect/person_recorder.go`.

---

# Session 2026-12-28 · REC-07 (Founder ruling: no second approver; a voided finding is marked, never deleted)

## Session summary
- Ruling applied: the correcting key is pinned outside the database (`record/verify.PinnedKey`, built; `corrections_pinned_test.go` on `main`) and there is no second approver. Searched the branch for second-approver text or code: only the status line above and the PR body named it; both now say it is not wanted. The route already refuses any unknown body member (`DisallowUnknownFields`); `corrections_one_person_test.go` pins that (a second approver, approver, co-signer, second token or approvals list is refused with 400 and nothing is called; one person's token is enough). That test passed on first run (no such code existed), so it has no red commit.
- Voided findings: `record/verify.applyCorrections` used to drop a voided finding from the result, so the verification report showed nothing of it. Red `0acf03931` (compile error: `a.Voided` undefined), then green: `anchor.Result.Voided` keeps the finding, `AnchorReport.Voided` counts it, it leaves `Findings` (so it no longer halts) and the wrong anchor stays counted as read. Nothing is marked voided when no correction verified, the Record does not hold the event, or the correction names no stored anchor (`corrections_void_marker_test.go`). The Record trace is the correction's own `ANCHOR_CORRECTED` event and the earlier FINDINGS result row, both append-only; neither is touched.
- No contract changed: `anchor.Result` and `AnchorReport` are Go types, not a published schema, so no version bump (AGENT-15) applies. The stored result row has no void column (that is a migration, not built): the report of a run carries the marker, the Record carries the event.
- Attack pass: hand mutants of the green (the append of `res.Voided` removed; the Record-held check bypassed) each failed the new tests; wrong tenant, forged correction, unheld correction and a correction naming nothing are asserted to mark nothing; replay of a token is the existing `ErrTokenReplayed` test. How an attacker would defeat it: a planted correction in the anchor store cannot void anything without the Record key signature, the pin and the Record event, and now leaves a marker when it does. Not run: `-race` on the whole tree.
- Still open (Founder or Architect): `cmd/ops/main.go` composition (core-record key ring and anchor-store identities; proposed optional all-or-none settings); Codex wants crash and idempotency proof for "store succeeded, response lost" end to end once composed.

---

# Session 2026-12-29 · REC-07 (A2390d: `cmd/ops/main.go` composes the correction route)

## Session summary
- Built: `anchorcorrections_settings.go` (new) and a three-line wiring in `main.go`. The settings are all-or-none (`NOEMA_OPS_RECORD_KEY_DIR`, `NOEMA_OPS_RECORD_KEY_MAX_ACTIVE`, `NOEMA_ANCHOR_WRITER_FILE`, `NOEMA_ANCHOR_VERIFIER_FILE`), need the operator settings, and have no default. The Record key ring is loaded by `signing.LoadRing("core-record", ...)` (regular file, owned by the process, mode 0400, never the admin ring's directory); the two anchor store identities by `keyfiles.ReadFile` (same checks) through `anchor.LoadStoreSettings`. The route is mounted exactly when the settings are given (`opslistener.Config.AnchorCorrections`, nil interface otherwise).
- What the ops process now holds beyond before: the Record signing key ring (to sign the correction document; the event itself is still signed by the admin ring) and two anchor store identities (put-only to store, read-only to confirm the anchor exists). No new database login, no pool opened (`reviewedPoolOpeners` unchanged: `go test ./platform/db -run Inventory` passes). No key in env or logs: the key files are read by file, errors name the setting only.
- The pin outside the database is the verifier's (`record-anchor`, `NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE`, `verify.PinnedKey`); ops does not read it. The deployment must pin the public half of the key mounted here.
- Tests (red `c2b9afd31`, compile red: `undefined: EnvRecordKeyDir`): start refuses each missing setting (named), an invalid value (named, value not echoed), correction settings without operator settings; the listener `build` serves the route and it answers 401 without a verified certificate (404 without settings); the route is a corrector over the core-record key and two distinct store clients; 3 files x (7 wrong modes, symbolic link, directory) refuse the start with no key, secret or path in the error; an admin key in the Record ring directory, or the admin ring's own directory, is refused; the put-only and read-only identities must be different files and key IDs.
- Hand mutants, each caught: route not mounted; store identities read unchecked (`os.ReadFile`); same key ID allowed for both identities; Record ring loaded as the admin identity; operator settings not required. Survived by design: "same file allowed" (the same file has the same key ID, caught by the other check).
- Try-to-break: another local user cannot read a file (mode must be exactly 0400); a link or a FIFO/dir in place of a file is refused; one leaked identity cannot read and write (two identities); a certificate without a person's token never corrects (listener, existing tests); the correction signed by an unpinned key is not honoured by the verifier. Not testable here: ownership by another user (the tests run as one user; `checkOwner` is `signing`'s and `keyfiles`' own tested check).

## Not done
- Deploy: the ops container's mounts and its egress to the anchor store (S3) are not in `deploy/` (Tier 1 path, not on this card's allowlist). Nothing is pinned for the new key until the deployment writes the pinned-keys file.
- Crash and idempotency proof end to end over a real store (Codex's note) waits for a deployment with the store.

## Pre-work for the next agent
- Exact next step: deploy overlay for the ops container (key ring, two store files, egress); pin the public half in the record-anchor verifier.
