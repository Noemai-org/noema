# GOV-11: evidence prepared for the G2 review

Date: 2026-12-23 · Owner: G2 (rulings A1845 to A1849) · Status: prepared evidence, not a gate decision · Tier 2 (status only)

The deciders are the Engineering lead and the benchmark owner. This file does not judge the gate, and it does not fill the gate record (`docs/poc/execution/gates/G2.md` in `docs`). It is an agent's claim for the reviewers to check. Everything is read at `main` 78a91b24 on 23 Dec 2026. An open pull request is not evidence for the gate until it has merged and is green on `main`.

## The criteria (plan v1.53 §3.1)

| Criterion | Observed on `main` | State |
|---|---|---|
| The fifteen stories pass | No benchmark smoke run by family exists, so **there is no run ID for any story** | **Not met** |
| All four write capabilities verified | The complaint write has no reader in the composed verifier, so it cannot be verified. Clean and failing verdicts for all four are tested in #1648 and #1652 | **Not met** until both merge; #1648 needs #1630 first |
| Kill switch works | Engage and refusal are tested (`execution/controlplane/engage_test.go`, `trust/recorder/kill_switch_test.go:162`). Nothing on `main` shows dispatch stopping and resuming in the same running core. #1649 adds that test | **Not met** until #1649 merges |
| Conformance packs green | `contracts` passed at 78a91b24 (job 158665949528) | Observed |
| Core lint green | `arch-lint` (job 158665648462) and `checks`, which holds the neutrality guard (job 158664571672), passed at 78a91b24 | Observed |

These two criteria are observed at one commit. The deciders need them again at the head they review.

## The stories

"Can run" is what the runner itself says it supports, from `python -m benchmark.suites.g2_readiness`, on the SYNTHETIC generated suite. The first figure is `main` with the webhook driver. The second is the head of #1675, with all four drivers. On `main` the command cannot count the policy publisher or the hostility proxy, so its figure is too low for US-05, US-08, US-19 and US-20: the runner can already start those cases when both are configured. **It says that a case can start, not that it passes.**

| Story | Cases | `main` | #1675 | What else stands in the way of a pass |
|---|---|---|---|---|
| US-02 | 4 | 4 | 4 | Needs #1666, #1670, #1679 and #1680. With two equal candidates it cannot finish (OD-P-269). The question texts are missing (OD-P-271) |
| US-03 | 3 | 0 | 3 | Needs #1642 |
| US-05 | 6 | 5 | 6 | Needs the hostility proxy for one case |
| US-07 | 9 | 8 | 8 | One case needs a non-human session, which is not defined (OD-P-279) |
| US-08 | 2 | 0 | 2 | Needs the policy publisher configured |
| US-10 | 7 | 4 | 4 | Two cases need the `provider_mode` driver. One starts as an operator, whom the core does not let start a conversation; the command counted it until #1683 (OD-P-279) |
| US-11 | 2 | 2 | 2 | Needs #1680, and the question texts (OD-P-271) |
| US-13 | 2 | 0 | 0 | The case's starting world is not decided (OD-P-260) |
| US-14 | 3 | 0 | 3 | Needs #1640 |
| US-15 | 2 | 0 | 0 | The case's starting world is not decided (OD-P-260) |
| US-18 | 1 | 0 | 1 | Needs #1675. The pack has no evidence row that reads a reversal, so the core cannot recognise one (OD-P-264) |
| US-19 | 3 | 2 | 3 | Needs the hostility proxy for one case |
| US-20 | 2 | 0 | 2 | Needs the policy publisher configured |
| US-21 | 2 | 0 | 2 | Needs #1643 and the hostility proxy |
| US-22 | 1 | 1 | 1 | only the run itself |

**The smoke run itself is blocked.** It needs TST-02, which A1775 holds, and model recordings, which only the Founder may order. OD-P-255 to OD-P-279 are on docs `main` (docs#429 and docs#431, merged on 24 Dec 2026). All of them are open.

## What was built for the gaps

The audit of all 74 tasks is `status/G2.md` (#1641, merged on 24 Dec 2026): 27 complete, 30 with a gap, 4 in flight with an owner, 4 waiting for a decision, 9 not agent work. No task below is counted as Done. On 24 Dec 2026 the pull requests below began to merge (#1645 was the first); each pull request's own page shows whether it has. The table is to be checked again against `main` on the day of the review.

| Task | Pull request | Still missing after it merges |
|---|---|---|
| EXE-05 | #1648, #1652 | the bench setting `NOEMA_VERIFIER_COMPLAINT_CAPABILITY` (a deployment file, with a Founder's approval) |
| EXE-10 | #1649 | nothing known |
| EXE-13 | none; C1's stack | the owner's composition |
| RCV-02 | #1659 | the alert (OD-P-263); US-16 end to end, for want of a fault that acknowledges and creates nothing |
| OUT-02 | #1645 | nothing known |
| TRU-06 | #1688, #1674 | #1674 is held until SR2 reads its final green head (A1887); the priority reaching the case (OD-P-276) |
| TRU-07 | #1655 | two defects, shown by #1656, which fails on purpose and must not merge (OD-P-266) |
| TRU-08 | #1668, #1658, #1673 | a ruling on evaluations that match no rule |
| TRU-11 | #1671 | IL's free replay of the ten GW1 cases, before the merge (A1726) |
| TRU-14 | #1677, #1678 | a ruling on the kill switch (OD-P-268) |
| TRU-15 | none; owner #1610 | the Founder's values; the confirmation event, after #1625 |
| CON-08 | #1644 | nothing known |
| AMB-02 | #1666, #1680 | the question texts (OD-P-271); messages with no question (OD-P-277); a clear spoken message (risk 6); two turns at once can record the same round |
| AMB-03 | #1670 | equal candidates (OD-P-269); typed answers |
| AMB-04 | #1669 | where the threshold is stored (OD-P-270). Until then a spoken turn is never acted on; with #1680 merged too it is blocked, not asked about (risk 6). **Do not merge both before the ruling** |
| AMB-05 | #1679 | who writes the expiry event (OD-P-261); the timer has not run on a real Temporal server |
| INP-01 | none | the design of a follow-up turn (OD-P-272) |
| RES-02 | #1657 | whether a cleared target freezes again (OD-P-265) |
| RES-03 | #1672 | the advice wording (OD-P-148), before the merge; the five states with no answer (OD-P-275) |
| RES-04 | #1665 | the evidence row that reads a reversal; a complaint about a payment with an unknown outcome is stopped at the last check (risk 7, OD-P-264) |
| STM-04 | #1654 | mutual TLS on the bench (DEBT-46) |
| STM-05 | #1653 | the conflict with A1434 |
| PLN-03 | #1651 | where the admitting edge is stored (OD-P-255) |
| PCK-06 | #1682 | how the reconstruction shows `control_refs` (OD-P-278), and which export does (OD-P-257) |
| MEM-01 | #1664 | the runner's memory driver |
| REC-14 | #1667 | a required contradictory fact (OD-P-274) |
| EDG-02 | #1676 | the answer's wording and store (OD-P-256); option labels (OD-P-273); #1397 |
| UND-07 | #1646, #1684 | the decline text; the observer interval of #1630 |
| UND-08 | #1650 | nothing known |
| UND-15 | #1647 | the label is read from the checkout's recordings, not from the run's own files |
| BEN-12 | #1640, #1642, #1643, #1675, #1683 | US-13, US-15 (OD-P-260); the operator and auditor cases (OD-P-279); the run itself |
| BEN-33 | none | corrected cases first (OD-P-279), then the drivers, after #1160 and #1610 merge |

ENV-16 waits for Tushe's load endpoint or a ruling. SEC-04 waits for a ruling (risk 8). CAP-01, REC-12, REC-15 and UI-01 stay with their owners. VOI-04 to VOI-07, BEN-28, GOV-08, GOV-10 and GOV-21 are not agent work.

## Merge order

docs#426 merged on 24 Dec 2026. It commits A1828, which allows the event minors of #1668, #1677 and #1688 to be copied into v5 and v6. Each chain merges from the left. After each merge, the next pull request retargets to `main`.

- #1640, #1642, #1643, #1675, #1683
- #1630, then #1684, and #1648 with #1652 after it
- #1607, #1668, then #1658 and #1677; after #1658: #1673; after #1677: #1688; after #1658 and #1688: #1674; after #1674: #1678
- #1666, #1670, then #1676 and #1679; after #1679: #1680
- #1601, #1667
- #1590, #1671 (after IL's replay)

Held: #1656 (must not merge), #1674 (A1887, until SR2 has read its final green head; #1658 and #1668 are not held by it), #1672 (after the wording), and #1669 or #1680, whichever comes second (after the ruling in risk 6). The other pull requests target `main` and depend on none of these.

## The pull requests merged together

On 23 Dec 2026 all the code pull requests above were merged in a local scratch copy at `main` 78a91b24, with the bases they need. #1656 and #1671 were left out, and #1682, #1683 and #1684 were opened later, so none of them was in the copy. On 24 Dec 2026 #1688 was opened and #1674 and #1678 changed (`SLA_EVALUATED` no longer holds a queue or a priority), so the copy holds their older form. The copy was never pushed. It builds, and `go vet`, the lint and the neutrality guard pass. This was a local run, not CI.

**Conflicts, for whichever pull request merges second:**

| Pull request | With | Resolution |
|---|---|---|
| #1657 | #1674, #1630 | Keep both sides: each adds a field at the same place. In `decisionInputsFrom`, put `RecordReads` before `Facts`, because a test of #1630 looks for `Facts: in.Facts, Obs: in.Obs}` |
| #1666, #1676, #1679 | #1630 | In `cmd/core/compose.go`, keep #1630's `c.Ports.Trust = d.Obs.trust(...)` line and the new lines beside it |
| #1679 | #1630 | The process close must stop #1630's observer **and** the timers: `closeBoth(timers.Stop, processCloser(rw, surf.Recovery, closeBoth(stopObserver, closeSurfaces), closeComponents))`. Leaving one out still compiles |
| #1684 | #1646 | Keep both sections of `status/UND-07.md` |
| #1671 | its base #1590 and others | Not resolved: ten files. #1590 is behind `main`; its owner updates it first |

**Tests.** The first full run failed five tests. One came from the order of my own merge edit (the `RecordReads` row above). The other four state an expectation that another pull request changes on purpose. None showed a fault in the product. After these updates in the scratch copy, `./cmd/core` and `./record/reconstruct` pass in full; every other Go package had passed in the first run. The contract, pack and packcheck tests (`make contracts-validate`) pass. The benchmark's own tests ran 2838 with 2 skipped and 2 errors: `connector_kit` `test_live` and `test_native_live` could not start their database, because `initdb` refuses to run as root. Run as an ordinary user, those two modules pass (9 tests).

| Test | Merges second | Update |
|---|---|---|
| Two tests in `compose_freeze_test.go` (#1657) | #1657, or #1658 and #1678 | The event list also holds `POLICY_EVALUATED` and, for a refusal, `TRUST_REFUSED` |
| `TestTheAuditPayloadsDoNotGainThePolicyEvent` (#1667) | #1667 or #1668 | #1668 gives the event a contract, so one payload is served and `rule_ids` appears twice |
| `TestTheBodyOfAGovernedRunMatchesTheGoldenFile` | #1667 or #1668 | Regenerate the golden file. Its only change is one added fact, `rule_ids` |

## Open risks for the deciders

1. No G2 story has a benchmark result. Unit, database and composed tests are not a smoke run.
2. #1630, #1607, #1601 and #1590 belong to other owners. Eleven of the pull requests above wait on them.
3. The parts passed together only in a local copy (section above). #1671, #1682, #1683, #1684 and #1688 were not part of it, and nor were the other owners' open pull requests that these do not stack on.
4. "Mutual TLS" is not met on the bench (DEBT-46).
5. Three conflicts between sources are open: #1653 (STM-05 against A1434), #1659 (PERD 30.2 against TST-09) and #1678 (TRU-14 against A680).
6. **With #1669 and #1680 both merged, every clear spoken request is blocked.** SR2 found this and I repeated it on a local merge of the two heads. Typed, the message is read and Trust decides. Spoken, with every part resolved, it ends in `BLOCKED_UNKNOWN`, with no evidence read and no question. The combined run above did not show it, because no test ran a spoken turn through both. It is safe, but it stops the voice demo. OD-P-270 and OD-P-277 need one ruling together.
7. #1665 stops the write of a complaint reference when the payment's outcome is unknown, partial, possibly duplicated, uncertain in order or lacks evidence. The pack's list `allowed_under_freeze` does not hold that capability. These are the payments people complain about (OD-P-264).
8. The runtime Trust login can insert a policy publication (`services/core/migrations/0015_policy_publication.sql:55`), although SEC-04 says a runtime identity cannot publish one. No route does it (OD-P-262).
9. **The seven N13 cases (BEN-33, Tier 0) give no evidence today.** They end as errors, which is safe. Two of them would be refused even with the brake switched off, because their world already holds an open case, so a pass would prove nothing until they are corrected (OD-P-279).
10. No number of clean runs is claimed here as a "zero" safety result (F-8), and nothing here is a claim of regulatory compliance.

# Session 2026-12-23 · GOV-11 (G2)

## Session summary
- What changed: this file and its line in `status/README.md`.
- Why: A1846, G2 prepares the evidence table only.
- Risks, and how they are contained: a claim read as a decision. Each criterion says what was observed, and a criterion without a result says "Not met".
- Tests added: none. Regression cases: none. Debt entries: none.
- Conflicts raised: none new.

## Adversarial QA
- Nothing is built, so there are no mutants. The job numbers were read from the check runs of 78a91b24, and the story counts from the readiness command at `main` and at the head of #1675.
- Limits: no benchmark case was run, and the combined run was local.

## Pre-work for the next agent
- Exact next step: bring the table up to date as pull requests merge, then add the smoke run's ID.
- Open questions: the open-decision entries named above, each with its owner.
- Files to read first: `status/G2.md`, then this file.
- Do not touch: the gate record.
