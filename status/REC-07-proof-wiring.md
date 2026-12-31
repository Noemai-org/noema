# REC-07: the G3 Record proof wires the tenth fault (writer identity): ten of ten

## State
Built. Stacked on https://github.com/Noemai-org/noema/pull/1975 (branch `chore/G3-evidence-bundle`, which carries the proof tool of the closed https://github.com/Noemai-org/noema/pull/1915). It also merges (no rebase) the branch of https://github.com/Noemai-org/noema/pull/1976, which holds the test the fault needs; that merge drops out of this diff once #1976 is on `main`.

## Session 2026-12-29 · C2 · REC-07 (Founder's standing rule A2381: finish own tasks, no relay)

### Audit before build (AGENTS section 3a)
| Done-when item | What the bundle satisfies | Missing (built here) |
|---|---|---|
| `wrong_writer_identity_accepted` is a proved fault | `UNPROVED` in `tools/ci/record_proof_faults.py`; named NOT PROVED in `OPEN_ITEMS` | moved to `FAULTS`, target `TestAnEventSignedByAnotherEmittersRealKeyIsRefused` |
| The test is a required test | not in `REQUIRED` | added to `REC07` (so 16 required tests) and to the `go test -run` list of the workflow |
| A matrix leg plants it | none | `wrong_writer_identity_accepted` leg in `.github/workflows/g3-record-proof.yml` |
| The open items no longer call it unproved | `OPEN_ITEMS` item 3 | removed; the other three items stay (run-boundary anchoring, deployed publisher, SEC-16) and `g3_item` stays `OPEN` |

### Red, then green
Red first, own commit `fedba09f1` (2 tests of `tools/ci/test_record_proof.py` fail: `9 != 10` faults, and the new test that the fault is proved by its own required test). Red not observed in CI (A770), seen locally. Green: all 26 tests of `test_record_proof.py` pass.

### End to end, locally (the sandbox pgsodium shim, never committed)
The real leg, as the workflow runs it: plant the fault with `record_proof_faults.py apply`, run the workflow's `go test -run` list over `./record/chain ./record/verify ./record/anchor ./cmd/record-anchor`, then `record_proof_faults.py judge wrong_writer_identity_accepted`: `CAUGHT: the planted fault turned a targeted test red` (exit 0). The `none` leg with the fault out: `record proof: all 16 required tests passed`.

## Hand mutants
| Mutant | Result |
|---|---|
| the fault removed from the matrix | `test_the_workflow_matrix_is_exactly_the_proved_faults...` and the new test fail |
| the test dropped from `REQUIRED` | the new test and `test_every_fault_targets_text...` fail (an expected test must be required) |
| the test dropped from the workflow's `-run` list | `test_the_workflow_runs_every_required_test...` fails |
| the open item restored | the new test fails |

## Still open (the G3 item stays OPEN)
Run-boundary anchoring in the product, a running publisher in `deploy/`, and SEC-16 (the real write-once store). Each has its own PR (see below). The proof is still a verifier-path proof against the store double.

## Pre-work for the next agent
- Exact next step: the three product gaps, one PR each, test first.
- Do not touch: `services/core/record/verify/signatures.go`.
