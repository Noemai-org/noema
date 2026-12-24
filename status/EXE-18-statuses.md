# EXE-18, whose finished words, and what an unknown one means (HO)

State: in review. noema#1742 (core and packcheck) on `release/EXE-18-handoff-core`; the case client is its own pull request on top of it. Rulings A2035, A2036, with A1858 and A1883; PERD §27.2, REQ-EXE-002, REQ-EXE-003. SYNTHETIC data only.

## Audit (base `03665efbd`)

| Item | On the base | Missing, built here |
|---|---|---|
| A destination with no status changes nothing for other writes (A2035) | `ForPack` gave the case list an empty list, so it never had a finished case | `packdoc.FinishedOf`, `epochport.ForPack` |
| Finished words apply only to the system they describe (A2035) | every handoff's words went to the case list | the source of the delivery is compared with the source of the case list |
| Other writes keep the epoch in their key | `EpochField` gave every write the investigation id | it takes the capability; only a step of a handoff with no status takes the investigation id |
| A status not declared finished counts as open (A2036) | true in the epoch; not in E7 nor in the rules | E7, the evidence rules |
| The client passes the target's own word through | no | the second pull request |
| A new version may not drop a finished word (A2036) | no | `packcheck validate --previous`, run by `make contracts-validate` |

## Which system the words describe

`terminal_statuses` are "the destination's own words". The contract already says which system that is, so no field was added:

- A CONNECTOR handoff is read back from the source its `DELIVER_HANDOFF` capability names in `verification.source`. Its words apply to that source.
- The console's words describe the console, never the case list.
- The case list's source is the deployment's `NOEMA_EVIDENCE_SOURCE_CASE`. If a pack declares words for a connector and that setting is missing, the build stops.

A system no pack has declared words for keeps the one word it had, `CLOSED`. Example: the finance pack with a console handoff and no steps keeps every epoch and every key.

**Limit.** A pack that hands off to the console alone cannot say that its case system ends a case in a word other than `CLOSED`. Such a word counts as open, which is safe: the epoch stays where it is. Saying more needs a contract field and a decision. [OPEN], for HO.

## Every place a case status is compared

| Place | Unknown word | Empty | Another letter case or white space |
|---|---|---|---|
| Epoch, `evidence/portread/epoch.go` | open: the epoch does not move | `ErrEpochUnknown` | another word, so open |
| E7 create, `execution/bridge/revalidate.go` | open: a second create stops | open: stops | open: stops |
| E7 route, evidence, complaint, same file | open: the write may go on | refused | open: may go on |
| Rules and graph conditions, `intakesources/status_words.go` | one of the pack's open values | `ErrList`, so UNKNOWN | one of the pack's open values |
| Outcome, `outcome/verifier/target.go` | UNKNOWN verdict | UNKNOWN | UNKNOWN |
| Case list payload, `evidence/portread/cases.go` | stored as the target said it | the read is refused | stored as said |
| Reconciler's fact digest, `evidence/reconciler/reconciler.go` | the field is left out of the digest; no rule reads it | left out | left out |

`outcome/postremedy/close.go`, `execution/breaker` and `record/reconstruct` use the same words for a watch and a circuit, not for a case.

**The rules.** The mapping leaves out a word it does not know, and `not exists(case where status in ['OPEN','ROUTED'])` was then true: "no open case". Only the client's refusal hid this. The row now holds `predicate.OneOf`: one of the pack's open values, without saying which. A comparison is answered when the answer is the same for each of them, and is UNKNOWN otherwise.

**Outcome is unchanged on purpose.** A word outside the pack's vocabulary gives an UNKNOWN verdict, never "nothing was written". Counting it as open could make a verdict ACHIEVED on a word nobody declared (INV-04, INV-19).

## Overlaps (24 Dec 2026)

- noema#1704 (`feat/EXE-16-case-connector-parity`): `adapters/caseconnector/connector.go` has its own test for OPEN or ROUTED. It needs the same rule.
- The parked handoff branches (`feat/EXE-18-*`) call `EpochField` without a capability; `cmd/core/compose_plansource_handoff.go` must pass the step's.
- noema#1630 edits other lines of `cmd/core/wire_understanding.go`.

## packcheck and the previous version

A pack file is replaced in place, so only git holds the version before it. `make contracts-validate` compares each pack with its file on `main` where the branch started. A pack that declared nothing had `CLOSED`, so its first own words must keep `CLOSED`. The core's load check cannot do this: it loads only the version its manifest pins.

## QA

- Red: `120e2bda0`, the tests alone. It does not compile (`packdoc.FinishedStatuses`) and CI's `core-frozen-diff` job failed on the missing `finished` module. With the earlier `ForPack` put back in the finished tree, `TestAConsoleHandoffKeepsEveryEpochAndKeyOfThePackInUse` fails on its own assertion: the epoch goes from 2 to 1 and every key changes. `TestAStatusOutsideThePacksWordsIsUnknownNeverAbsent` was green from the start: it holds what Outcome already does.
- Hand mutants: 31, each built and killed. One (any step's source taken for the delivery's) survived first, because the fixture's steps share a source; `finished_test.go` now separates them.
- Boundaries: unknown, empty, blank, another letter case, a trailing space, a new line, a number, a missing status; two packs that disagree about one capability; a missing case source; a pack that does not decode; a previous version that is empty, not an object, or another pack's.
- Try to break: a target that renames its open word cannot make a second case, since E7 and the rules both count it as open. A target that uses a finished word early ends the matter; its word is the authority on that, as before.
- Not applicable: a clock jump and a crash at each step (no write and no clock is added).
- Changed tests: `forpack_test.go`'s case of a destination with no status now expects today's epoch (A2035 replaces the earlier rule); `wire_epoch_terminal_test.go` declares a delivery to the case system in place of a console with a status; `epochfield_test.go` names the capability. No assertion was weakened.

# Session 2026-12-24 15:30 WAT · EXE-18

## Session summary
- What changed (PR links): noema#1742, and the case client's pull request stacked on it.
- Why: a console handoff would have changed the key of every other write, and an unknown word could read as "no open case".
- Risks, and how they are contained: a wrong epoch makes a wrong key; the shipped finance pack's epochs and keys are compared with and without the console handoff, capability by capability. A follow-up write may now go on over a word the pack does not know (A2036); it still needs its grant, and a route is conditional on the version just read.
- Tests added (REQ, INV, US or EC IDs): `packdoc/finished_test.go`, `epochport/forpack_system_test.go`, `bridge/status_words_test.go`, `predicate/oneof_test.go`, `intakesources/status_words_test.go`, `verifier/status_words_test.go`, `cmd/core/compose_finishedstatuses_test.go`, `tools/packcheck/test_exe18_finished.py` (REQ-EXE-002, REQ-EXE-003, REQ-RES-001, REQ-VER-001; INV-04, INV-14, INV-19).
- Regression cases added: `TestAConsoleHandoffKeepsEveryEpochAndKeyOfThePackInUse`.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: HO takes noema#1742 into release A and the client into release B.
- Open questions (owner): the [OPEN] limit above (HO).
- Files to read first: `platform/packdoc/finished.go`, `intakesources/status_words.go`.
- Do not touch: the key derivation in `platform/crypto`.
