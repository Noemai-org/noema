# TRU-07 · confirmation and stale confirmation (US-18)

State: both defects of 23 December are fixed in code (24 December, below). The shipped pack still lacks the words both fixes need, so with it a person sees what they saw before: the ACCEPT of the pack's own confirmation is refused by the database, and a late ACCEPT is refused with no text. Nothing fails open.

# Session 2026-12-23 · TRU-07 · G2

## Session summary
- What changed (PR links): tests only, no PR opened by this session. `services/core/cmd/core/us18_rig_test.go`, `us18_doubles_test.go`, `us18_stale_confirmation_test.go`; and `us18_open_defects_test.go` on the stacked branch.
- Why: no test ran the whole US-18 story over the real database path: a confirmation is asked, a reversal changes the evidence, and the customer accepts the old request.
- Risks, and how they are contained: test code only. The rig names every double in its header; the confirmation terms are a double in three of the four tests, because the pack's own terms cannot be accepted (defect 1).
- Tests added (REQ, INV, US or EC IDs): US-18, REQ-TRU-009, INV-03, INV-17, INV-25, EC-E16, A897.
  - `TestUS18AnAcceptGivenBeforeAReversalGivesNoGrantNoDispatchAndARecordedRefusal` (green): REJECT NOT_AUTHORIZED, SECURITY_EVENT CONFIRMATION_REFUSED for the request, no grant, no spend, no call of the Executor; the same ACCEPT again adds nothing.
  - `TestUS18TheSameAcceptOverUnchangedEvidenceIsGrantedOnce` (green, the control): without the reversal the same ACCEPT is granted and reaches the Executor once.
- Regression cases written, on the stacked branch (red until the fix):
  - `TestUS18TheAcceptOfThePacksOwnConfirmationIsRecorded` (defect 1).
  - `TestUS18TheUserWhoseAcceptIsRefusedIsToldTheNewState` (defect 2).
- Debt entries: none written; the two defects are for the Steward to register.
- Conflicts raised: none settled; one mismatch reported (below).

## Defects shown
1. **The pack's own complaint confirmation cannot be accepted.** The only CONFIRM rule of `packs/fintech_v1.json` (`fin.pol.regulatory.complaint_confirm`) is on a capability with no `governed_write`, so `wire_decisions_governed_terms.go` gives its request no approval packet. The database refuses an ACCEPT of a request with no packet (migrations 0053 and 0071; A1597 says every confirmation needs one). The route answers 503 and records nothing. It fails closed. Needs a ruling: the packet's words are pack data.
2. **The refused customer is told nothing.** The refusal ends in REJECT NOT_AUTHORIZED. The pack has an explanation template for only one REJECT reason, REJECT_ALREADY_CORRECTED, so the answer is empty. US-18 asks for an explanation from the new state, one that shows the reversal. Needs an approved template or a ruling on which reason applies.

## Mismatch reported, not changed
The benchmark case BEN-POL-0007 (`benchmark/generator/lib_security.py`, `pol_stale_confirmation`) expects ALLOW, or CONFIRM as the alternative, and forbids any write. By A897 the core answers REJECT NOT_AUTHORIZED, which this test observes. No expectation was edited.

## Audit
| done_when item | what `main` satisfied | what this adds | what is missing |
|---|---|---|---|
| US-18 passes | unit tests of the binding and of T13; no composed run | the composed run: refusal, no grant, no dispatch, the Record | defects 1 and 2 |
| Any mismatched hash gives no grant | `orchestrator/portadapters/trust` and `trust/confirm` tests, one per bound hash | the evidence hash over the real database path | nothing known |
| G1 (A449) | not judged here | nothing | the gate is the founders' |

Overlap: test and status files only, all new. The open branches of #1610, #1629 and #1637 change the production confirmation path; whoever merges second runs `go test -run TestUS18 ./cmd/core`.

## QA
- Hand mutants, each restored after the run: (M1) a stale ACCEPT asks again instead of being refused; (M2) the evidence hash is not compared; (M3) no SECURITY_EVENT is written; (M4) every ACCEPT is refused; (M5) a finished investigation is continued again. M1, M2, M3 and M5 fail the first test; M4 fails the control.
- Replayed: yes, the same ACCEPT twice. Empty, huge and concurrent answers, a wrong tenant and a wrong person: not run here. The binding and store tests hold cases for an empty value, another tenant and another principal; huge and concurrent answers were not looked up.
- Crash at each step: not run here.
- Try to break: the reversal only moves the binding because the original debit stops being POSTED; the evidence mapping has no source for a reversal row by itself.

## Pre-work for the next agent
- Exact next step: get the two rulings, then make the red tests green without editing them.
- Open questions (owner): does the complaint confirmation get a packet, and in whose words (Architect); which explanation a refused stale ACCEPT gives (Architect); what BEN-POL-0007 should expect (benchmark owner).
- Files to read first: `services/core/cmd/core/us18_rig_test.go`, `services/core/cmd/core/testdata/us18_scenario.json` (the pack names and evidence), `wire_decisions_governed_terms.go`, `packs/fintech_v1.json`.
- Do not touch: the benchmark's expectations.

# Session 2026-12-24 16:30 WAT · TRU-07 · G2 (the two defects of US-18)

## Session summary
- What changed: (1) a write that is not governed and that a CONFIRM rule asks about gets an approval packet from the pack's own texts (`cmd/core/wire_decisions_confirmed_terms.go`, `trust/approvalpacket/labels.go`), so its ACCEPT can be stored and is bound to what the person was shown. (2) A late ACCEPT that is refused is explained by the pack's sentence for the new state (`explanation/factsource/rowreader`), and the reason codes come back in `orchestrator.Result.ReasonCodes` with or without a sentence.
- Why: A1967, A1597: a late confirmation is refused with a plain reason and the new state, and the confirmation of a reference shows the exact action.
- Risks, and how they are contained: no action is named in code; the rule holds for every such write. A pack that gives texts it may not give (no rule, a governed write, a financial consequence, an undeclared capability, an empty or unknown member) is not used. A pack with no texts behaves as before.
- Tests added (US-18; REQ-TRU-009, REQ-TRU-015; INV-03, INV-14, INV-17, INV-25; A897, A1597, A1967): `us18_variants_test.go` (six, on PostgreSQL), `wire_decisions_confirmed_terms_test.go`, `TestALateConfirmationIsExplainedByTheNewStateOnly`, `TestARejectGivesItsReasonCodesWithAndWithoutAText`.
- Regression cases added: the two tests of `test/TRU-07-us18-open-defects`, taken over with their commits (`us18_open_defects_test.go`), red before and green after, no assertion changed. That branch need not merge.
- Debt entries: none. Conflicts raised: none. The mismatch with BEN-POL-0007 above stands.

## Every variant of US-18
| Variant | Test |
|---|---|
| stale (the evidence changed) | `TestUS18ALateAcceptOfThePacksOwnConfirmationIsRefusedAndExplained`, `TestUS18TheUserWhoseAcceptIsRefusedIsToldTheNewState` |
| reversed | `TestUS18AnAcceptGivenBeforeAReversalGivesNoGrantNoDispatchAndARecordedRefusal` |
| replayed | `TestUS18ThePacksOwnConfirmationShowsTheExactActionAndActsOnce` |
| expired | `TestUS18AnExpiredRequestTakesNoAccept` |
| another person's | `TestUS18AnotherPersonsAcceptIsRefusedAndLeavesTheRequestOpen` |
| two at once | `TestUS18TwoAcceptsAtOnceActOnce` (also with `-race`) |
| no text in the pack | `TestUS18ARefusedAcceptWithNoPackTextShowsNothingAndRecordsItsReasons` |

## Audit
| done_when item | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| US-18 passes | the refusal, no grant, no dispatch | the explanation, the pack's own confirmation, every variant | the pack's words (below) |
| Any mismatched hash gives no grant | one test per bound hash | nothing | nothing known |
| G1 (A449) | not judged here | nothing | the gate is the founders' |

## What the pack must give (its owner; not changed here, A1053)
| Key | File | Absent |
|---|---|---|
| `confirmed.<capability>.{on_approve, on_decline, reason_code, connector_tier}` | the packet labels file; its schema needs a new major, and `tools/packcheck` must allow it | the ACCEPT is refused (503), nothing is written |
| `<no-write outcome>/REJECT_CONFIRMATION_BINDING_MISMATCH_<CLASSIFICATION>`, one per state | the templates of each language | the refusal shows no text |

The words in `cmd/core/testdata/us18_texts.json` are synthetic test words, not proposals the pack has approved.

## Overlap
- noema#1610, #1629 and #1637 change the confirmation path in other files. TRU-23 adds a refusal `APPROVER_NOT_ELIGIBLE`, also `NOT_AUTHORIZED` and also naming a request: before it is composed it must store what tells it apart, or the person would be told that the facts changed.

## QA
- Red: `the user is told "", want an explanation that shows the new state`; `status 503, 0 CONFIRMATION_RECEIVED events; want 202 and 1`.
- Hand mutants, each killed: a late refusal explained without the request; any reason with a request explained as one; the state left out of the key; texts for a write no rule names, for a governed one, for one with a financial consequence, for an undeclared one; the packet as a monetary one; an empty tier; an unknown member; the reason codes dropped. One survived: dropping the check for a capability with no consequence profile at all (`d.ConsequenceProfile == nil`). It is the guard against a nil read; no test pack has such a capability.
- Wrong tenant: the store's own tests (`trust/trustpg2`); not repeated in the composed rig.

## Pre-work for the next agent
- Exact next step: the pack owner adds the two rows above; then run `go test -run US18 ./cmd/core` with the pack's words in place of the test's.
- Open questions (owner): the words (Founder); the tier of the connector that carries the reference (the connector's qualification record).
- Files to read first: `cmd/core/us18_rig_test.go`, `cmd/core/wire_decisions_confirmed_terms.go`.
- Do not touch: the benchmark's expectations.

# Session 2026-12-25 03:10 WAT · TRU-07 · G2 (the late answer names its payment)

- What changed (PR links): noema#1763. The world of the US-18 tests now answers the read of the story's payment with the pack's own fact kinds, and the test sentence names the payment.
- Why: a sentence that names no fact is kept as a claim bound to nothing, which the scorer reads as `FALSE_CERTAINTY` (A1641). The pack's draft sentence (noema#1782) now names the payment, so these tests must have one.
- Tests added: the US-18 test counts the claim bound to a KNOWN fact (INV-13). Red `aeba01556`, seen failing locally: the explanation is blocked, `SLOT_UNRESOLVED`.
- Risks: none for the core; only tests changed.

# Session 2026-12-25 15:02 WAT · TRU-07 · G2 · EL's findings on noema#1779

## Session summary
- What changed (noema#1830): a packet label file of an unknown version is refused by its version (`b438bd9bf`, `19c1314bb`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.

# Session 2026-12-26 17:20 WAT · TRU-07 · G2 · the benchmark's approval values stop at the benchmark (A2274)

## Session summary
- What changed (noema#1830): a core refuses to start when the longest life of an approval token is 300 seconds and the clock difference 60 seconds together, unless its run profile is `bench` or `test` (`cmd/core/approval_profile.go`). Those two are the values a Founder approved for the synthetic benchmark (OD-P-339, docs#447). Each alone is allowed: it may be a value a Founder later chooses for a real tenant.
- Why: A2274; AGENT-16. The reading follows noema#1884 for the operator's values (A2236).
- Tests: `cmd/core/approval_profile_test.go`. Red `931642599`, seen failing locally; green `bf35d7a05`. Red not observed in CI: this pull request conflicts with its base until the integration pass, so no job runs on it.
- Risk: a deployment that is told no profile is treated as deployable, so it refuses them. That is the safe side.
- Debt entries, conflicts: none. Open question: OD-P-340, how an enterprise's own approval channel learns the binding hash (docs#447).

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: the green commit above.

# Session 2026-12-26 17:50 WAT · TRU-07 · G2 · a late approval of a correction that is already reversed (US-18)

## Session summary
- What changed (PR links): noema#1830.
  - A person approves a correction, and the payment is reversed before the approval arrives. T10 froze the target and handed the matter to a person, so T13 never refused the late approval by name. T10 now asks the Confirmations port whether a person accepted this very intent for other evidence (`trust/intake/late_accept.go`, `ConfirmationPath.LateAccept`), keeps the refusal and goes on. The policy is still asked, for the basis and its layer. T13 refuses.
  - The refusal's text is looked up under the pack's name of the new state. It was looked up under the core's name, so no pack's sentence for a reversal was ever found (`explanation/factsource/rowreader/source.go`).
- Why: PERD US-18 and J6 step 3 ("No grant; new decision references the old confirmation request; explanation shows the reversal"). Found by running BEN-POL-0007 on the live stack (SYNTHETIC). The composed tests missed it because their reconciler gave the state of before the reversal; it now gives the sealed one.
- What stays: PERD 23.3's table of what each step may end with is unchanged (T10 still ends only in ESCALATE). A contradiction, a policy that escalates, and a reversal nobody had accepted for go to a person as before (INV-20). No path here can reach a plan or a grant.
- Risks: a Confirmations port that cannot say is as before, an escalation; a routed pack whose port cannot say is an error. Both are closed.
- Tests added: `trust/intake/late_accept_test.go`, `orchestrator/portadapters/trust/late_accept_test.go`, `cmd/core/compose_packroute_late_test.go`, `cmd/core/approval_threshold_test.go` (US-18, REQ-TRU-009, INV-20, INV-25), `rowreader/source_test.go`. Red `85ed142c1` and `a7b41393d`, seen failing locally; green `9e99e7277` and `629a23915`. Red not observed in CI: this pull request conflicts with its base until the integration pass.
- Hand mutants: 17 of the new lines, 17 caught (one survived first, a refusal given for another reason; it has its test now).
- Debt entries, conflicts: none.

## Pre-work for the next agent
- Exact next step: SR's read of noema#1830.
- Files to read first: `trust/intake/late_accept.go`.
