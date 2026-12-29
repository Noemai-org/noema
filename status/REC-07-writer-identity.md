# REC-07: the writer-identity test (the tenth planted fault of the G3 Record proof)

## State
Built, test only. One new test in `services/core/record/verify/signatures_test.go`; no production file is edited. Stacked on nothing (cut from `origin/main` at `a27d88f95`).

## Session 2026-12-28 · C2 · REC-07 (BO1's request of 27 Dec on noema#1915; SR2 condition 3)

### Audit before build (AGENTS section 3a)
| Done-when item (BO1's spec, noema#1915 comment of 27 Dec) | What `main` satisfies | Missing (built here) |
|---|---|---|
| A test where only the writer-identity arm can refuse an event | `TestEverySignatureFaultIsABreakAtTheEvent`, case "another identity's key named" (`signatures_test.go:24`) swaps in a key whose signature cannot verify, so the next arm (`signatures.go:63`) breaks the event even with the identity arm gone; that is why the planted fault `case *identity != writtenBy:` -> `case false:` (`signatures.go:61`) left every required test green (proof run 52027241269) | `TestAnEventSignedByAnotherEmittersRealKeyIsRefused` |
| Control: the same event signed by the writer's own key verifies | none | the second subtest |
| Asserts the detail, not only the kind | none | `Finding.Detail == "the signing key does not belong to the emitter that wrote the event"` |

No overlap: no open PR edits `record/verify/signatures_test.go` (noema#1915 is closed and folded into the bundle noema#1975, which carries the proof tool but not this test).

### What the test does
Appends four events as `core-execution`, then (the administrator, immutability trigger off, as every test of this file) gives event 2 a REAL Ed25519 signature of `core-outcome` over the event's own stored signed bytes and record-event tag (`signing.RecordEventTagFor`), with `core-outcome`'s own registered key ID. The signature verifies under that key; the key is registered, ACTIVE and not revoked. Only the rule "the key belongs to the emitter that wrote the event" (K1, D6) can refuse it. The control re-signs the same bytes with `core-execution`'s own key and gets a clean verification over four events. Keys are SYNTHETIC (AGENT-25).

### Hand mutants (local, the sandbox pgsodium shim, never committed)
| Mutant of `signatures.go` | Result |
|---|---|
| `case *identity != writtenBy:` -> `case false:` (the proof's planted fault `wrong_writer_identity_accepted`) | the new test FAILS: `ten_aa result = {... Status:OK Finding:<nil> ...}, want a SIGNATURE break at seq 2`; `TestEverySignatureFaultIsABreakAtTheEvent` stays green, as BO1 found |
| `case *identity != writtenBy:` -> `case *identity != *identity:` | the new test FAILS, same assertion |
| the code as it is on `main` | `TestAnEventSignedByAnotherEmittersRealKeyIsRefused` and the whole `record/verify` package pass |

### For BO1 (A771: the proof tool is BO1's branch, not mine)
Add `TestAnEventSignedByAnotherEmittersRealKeyIsRefused` to the target tuple of `wrong_writer_identity_accepted`, move it from `UNPROVED` to `FAULTS` in `tools/ci/record_proof_faults.py`, add the test to `REQUIRED` in `tools/ci/record_proof.py` and the leg to the workflow matrix, and drop it from `open_items`. The G3 item stays OPEN for the other three gaps (run-boundary anchoring, a running publisher, SEC-16).

## Adversarial QA checklist
- [x] Fails when the check is removed (two mutants above); passes on `main`'s code.
- [x] Boundary and fault cases: wrong identity (the case itself); wrong tenant (`ten_bb` stays clean and its kill switch off); the control (right identity) is clean; replay is not applicable (a verifier run is read-only on the chain).
- [x] Try to break: could the test pass for the wrong reason? The control proves the re-signing is correct, and the detail assertion proves the identity arm (not the signature arm) refused it.
- [x] `gofmt -l` empty, `go vet ./record/verify` clean; `git diff --stat` shows the test file and this file only; gitleaks clean over `origin/main..HEAD`.
- [ ] Not run: CI (queued at push); the real pgsodium extension (CI has it).

## Pre-work for the next agent
- Exact next step: BO1 moves the fault into `FAULTS` (above) once this merges.
- Do not touch: `services/core/record/verify/signatures.go` (no behaviour change is wanted).
