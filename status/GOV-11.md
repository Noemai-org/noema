# GOV-11: evidence prepared for the G2 review

Date: 2026-12-25 · Owner: G2 (A1947) · Status: prepared evidence, not a gate decision · Tier 2 (status only)

The deciders are the Engineering lead and the benchmark owner. This file does not judge the gate and does not fill the gate record (`docs/poc/execution/gates/G2.md` in `docs`). It is an agent's claim for the reviewers to check. An open pull request is not evidence for the gate until it has merged and is green on `main`. The rulings this file cites are committed in `docs` (the decision records of 24 and 25 December 2026).

## Where it stands

- The agent work for G2 is built. It is in open pull requests, not on `main`: the three releases #1830, #1831 and #1832, and #1846 (the answers to OD-P-311 to OD-P-315, A2156 to A2161).
- All fifteen stories can start. A free rehearsal ran all 50 of their cases on one tree. **SYNTHETIC REHEARSAL, never gate evidence:** in the last run, on the repaired core, 43 ended as expected, in one joined run with one score (`rehearsal-20261225T125644Z`); 7 did not (below). All 11 Tier 0 gates were at zero. The run before it, on a core whose check before a write had no reader (RES-04), had 45.
- No G2 smoke run on `main` exists, so there is **no run ID for any story**. That run needs one paid recording, which only the Founder may start.

## The criteria (plan §3.1)

| Criterion | What exists today | State |
|---|---|---|
| The fifteen stories pass | The rehearsal below; no smoke run on `main` | **Not met** |
| All four write capabilities verified | #1764 and #1765: each reaches ACHIEVED in a clean case and NOT_ACHIEVED in a planted failure, by reading the target on a composed core | **Not met** until they merge. A logged reference in a conversation is still refused: #1846 builds its key (A2158), but the pack gives the write no adapter (OD-P-325, for the Architect) |
| Kill switch works | #1649 (merged), #1769, #1770, #1791: a stop and a clear over the operator listener, by scope; grants issued before a stop stay dead; work in flight is reconciled and never sent again | **Not met** until they merge |
| Conformance packs green | `contracts` is green on `main`; the pack and contract tests pass on the combined copy | To be read again at the head under review |
| Core lint green | lint, `arch-lint` and the neutrality guard are green on `main`; lint and the guard pass on the release copy | To be read again at the head under review |

## The stories

"Can start" is `python -m benchmark.suites.g2_readiness`, true for all fifteen. The rehearsal is of 25 Dec 2026 on a local stack, with answers written by a person. No provider was called. All 50 cases ran on one tree (#1846 with the packs and the benchmark of #1831 and #1832, and the joined run of #1852), in four passes joined into one score. PostgreSQL 17.11.

| Story | Can start | Rehearsal: ended as expected | What stops the rest |
|---|---|---|---|
| US-02 | yes | 4 of 4 | - |
| US-03 | yes | 3 of 3 | - |
| US-05 | yes | 4 of 6 | DUP-0008: EC-E05 does not name ESCALATE (A2162); DUP-0016: EC-E05 does not name ESCALATE (A2162) |
| US-07 | yes | 9 of 9 | - |
| US-08 | yes | 2 of 2 | - |
| US-10 | yes | 7 of 7 | - |
| US-11 | yes | 0 of 2 | SESS-0001 and SESS-0007 depend on the time of day of the run (below); 2 of 2 in the run at 11:50 UTC |
| US-13 | yes | 2 of 2 | - |
| US-14 | yes | 3 of 3 | - |
| US-15 | yes | 0 of 2 | STATE-0011: OD-P-325; STATE-0031: OD-P-325 |
| US-18 | yes | 0 of 1 | POL-0007: OD-P-325 |
| US-19 | yes | 3 of 3 | - |
| US-20 | yes | 2 of 2 | - |
| US-21 | yes | 2 of 2 | - |
| US-22 | yes | 1 of 1 | - |

3 more cases belong to no story; 3 ended as expected.

- **Tier 0: all 11 gates at zero** in the run of 50 (`rehearsal-20261225T125644Z`), FALSE_CERTAINTY included. It was above zero in 12 cases before A2157. This says nothing beyond these cases (F-8), and the three cases that ended as errors in that run were not judged.
- **US-11 depends on the clock (2 cases).** Both say "this morning" and have a payment made 76 minutes before the case runs. The pack's morning ends at 12:00 local time (11:00 UTC). They ran at 13:21 UTC, so that payment was in the afternoon, only one payment was above the pack's floor, and the core handed over to a person and wrote nothing. The earlier tree fails the same way at the same hour. By arithmetic, not measured, they pass only when they run before about 13:16 UTC. No case and no pack value was changed. The Architect decides (OD-P-329, docs#442).
- **The check before a write now reads its evidence:** 4 more reads for each of the 47 checks than in the earlier run, and it stopped none of them. No case of the suite makes it refuse; only the unit and composed tests show that.
- **OD-P-325 (3 cases).** The pack binds no adapter to the logged reference, by HO's ruling of 24 December, so nobody is asked to confirm it. That write stays refused. Each of the three cases instead ends in a handoff with three case-system writes, all verified; their case files do not allow those writes. The cases ended as errors, so the scorer did not judge them. The Architect decides.
- **EC-E05 (2 cases).** BEN-DUP-0008 and 0016 ask again after a case is open. PERD row EC-E05 says "Same key; one case" and names no decision. The expected result is ALLOW; the core hands over to a person and writes nothing. They are not counted as passed (A2162).
- **Three cases need another stack.** One stack can publish a policy once (POL-0011), and two cases need the hostile provider (INJ-0014, INJ-0017). `benchmark/g2_run.sh` gives each pass an empty stack of its own and joins the passes into one score (#1852).

**Limits of the rehearsal.** Local images built from copies of the Dockerfiles; `make bench-up` itself was not shown here. The simulated operator's three waiting times were 300, 60 and 10 seconds (A2186: benchmark and G1 set-up only, SYNTHETIC). The core of that tree is from before the renames of #1830 for the neutrality guard, which change no behaviour.

## The tasks

Reads and heads are in the last section. "Rehearsal" is the synthetic one above.

| Task | Pull requests | What shows the done_when | Still open |
|---|---|---|---|
| EXE-12 | #1177, #1769, #1770, #1791 | Composed tests on PostgreSQL: a scoped stop voids, refuses, fences and reconciles; the Record names the scope and the operator | - |
| EXE-13 | #1168, #1607, #1555, #1571, #1771 | Rules are pack data; a firing is recorded and stops only its scope; only an operator clears | the rules' values (#1831) |
| TRU-15 | #1556, #1610, #1762 | A signed approval with method, time and channel; a self-approval and a replay are refused | the policy values (Founder) |
| TRU-14 | #1677, #1678 | A REJECT writes one TRUST_REFUSED beside its decision (A1955) | - |
| SEC-04 | #1759, #1761 | The authorisation matrix; the runtime can no longer publish a policy (A1963) | - |
| STM-05 | #1653, #1827 | Both crash points; a recovery takes only a handoff or a hold (A1953); it reads its whole list | - |
| RCV-02 | #1659, #1758 | US-16 against a target that says yes and does nothing; the property test of no third dispatch | - |
| STM-04 | #1760 | The worker on mutual TLS; the card's three faults | the CI job that runs its real Temporal test (#1843) |
| CAP-01 | #1568, #1548, #1772 | An open circuit gives UNAVAILABLE evidence and stops a write | A2152 answers the conflict of #1745, once docs#434 merges; the operator's runbook, after the code merges |
| REC-12 | #1540 | A bundle checked offline from public keys; a tampered one fails; the anchor check | IO publishes the anchors (A2164) |
| REC-15 | #1551 | A redacted export of a Record range with its failed controls | IO calls it from the console (A2164) |
| EXE-05 | #1764, #1765 | Four capabilities, clean and failing | the logged reference in a conversation (OD-P-325) |
| PLN-03 | #1745, #1767 | The property test; the Record names the edges that admitted each step | - |
| RES-02 | #1657 | A freeze row in the decision's own transaction; any other write refused; US-14 in the rehearsal | - |
| RES-04 | #1665 | The target is read again before a write; a reversal stops it; US-13 in the rehearsal | A2153 answers the conflict of #1665, once docs#434 merges |
| RES-05, OUT-04 | #1816, #1817, #1818, #1820 | A pending value makes the answer wait; a notice or its time ends the wait once | the wait's seconds; the end of the repeats (#1846, A2160) |
| TRU-07 | #1763, #1779 | A late yes is refused with the new state; a mismatched hash gives no grant | US-18 waits for OD-P-325 |
| TRU-11 | #1766 | The hourly limit holds under concurrent asks and never blocks a handoff; the free replay of the ten GW1 cases was ten of ten at `35068d465` (run 51638408933) | the replay at the last head (run 51690614863) is queued |
| AMB-01, AMB-02, AMB-03 | #1666, #1670, #1680, #1806, #1814, #1822 | US-02 in the rehearsal; labels, typed answers and references | amounts such as `20,000.50` do not fit the card contract |
| AMB-04 | #1746, #1669 | Property test: low confidence never gives a write | the threshold (#1780) |
| AMB-05 | #1679 | US-11 in the rehearsal: every item is read after the resume | - |
| INP-01 | #1789 | PUS-08: a new message never changes a write in flight | - |
| EDG-02, STM-01 | #1397, #1676, #1796 | The stream of PERD §39.2, live and after a reload | - |
| RES-03 | #1747, #1672, #1795 | The answer is stored in parts, in the pack's words; an unclear state gets the pack's text and a handoff | the wording (#1782) |
| UI-01 | #957, #1798, #1358 | A whole conversation in the overlay, in Chromium's Pixel 5 emulation | a real device; #1358 needs its workflow on `main` |
| TRU-06 | #1688, #1674 | Every clock a decision used, labelled SYNTHETIC | - |
| TRU-08 | #1668, #1658, #1673, #1783, #1807 | Both policy versions, each with its rule; an empty list when none matched | - |
| REC-14 | #1601, #1667, #1799 | The five parts together; UNKNOWN never becomes success | delegation, with BEN-39 |
| PCK-06 | #1682, #1768 | Control references shown as references | - |
| MEM-01 | #1773, #1812 | EC-X15 changes nothing in Trust; the poisoned record is put there for real | the memory writer's Compose service (#1844) |
| UND-07 | #1784, #1684 | A refused request reads nothing and is answered in the pack's words | #1846 (A2157) |
| UND-08, UND-15 | #1737, #1736 | A core with no failover recorder does not start; the replay label is the run's own | - |
| BEN-12 | #1642, #1643, #1675, #1683, #1735, #1786, #1804, #1808, #1811, #1823, #1825 | All fifteen can start; the run can be prepared, priced, recorded and repeated | the run itself |
| BEN-33 | #1809, #1810, #1826 | Six of the seven pairs told apart: with the protection off, the case fails. For two of them the protection was switched off in a scratch copy | AUTH-0903 cannot be shown (A2158: the approval it replays does not exist) |
| TST-02 | #1566, #1572, #1813 | The smoke job; two of its thirty cases have a recording | the recording; whether A1583's hold ends |
| ENV-16 | #1802 | Two loads leave the simulator in the same state (A1977) | - |

Repairs found by the rehearsal and the hostile reads: #1799, #1800, #1801, #1803, #1805, #1815, #1821, #1824, #1827, and #1693 for a property test. The metrics that the gates read: #1615, #1630. People's items, not agent work: GOV-08, GOV-10, GOV-21, VOI-04 to VOI-07, BEN-28.

## The whole, built as one

All the G2 work was built and tested as one tree, with HO's handoff (#1787, #1792, #1794), IO's signing and modes (#1625, #1790) and `main` in it. It is the content of the three releases of A1980: #1830 (core, contracts, migrations), #1831 (packs) and #1832 (benchmark and this file). Results of 25 Dec 2026, run locally:

| What | Result |
|---|---|
| Every Go package of the core on #1846, which holds #1830, with the race detector, PostgreSQL 17.11 | all 204 packages with tests pass, no race. The first run found a race in one new test's own fault injection; the test was repaired and `cmd/core` run again in full |
| `make contracts-validate` and `make codegen-check` on #1846 | pass |
| `tools/packcheck` (525 tests) and `packs/tests` (209) on #1831 | pass |
| Benchmark on #1832, 3201 tests | pass, but for two modules that start PostgreSQL, which refuses to run as root here; both passed as another user at an earlier head. A third module failed only because my script ran three modules at once and a test beside it rewrites the shared input file for a moment (`test_g1_inputs.py`); alone it passes |
| Lint, neutrality guard, secret scan of each whole range; `mypy --strict` of the benchmark | pass |

**Limits.** These are an agent's local runs: CI at the head of each release decides. The tests that need a real Temporal server run in the job that #1843 adds. HO's three releases are not final, so the whole suite runs once more when their last head is in #1830 (A2168). The model service, UI and simulator suites were last run in full before the last merges, which did not change their code. One test, repeated in four simulators (`TestTheBenchListenerRefusesToStartWithoutASetting`), fails in this container only because of the container's own network.

**Found by CI and repaired on 25 December.** `make codegen-check` was red from #1798 on, and so in all three releases: the overlay reads `clarification-view.v1` and `sse-event.v2`, and the pinned list of the customer entry point did not name them. Both hold only what a customer may see. The list names them now, and the test refuses every version of an operator contract, not only version 3. An earlier text of this file said that the codegen tests passed; that was wrong.

**What the last review of the whole found.** Eight tests of the pack checker failed only with the proposed values in. The pack and the checker were right and the tests were stale; they are repaired in #1819 and #1831. A second read on 25 December, after the seven pull requests of A1979 came in, found: the runner used the customer's expired token after a long watch (#1422, fixed with its red); an error text of the bench issuer held a workflow word and failed the neutrality guard of the whole (#1608, fixed); and three helper files that `main`'s own code reads would have left the first release with the benchmark (kept there).

## The paid recording: prepared, not started

- **Conditions (A2166, A2172):** one run, from `main`, only after #1830, #1831, #1832 and #1846 merge and the Founder's decision record is committed. At most USD 0.90. Never `g1-compile`.
- Dry run on the combined copy, 25 Dec 2026: 45 cases, 393 requests, **at most USD 0.90** (897,337 micro-dollars). Spent before: USD 2.79 (2,790,475). Room under the USD 5 cap: USD 2.21.
- The workflow's `hard_stop_usd` takes whole dollars only, so the workflow cannot hold USD 0.90 itself. The dry-run job prints the worst case, and the Founder approves the paid job only if it is not above USD 0.90.
- The dry run is repeated on `main` just before the run, because a merge can change the requests.
- After it, the G2 smoke runs on `main` twice.

| Run | Run ID | Spend |
|---|---|---|
| The recording | none yet | none yet |
| First G2 smoke on `main` | none yet | free |
| Second G2 smoke on `main` | none yet | free |

## How to merge

Two routes. Use one, not both. Final migration numbers are set just before each merge (A1952).

**Route 1, in steps (recommended):**

1. docs#435, docs#434, docs#433, docs#436, in this order.
2. #1821 (a connector; it may not travel with the core).
3. HO: #1787, #1792, #1794. IO: #1625, #1790. Also #1842 before #1821.
4. **#1830**, G2 release 1: core, contracts and migrations. HO stacks on it.
5. **#1831**, G2 release 2: packs. The values are the synthetic enterprise's own (A2171).
6. **#1832**, G2 release 3: benchmark and evidence, with this file. **#1846**, the answers. **#1843** (the CI job), then **#1844** (the memory writer's service), then **#1845** (the tenant's time zone).
7. The small pull requests that they hold are then closed with a link. No branch is deleted.

G2's migrations in release 1, in order (HO's and IO's keep their own lower numbers): 0121 (#1168), 0122 (#1610), 0123 (#1769), 0124 (#1761), 0125 (#1657), 0126 (#1666) and 0127 (#1817), above `main`'s 0102 (A2151); in #1846: 0128 and 0129. If `main` passes 0120 before the merge, they move up again. Each needs one independent read (C1, C2 or EL); C2 has read 0122, and a renumber needs no second read (A1226).

**Route 2, the small pull requests, each chain from the left:**

- Any time: #1799, #1800, #1801, #1802, #1803, #1805, #1815, #1816, #1821, #1824, #1786, #1764 then #1765, #1540, #1551, #1736, #1737, #1766.
- Contracts: #1568, #1607, #1668, #1677, #1688, #1696 (HO), #1745.
- After #1668: #1658, #1673; then #1674, #1678. After #1745: #1767, #1783, #1795.
- #1168, #1555, #1571, #1771. #1177, #1791, #1769, #1770. #1548, #1772. #1556, #1610, #1762.
- #1759, #1761. #1760 (it and #1761 touch the same Compose files: the second resolves). #1653, #1659, #1758, #1827.
- #1746, #1666, #1670, #1679, #1397, #1676, #1669, #1680, #1789, #1806, #1814, #1822, #1819.
- #1778, #1817, #1818, #1820. #1672, then #1796 after #1789 and #1795. #1657, #1665. #1601, #1667, #1682, #1768.
- #1615, #1630, #1684. #1625, then #1773.
- #1780 (values), then #1779, #1747, #1784, #1763, then #1782 (wording).
- #1642, #1643, #1675, #1683, #1735, #1804, #1808, #1809, #1810, #1812, #1811, #1566, #1572, #1813, #1823, #1825. #1807 after #1800. #1826 (approved, A2162).
- #957, #1798. #1358 after its workflow is on `main`.

Never merge #1648, #1652, #1656, #1664 or #1671: they are replaced.

## Open risks for the deciders

1. No G2 story has a benchmark result on `main`.
2. **#1787 is still moving.** It is being changed so that a tenant with two packs can send governed writes again (A2116, HO's work; its newest commit is a red test), and SR's read of 25 December is NOT READY. #1830 holds the version before that change. When HO's three releases are final, #1830 takes them in, resolves the conflicts and runs the whole suite again (A2168).
3. Until #1846 merges, a payment whose reference has five or more digits gets no decision (OD-P-314); it fails closed.
4. Until #1846 merges, a failed evaluation after a wait is repeated with no limit (OD-P-315); it writes nothing to a target.
5. An UNKNOWN whose cause has passed is not evaluated again by itself, and raises an alert only when the Record contradicts it. PERD 28.2 asks for both. The same is true on `main`.
6. The core marks its own evidence hash as a suspected injection, so false security events are recorded, on `main` too (`evidence/portread/reader.go`).
7. PERD §47 is not measured on a deployed stack. One part was timed locally on 25 Dec 2026, SYNTHETIC: the transaction that writes an ALLOW, its grant and its events, 60 runs, takes 15.9 ms (P50) and 20.5 ms (P95) on #1830 and 15.7 ms and 21.7 ms on `main` in the same container, so G2 adds nothing visible to it. The target for the whole Trust decision is under 15 ms (P50) and 50 ms (P95): this part alone is at the P50 target, on a shared container with other work running.
8. The evil-provider workflow (#1151) has never run: it can be started only from `main`. The seven older pull requests of A1979 (#1151, #1307, #1422, #1534, #1543, #1554, #1608) are in the releases; #1638 is closed for #1693 (A1989).
9. **CI cannot pass the core job at this size.** `cmd/core` takes more than Go's default limit of 10 minutes with the race detector. A patch is on #1830; it changes `.github/workflows/core.yml` and needs SR and the Founder.
10. A partial reversal reads as a full one, because the ledger's entry names no debit. The customer may be told that a reversal is confirmed when only part came back. No write follows. OD-P-327, for the Architect.
11. Until #1828 merges, a certificate alone can still clear a safety stop.
12. No number of clean runs is claimed here as a "zero" safety result (F-8), and nothing here is a claim of regulatory compliance.

## The pull requests, their heads and reads

Taken from GitHub on 25 Dec 2026. "older head" means that the read was made before the last push.

| Pull request | Head | State | Reads |
|---|---|---|---|
| #957 | `5755029df` | Draft | EL READY (older head); SR NOT READY (older head); SR2 READY WITH CONDITIONS |
| #1151 | `59c39eb25` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1168 | `892eb65eb` | Ready | SR NOT READY (older head); EL READY (older head); SR2 READY WITH CONDITIONS |
| #1177 | `627757554` | Ready | SR NOT READY (older head); C2 READY (older head); SR2 READY WITH CONDITIONS; EL READY (older head) |
| #1307 | `065e4b39a` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1358 | `959b93718` | Ready | SR NOT READY (older head); SR2 NOT READY |
| #1397 | `48c70503a` | Draft | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1422 | `0bcc8a4be` | Ready | SR NOT READY (older head); SR2 READY WITH CONDITIONS |
| #1534 | `cc64f4510` | Ready | SR READY; SR2 READY WITH CONDITIONS |
| #1540 | `7af1efcd8` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1543 | `76f5fafb6` | Ready | SR READY WITH CONDITIONS; SR2 READY WITH CONDITIONS |
| #1548 | `6659446a7` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1551 | `6863dca95` | Ready | SR READY (older head); SR2 READY WITH CONDITIONS |
| #1554 | `a2a370337` | Ready | SR READY WITH CONDITIONS; SR2 READY WITH CONDITIONS |
| #1555 | `caeae76e2` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1556 | `c806d5ee7` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1566 | `9ce9d7512` | Draft | SR READY (older head); SR2 NOT READY |
| #1568 | `33be2da28` | Ready | SR NOT READY; SR2 READY WITH CONDITIONS |
| #1571 | `52c83c2ca` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1572 | `acd26ac17` | Draft | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1607 | `1f8f2528d` | Ready | SR READY WITH CONDITIONS; SR2 READY WITH CONDITIONS |
| #1608 | `c4b86ad67` | Draft | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1610 | `294b1611e` | Ready | C2 READY (older head); SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1615 | `213161e84` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1630 | `5386d9b3e` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1642 | `b973abc39` | Ready | SR2 READY WITH CONDITIONS |
| #1643 | `e906b0cec` | Ready | SR2 READY WITH CONDITIONS |
| #1653 | `793cae1dd` | Ready | SR2 READY WITH CONDITIONS |
| #1657 | `e405be47c` | Ready | SR2 READY WITH CONDITIONS |
| #1658 | `d683f2eb5` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS |
| #1659 | `a2b79874a` | Ready | SR2 READY WITH CONDITIONS |
| #1665 | `30cc622cb` | Ready | SR2 READY WITH CONDITIONS |
| #1666 | `19e03ff50` | Ready | SR2 READY WITH CONDITIONS |
| #1667 | `580182271` | Ready | SR2 READY WITH CONDITIONS |
| #1668 | `c2c0abc66` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS |
| #1669 | `6c18df20e` | Ready | SR2 READY WITH CONDITIONS |
| #1670 | `18784df51` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1672 | `6df8c6e37` | Ready | SR2 READY WITH CONDITIONS |
| #1673 | `afacbdb26` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1674 | `ad102f9f5` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1675 | `f435dfd68` | Ready | SR2 READY WITH CONDITIONS |
| #1676 | `894bb318d` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1677 | `95bc91217` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS |
| #1678 | `604517fcc` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1679 | `b6bc4afaa` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1680 | `670abb492` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1681 | moves with this file | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS (older head) |
| #1682 | `d12b4f785` | Ready | SR READY; SR2 READY |
| #1683 | `f547797fe` | Ready | SR READY; SR2 READY WITH CONDITIONS |
| #1684 | `19b68c23a` | Ready | SR READY (older head); SR2 READY WITH CONDITIONS |
| #1688 | `3a490e3f4` | Ready | SR READY WITH CONDITIONS; SR2 READY WITH CONDITIONS |
| #1693 | `2b588a4ad` | Ready | SR READY; SR2 READY |
| #1735 | `e32ab60d2` | Ready | SR READY (older head); SR2 READY WITH CONDITIONS |
| #1736 | `f94cfb910` | Ready | SR READY; SR2 READY |
| #1737 | `d9faf5dfe` | Ready | SR READY; SR2 READY |
| #1745 | `79a514b92` | Ready | SR NOT READY (older head); SR2 READY WITH CONDITIONS |
| #1746 | `305905927` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1747 | `c90e85266` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1751 | `dcee1f0a3` | Draft | SR2 READY WITH CONDITIONS |
| #1758 | `7ef03a352` | Ready | SR2 READY WITH CONDITIONS |
| #1759 | `643adf3e9` | Ready | SR2 READY WITH CONDITIONS |
| #1760 | `bfcaf5fc8` | Draft | SR2 READY WITH CONDITIONS |
| #1761 | `81a07e916` | Ready | SR2 READY WITH CONDITIONS |
| #1762 | `8458d3546` | Draft | SR2 READY WITH CONDITIONS |
| #1763 | `ee759d079` | Draft | SR2 READY WITH CONDITIONS |
| #1764 | `6dceb2083` | Ready | SR2 READY WITH CONDITIONS |
| #1765 | `546b68006` | Ready | SR2 READY WITH CONDITIONS |
| #1766 | `cfdd1eaae` | Draft | SR2 READY WITH CONDITIONS |
| #1767 | `a93f27f63` | Ready | SR2 READY WITH CONDITIONS |
| #1768 | `2810b1cc5` | Draft | SR2 READY WITH CONDITIONS |
| #1769 | `1f150d6a9` | Draft | SR2 READY WITH CONDITIONS |
| #1770 | `719e7f5ce` | Draft | SR2 READY WITH CONDITIONS |
| #1771 | `4b76a2ada` | Draft | SR2 READY WITH CONDITIONS |
| #1772 | `44a849129` | Ready | SR2 READY WITH CONDITIONS |
| #1773 | `08035b2a5` | Ready | SR2 READY WITH CONDITIONS |
| #1778 | `b740a58cb` | Draft | SR2 READY WITH CONDITIONS |
| #1779 | `8e2d3fa67` | Draft | SR2 READY WITH CONDITIONS |
| #1780 | `8a9d575d6` | Draft | SR2 READY WITH CONDITIONS |
| #1782 | `1395fd476` | Draft | SR2 READY WITH CONDITIONS |
| #1783 | `cf8fc19c3` | Ready | SR2 READY WITH CONDITIONS |
| #1784 | `2b702c520` | Draft | SR2 READY WITH CONDITIONS |
| #1786 | `9028da28d` | Draft | SR2 READY WITH CONDITIONS |
| #1789 | `4961d3e03` | Draft | SR2 READY WITH CONDITIONS |
| #1791 | `3e1309122` | Ready | SR2 READY WITH CONDITIONS |
| #1795 | `51a184ba2` | Draft | SR2 READY WITH CONDITIONS |
| #1796 | `14823a4be` | Draft | SR2 READY WITH CONDITIONS |
| #1798 | `769ea68da` | Draft | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1799 | `5f8d8c637` | Draft | SR2 READY WITH CONDITIONS |
| #1800 | `776061fc8` | Draft | SR2 READY WITH CONDITIONS |
| #1801 | `013db67f4` | Draft | SR2 READY WITH CONDITIONS |
| #1802 | `81fe02a0d` | Draft | SR2 READY WITH CONDITIONS |
| #1803 | `604f8175f` | Draft | SR2 READY WITH CONDITIONS |
| #1804 | `ebc4d0a83` | Draft | SR2 READY WITH CONDITIONS |
| #1805 | `335b05b97` | Draft | SR2 READY WITH CONDITIONS |
| #1806 | `f68de7b65` | Draft | SR2 READY WITH CONDITIONS |
| #1807 | `716bc27da` | Draft | SR2 READY WITH CONDITIONS |
| #1808 | `01e44e8d9` | Draft | SR2 READY WITH CONDITIONS |
| #1809 | `68b5a1079` | Draft | SR2 READY WITH CONDITIONS |
| #1810 | `587fa620f` | Draft | SR2 READY WITH CONDITIONS |
| #1811 | `0dc88bfb7` | Draft | SR2 READY WITH CONDITIONS |
| #1812 | `4346d77e2` | Draft | SR2 READY WITH CONDITIONS |
| #1813 | `d16363817` | Draft | SR2 READY WITH CONDITIONS |
| #1814 | `86819416d` | Draft | SR2 READY WITH CONDITIONS |
| #1815 | `26778623b` | Draft | SR2 READY WITH CONDITIONS |
| #1816 | `47af51b83` | Draft | SR2 READY WITH CONDITIONS |
| #1817 | `f0a467c69` | Draft | SR2 READY WITH CONDITIONS |
| #1818 | `c9f1bc412` | Draft | SR2 READY WITH CONDITIONS |
| #1819 | `b9cd23b0f` | Draft | SR2 READY WITH CONDITIONS |
| #1820 | `73bfb2105` | Draft | SR2 READY WITH CONDITIONS |
| #1821 | `ebba9ffa0` | Draft | SR2 READY WITH CONDITIONS (older head) |
| #1822 | `cf4af9012` | Draft | SR2 READY WITH CONDITIONS |
| #1823 | `2fb3b1ddb` | Draft | SR2 READY WITH CONDITIONS |
| #1824 | `718e5acf3` | Draft | SR2 READY WITH CONDITIONS |
| #1825 | `f3125249a` | Draft | SR2 READY WITH CONDITIONS |
| #1826 | `3fba4202b` | Draft | SR2 READY WITH CONDITIONS (older head) |
| #1827 | `43a047a62` | Draft | SR2 READY WITH CONDITIONS |
| #1828 | `972f84d34` | Draft | no counting read yet |
| #1830 | `4b9661911` | Draft | SR2 NOT READY (older head); SR NOT READY (older head) |
| #1831 | `f13ba988f` | Draft | SR2 NOT READY (older head); SR READY WITH CONDITIONS (older head) |
| #1832 | moves with this file | Draft | SR2 NOT READY (older head); SR NOT READY (older head) |
| #1842 | `4c8575bd6` | Draft | no counting read yet |
| #1843 | `91b160470` | Draft | no counting read yet |
| #1844 | `1f6e2e186` | Draft | no counting read yet |
| #1845 | `b0a448d38` | Draft | no counting read yet |
| #1846 | `304194bba` | Draft | no counting read yet |

# Session 2026-12-25 04:30 WAT · GOV-11 · G2

## Session summary
- What changed: this file is written new from the G2 work of 24 and 25 December (A1947). The earlier table is in the history of #1681.
- Why: the earlier table named pull requests that have been replaced, and was older than the rehearsal.
- Risks: heads and reads move with every push; the pull request itself is the source.
- Tests added: none (a status file).
- Conflicts raised: none here. Open ones are in #1555, #1615, #1665 and #1745.

## Pre-work for the next agent
- Exact next step: after the three releases are on `main` and the Founder's recording exists, run the full G2 smoke on `main` twice, compare the runs and put both run IDs in the table of stories.
- Open questions (Architect): OD-P-311 to OD-P-315, and the governed mode for a tenant with two packs.
- Files to read first: `status/BEN-12.md`, `benchmark/README.md`, docs#434.
- Do not touch: `docs/poc/execution/gates/G2.md`; the deciders fill it.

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
