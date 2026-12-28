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
- Second approver (OD-P-328) and an "applied corrections" count are not built.
- No migration.

## Adversarial QA
- Tests (real PostgreSQL, real verifier, `-race`): success with Record-first asserted at the moment of the put; replay; 13 who-may-not cases (no permission, other permission, weak factor, old sign-in, another reason/version/key/tenant/action token, approver audience, expired, none, malformed) each leave 0 events, 0 spent, 0 stored; no policy; anchor missing / other tenant's / traversal; refused Record append leaves token reusable; store failure after the Record keeps the event and says so; kill switch untouched and no KILL_SWITCH_CLEARED; same token twice at once corrects once; unconfigured refuses.
- Hand mutants, each caught by a test: reason dropped from the verified hash; replay mapping inverted; permissions forced; assurance forced to STEP_UP; token id fixed; spend removed from PersonRecorder.
- Try-to-break: a stolen token for another correction, tenant or action is refused by the action hash; the tenant is the route's; a retry after a store failure needs a new token (a new correction under the same key is safe).
- Red not observed in CI: queue. Red commit `7e116bf23` (`go vet ./cmd/ops`: undefined `anchorCorrector`); the opslistener and PersonRecorder reds are their own earlier commits.

## Pre-work for the next agent
- Compose in `cmd/ops/main.go` once the credential placement is decided; wire the verifier's operator key.
- Files to read first: `cmd/ops/anchorcorrections.go`, `record/anchorcorrect/person_recorder.go`.
